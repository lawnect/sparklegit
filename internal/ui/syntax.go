package ui

import (
	"container/list"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	maxSyntaxHighlightBytes  = 512 * 1024
	syntaxHighlightCacheSize = 16
)

type syntaxHighlightCacheKey struct {
	kind         string
	target       string
	contentHash  uint64
	contentLen   int
	themeName    string
	chromaStyle  string
	bgHex        string
	textHex      string
	redHex       string
	transparent  bool
	colorProfile any
}

type syntaxHighlightCacheEntry struct {
	key   syntaxHighlightCacheKey
	lines []string
}

var (
	syntaxLexerMu    sync.RWMutex
	syntaxLexerCache = make(map[string]chroma.Lexer)

	syntaxHighlightMu    sync.Mutex
	syntaxHighlightLRU   = list.New()
	syntaxHighlightIndex = make(map[syntaxHighlightCacheKey]*list.Element, syntaxHighlightCacheSize)
)

// highlightCodeLines syntax-highlights source for a filename or language name
// and returns one styled line per source line using bg as the surface background.
func highlightCodeLines(filenameOrLang, source string, bg lipgloss.Color) []string {
	return highlightCodeCached("file", filenameOrLang, source, bg, resolveCodeLinesLexer)
}

// highlightCodeBlock syntax-highlights a fenced code block using its language tag
// and returns one styled line per source line using bg as the surface background.
func highlightCodeBlock(lang, source string, bg lipgloss.Color) []string {
	return highlightCodeCached("block", lang, source, bg, resolveCodeBlockLexer)
}

func highlightCodeCached(kind, target, source string, bg lipgloss.Color, resolve func(string) chroma.Lexer) []string {
	norm := normalizeSyntaxNewlines(source)
	style := chromaStyleForCurrentTheme()
	styleName := ""
	if style != nil {
		styleName = style.Name
	}
	key := syntaxHighlightCacheKey{
		kind:         kind,
		target:       target,
		contentHash:  fnv64aString(norm),
		contentLen:   len(norm),
		themeName:    CurrentTheme.Name,
		chromaStyle:  styleName,
		bgHex:        string(bg),
		textHex:      string(ColorText),
		redHex:       string(ColorRed),
		transparent:  TransparentMode,
		colorProfile: lipgloss.ColorProfile(),
	}
	if cached, ok := getSyntaxHighlightCache(key); ok {
		return cached
	}

	var lines []string
	if len(norm) > maxSyntaxHighlightBytes {
		lines = plainHighlightLines(norm, bg)
	} else {
		lexer := resolve(target)
		if lexer == nil {
			lines = plainHighlightLines(norm, bg)
		} else {
			lines = highlightWithLexer(lexer, norm, bg)
		}
	}
	putSyntaxHighlightCache(key, lines)
	return slices.Clone(lines)
}

func fnv64aString(s string) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	var h uint64 = offset64
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= prime64
	}
	return h
}

func getSyntaxHighlightCache(key syntaxHighlightCacheKey) ([]string, bool) {
	syntaxHighlightMu.Lock()
	defer syntaxHighlightMu.Unlock()
	if elem, ok := syntaxHighlightIndex[key]; ok {
		syntaxHighlightLRU.MoveToFront(elem)
		entry := elem.Value.(*syntaxHighlightCacheEntry)
		return slices.Clone(entry.lines), true
	}
	return nil, false
}

func putSyntaxHighlightCache(key syntaxHighlightCacheKey, lines []string) {
	stored := slices.Clone(lines)
	syntaxHighlightMu.Lock()
	defer syntaxHighlightMu.Unlock()
	if elem, ok := syntaxHighlightIndex[key]; ok {
		syntaxHighlightLRU.MoveToFront(elem)
		elem.Value.(*syntaxHighlightCacheEntry).lines = stored
		return
	}
	if syntaxHighlightLRU.Len() >= syntaxHighlightCacheSize {
		if oldest := syntaxHighlightLRU.Back(); oldest != nil {
			syntaxHighlightLRU.Remove(oldest)
			delete(syntaxHighlightIndex, oldest.Value.(*syntaxHighlightCacheEntry).key)
		}
	}
	elem := syntaxHighlightLRU.PushFront(&syntaxHighlightCacheEntry{
		key:   key,
		lines: stored,
	})
	syntaxHighlightIndex[key] = elem
}

func normalizeSyntaxNewlines(source string) string {
	if !strings.ContainsRune(source, '\r') {
		return source
	}
	s := strings.ReplaceAll(source, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func plainHighlightLines(source string, bg lipgloss.Color) []string {
	raw := strings.Split(source, "\n")
	st := surfaceStyle(ColorText, bg)
	out := make([]string, len(raw))
	for i, line := range raw {
		out[i] = st.Render(line)
	}
	return out
}

func resolveCodeLinesLexer(filenameOrLang string) chroma.Lexer {
	key := strings.TrimSpace(filenameOrLang)
	if key == "" {
		return nil
	}
	// lexers.Match operates on filepath.Base, so normalize path keys for cache hits.
	if strings.ContainsAny(key, "/\\") {
		key = filepath.Base(key)
	}
	cacheKey := "file:" + key
	if lexer, ok := cachedSyntaxLexer(cacheKey); ok {
		return lexer
	}
	lexer := lexers.Match(key)
	if lexer == nil {
		lexer = lexers.Get(key)
	}
	storeSyntaxLexer(cacheKey, lexer)
	return lexer
}

func resolveCodeBlockLexer(lang string) chroma.Lexer {
	tag := parseCodeBlockLang(lang)
	if tag == "" {
		return nil
	}
	cacheKey := "lang:" + strings.ToLower(tag)
	if lexer, ok := cachedSyntaxLexer(cacheKey); ok {
		return lexer
	}
	lexer := lexers.Get(tag)
	if lexer == nil {
		lexer = lexers.Match(tag)
	}
	storeSyntaxLexer(cacheKey, lexer)
	return lexer
}

func parseCodeBlockLang(lang string) string {
	fields := strings.Fields(lang)
	if len(fields) == 0 {
		return ""
	}
	tag := fields[0]
	if idx := strings.IndexAny(tag, ",;"); idx >= 0 {
		tag = tag[:idx]
	}
	return strings.TrimPrefix(tag, ".")
}

func cachedSyntaxLexer(key string) (chroma.Lexer, bool) {
	syntaxLexerMu.RLock()
	lexer, ok := syntaxLexerCache[key]
	syntaxLexerMu.RUnlock()
	return lexer, ok
}

func storeSyntaxLexer(key string, lexer chroma.Lexer) {
	syntaxLexerMu.Lock()
	if len(syntaxLexerCache) >= 512 {
		clear(syntaxLexerCache)
	}
	syntaxLexerCache[key] = lexer
	syntaxLexerMu.Unlock()
}

func highlightWithLexer(lexer chroma.Lexer, source string, bg lipgloss.Color) (out []string) {
	defer func() {
		if recover() != nil {
			out = plainHighlightLines(source, bg)
		}
	}()

	style := chromaStyleForCurrentTheme()
	if style == nil {
		return plainHighlightLines(source, bg)
	}

	coalesced := chroma.Coalesce(lexer)
	it, err := coalesced.Tokenise(&chroma.TokeniseOptions{
		State:    "root",
		EnsureLF: true,
	}, source)
	if err != nil || it == nil {
		return plainHighlightLines(source, bg)
	}

	expectedLines := strings.Count(source, "\n") + 1
	lines := make([]string, 0, expectedLines)
	styleCache := make(map[chroma.TokenType]lipgloss.Style, 24)
	bgRGB, hasBgRGB := parseSyntaxHexRGB(string(bg))

	var curLine strings.Builder
	for tok := it(); tok != chroma.EOF; tok = it() {
		if tok.Value == "" {
			continue
		}
		st, ok := styleCache[tok.Type]
		if !ok {
			st = syntaxTokenStyle(style, tok.Type, bg, bgRGB, hasBgRGB)
			styleCache[tok.Type] = st
		}

		rem := tok.Value
		for {
			nl := strings.IndexByte(rem, '\n')
			if nl < 0 {
				if rem != "" {
					curLine.WriteString(st.Render(rem))
				}
				break
			}
			if nl > 0 {
				curLine.WriteString(st.Render(rem[:nl]))
			}
			lines = append(lines, curLine.String())
			curLine.Reset()
			rem = rem[nl+1:]
		}
	}

	if curLine.Len() > 0 || len(lines) < expectedLines {
		lines = append(lines, curLine.String())
	}
	for len(lines) > expectedLines && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func chromaStyleForCurrentTheme() *chroma.Style {
	name := strings.ToLower(strings.TrimSpace(CurrentTheme.Name))
	if IsLightTheme(name) || isLightHex(CurrentTheme.Bg) {
		return lookupChromaStyle("github", "monokai")
	}
	switch name {
	case "catppuccin-mocha":
		return lookupChromaStyle("catppuccin-mocha", "monokai")
	case "dracula":
		return lookupChromaStyle("dracula", "monokai")
	case "nord", "sparkle-dusk":
		return lookupChromaStyle("nord", "monokai")
	case "gruvbox-dark":
		return lookupChromaStyle("gruvbox", "monokai")
	default:
		return lookupChromaStyle("onedark", "monokai")
	}
}

func lookupChromaStyle(name, fallback string) *chroma.Style {
	if s, ok := styles.Registry[strings.ToLower(name)]; ok && s != nil {
		return s
	}
	if fallback != "" {
		if s, ok := styles.Registry[strings.ToLower(fallback)]; ok && s != nil {
			return s
		}
	}
	return styles.Fallback
}

func syntaxTokenStyle(style *chroma.Style, ttype chroma.TokenType, bg lipgloss.Color, bgRGB [3]int, hasBgRGB bool) lipgloss.Style {
	entry := style.Get(ttype)
	fg := ColorText
	switch {
	case ttype == chroma.TextWhitespace:
		fg = ColorText
	case ttype == chroma.Error || ttype == chroma.GenericError:
		fg = ColorRed
	case entry.Colour.IsSet():
		fg = lipgloss.Color(entry.Colour.String())
		if hasBgRGB {
			fgRGB := [3]int{int(entry.Colour.Red()), int(entry.Colour.Green()), int(entry.Colour.Blue())}
			if syntaxColorDist(fgRGB, bgRGB) < 55 && (entry.Background.IsSet() || isLightHex(string(bg))) {
				fg = ColorText
			}
		}
	}

	st := surfaceStyle(fg, bg)
	if entry.Bold == chroma.Yes {
		st = st.Bold(true)
	}
	if entry.Italic == chroma.Yes {
		st = st.Italic(true)
	}
	return st
}

func parseSyntaxHexRGB(hex string) ([3]int, bool) {
	s := strings.TrimSpace(hex)
	if len(s) != 7 || s[0] != '#' {
		return [3]int{}, false
	}
	r, errR := strconv.ParseUint(s[1:3], 16, 8)
	g, errG := strconv.ParseUint(s[3:5], 16, 8)
	b, errB := strconv.ParseUint(s[5:7], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]int{}, false
	}
	return [3]int{int(r), int(g), int(b)}, true
}

func wrapHighlightedLine(styled string, codeW int, wordWrap bool, bg lipgloss.Color) []string {
	if codeW <= 0 {
		return []string{""}
	}
	var raw []string
	if !strings.ContainsAny(styled, "\n\r\t") && (len(styled) <= codeW || ansi.StringWidth(styled) <= codeW) {
		raw = []string{styled}
	} else if wordWrap {
		wrapped := ansi.Hardwrap(styled, codeW, true)
		raw = strings.Split(wrapped, "\n")
	} else {
		raw = []string{ansi.Truncate(styled, codeW, "…")}
	}
	if len(raw) == 0 {
		raw = []string{""}
	}
	if !TransparentMode {
		for i, r := range raw {
			raw[i] = paintSolidBg(r, bg)
		}
	}
	return raw
}

func syntaxColorDist(a, b [3]int) float64 {
	dr := float64(a[0] - b[0])
	dg := float64(a[1] - b[1])
	db := float64(a[2] - b[2])
	return math.Sqrt(dr*dr*0.299 + dg*dg*0.587 + db*db*0.114)
}
