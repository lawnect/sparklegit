package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type fileTreeEntry struct {
	RelPath    string
	AbsPath    string
	Name       string
	Depth      int
	TreePrefix string
	IsDir      bool
	Size       int64
}

type fileSearchMode int

const (
	fileSearchName fileSearchMode = iota
	fileSearchGrep
)

type fileSearchResult struct {
	RelPath string
	AbsPath string
	Line    int
	Snippet string
}

type filesState struct {
	Cursor       int
	Offset       int
	SnapToCursor bool
	Expanded     map[string]bool
	Entries      []fileTreeEntry
	RootPath     string
	Dirty        bool

	// Sidebar Files search (name or grep content)
	SearchInput         textinput.Model
	SearchMode          fileSearchMode
	SearchGen           int
	SearchQuery         string
	SearchLoading       bool
	SearchToolMissing   bool
	SearchResults       []fileSearchResult
	SearchCursor        int
	SearchOffset        int
	SearchSnap          bool
	LastClickIdx        int
	LastClickTime       time.Time
	LastClickIsSearch   bool
	LastClickKey        string
	SearchBoxY1         int
	SearchBoxY2         int
	SearchClearHit      hitRegion
	SearchModeRowY      int
	SearchModeHits      []hitRegion
	SearchOptsHit       hitRegion
	SearchRegex         bool
	SearchCaseSensitive bool
	SearchIncludeHidden bool
	ListTopY            int
	ListH               int
}

type filePreviewLoadedMsg struct {
	repoPath   string
	gen        int
	relPath    string
	content    string
	rawText    string
	truncated  bool
	targetLine int
	err        error
}

type fileSearchLoadedMsg struct {
	repoPath    string
	gen         int
	mode        fileSearchMode
	query       string
	results     []fileSearchResult
	toolMissing bool
	err         error
}

func newFilesState() filesState {
	si := newUnifiedTextInput()
	si.CharLimit = 200
	si.Width = 22
	return filesState{
		Expanded:       make(map[string]bool),
		Dirty:          true,
		SearchInput:    si,
		SearchBoxY1:    -1,
		SearchBoxY2:    -1,
		SearchModeRowY: -1,
		ListTopY:       9,
		LastClickIdx:   -1,
	}
}

func (m *App) invalidateFileExplorer() {
	m.filesView.Dirty = true
}

func (m *App) rebuildFileExplorer() {
	root := m.activeRepoPath()
	if root == "" {
		m.filesView.Entries = nil
		m.filesView.Dirty = false
		return
	}
	if !m.filesView.Dirty && m.filesView.RootPath == root {
		return
	}
	if m.filesView.RootPath != root {
		m.filesView.RootPath = root
		m.filesView.Expanded = make(map[string]bool)
		m.filesView.Cursor = 0
		m.filesView.Offset = 0
	}
	if m.filesView.Expanded == nil {
		m.filesView.Expanded = make(map[string]bool)
	}

	entries := make([]fileTreeEntry, 0, 64)
	var walk func(dir, relPrefix, indent string, depth int)
	walk = func(dir, relPrefix, indent string, depth int) {
		if depth > 8 || len(entries) > 2000 {
			return
		}
		dirEntries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		sort.Slice(dirEntries, func(i, j int) bool {
			di, dj := dirEntries[i].IsDir(), dirEntries[j].IsDir()
			if di != dj {
				return di
			}
			return strings.ToLower(dirEntries[i].Name()) < strings.ToLower(dirEntries[j].Name())
		})
		filtered := make([]os.DirEntry, 0, len(dirEntries))
		for _, de := range dirEntries {
			if de.Name() == ".git" {
				continue
			}
			filtered = append(filtered, de)
		}
		for i, de := range filtered {
			name := de.Name()
			isLast := i == len(filtered)-1
			prefix := ""
			nextIndent := ""
			if depth > 0 {
				branch := "├─ "
				nextIndent = indent + "│  "
				if isLast {
					branch = "└─ "
					nextIndent = indent + "   "
				}
				prefix = indent + branch
			}
			abs := filepath.Join(dir, name)
			rel := name
			if relPrefix != "" {
				rel = relPrefix + "/" + name
			}
			var sz int64
			if !de.IsDir() {
				if info, err := de.Info(); err == nil {
					sz = info.Size()
				}
			}
			entries = append(entries, fileTreeEntry{
				RelPath:    rel,
				AbsPath:    abs,
				Name:       name,
				Depth:      depth,
				TreePrefix: prefix,
				IsDir:      de.IsDir(),
				Size:       sz,
			})
			if de.IsDir() && m.filesView.Expanded[rel] {
				walk(abs, rel, nextIndent, depth+1)
			}
		}
	}

	walk(root, "", "", 0)
	m.filesView.Entries = entries
	m.filesView.Dirty = false
	if len(entries) == 0 {
		m.filesView.Cursor = 0
	} else {
		m.filesView.Cursor = clamp(m.filesView.Cursor, 0, len(entries)-1)
	}
}

func (m *App) selectedFileEntry() *fileTreeEntry {
	if len(m.filesView.Entries) == 0 {
		return nil
	}
	idx := clamp(m.filesView.Cursor, 0, len(m.filesView.Entries)-1)
	return &m.filesView.Entries[idx]
}

func (m *App) loadFilePreviewCmd(entry fileTreeEntry) tea.Cmd {
	return m.loadFilePreviewWithLineCmd(entry, 0)
}

func (m *App) loadFilePreviewWithLineCmd(entry fileTreeEntry, targetLine int) tea.Cmd {
	if entry.IsDir {
		return nil
	}
	m.diffGen++
	gen := m.diffGen
	repoPath := m.activeRepoPath()
	binaryMsg := m.tr.FileBinaryMsg
	imgErrFmt := m.tr.ImagePreviewErr
	mutedSt := StyleMuted
	_, mainW, middleH, _, _ := m.layout()
	previewW := m.filesPreviewWidth(mainW)
	maxCols := max(24, previewW-6)
	maxRows := max(8, middleH-4)
	return func() tea.Msg {
		if IsImageFile(entry.AbsPath) {
			rendered, err := RenderImageFromFile(entry.AbsPath, maxCols, maxRows)
			if err != nil {
				return filePreviewLoadedMsg{
					repoPath: repoPath,
					gen:      gen,
					relPath:  entry.RelPath,
					content:  "  " + mutedSt.Render(fmt.Sprintf(imgErrFmt, err)),
				}
			}
			return filePreviewLoadedMsg{
				repoPath: repoPath,
				gen:      gen,
				relPath:  entry.RelPath,
				content:  rendered,
			}
		}
		const maxPreviewBytes = 256 * 1024
		data, err := os.ReadFile(entry.AbsPath)
		if err != nil {
			return filePreviewLoadedMsg{repoPath: repoPath, gen: gen, relPath: entry.RelPath, err: err}
		}
		truncated := false
		if len(data) > maxPreviewBytes {
			data = data[:maxPreviewBytes]
			truncated = true
		}
		sample := data
		if len(sample) > 4096 {
			sample = sample[:4096]
		}
		if bytes.IndexByte(sample, 0) != -1 {
			return filePreviewLoadedMsg{
				repoPath: repoPath,
				gen:      gen,
				relPath:  entry.RelPath,
				content:  "  " + mutedSt.Render(binaryMsg),
			}
		}
		text := strings.ReplaceAll(string(data), "\r\n", "\n")
		return filePreviewLoadedMsg{
			repoPath:   repoPath,
			gen:        gen,
			relPath:    entry.RelPath,
			rawText:    text,
			truncated:  truncated,
			targetLine: targetLine,
		}
	}
}

func (m *App) filesSearchText(key string) string {
	switch m.tr.Lang {
	case "ko":
		switch key {
		case "placeholder_name":
			return "파일 검색..."
		case "placeholder_grep":
			return "본문 검색..."
		case "mode_name":
			return "파일명"
		case "mode_grep":
			return "본문"
		case "missing_grep_tool":
			return "ripgrep(rg) 설치 필요: brew install ripgrep"
		}
	case "ja":
		switch key {
		case "placeholder_name":
			return "ファイル検索..."
		case "placeholder_grep":
			return "内容検索..."
		case "mode_name":
			return "ファイル名"
		case "mode_grep":
			return "内容"
		case "missing_grep_tool":
			return "ripgrep(rg) をインストール: brew install ripgrep"
		}
	case "zh-CN", "zh-TW":
		switch key {
		case "placeholder_name":
			return "搜索文件..."
		case "placeholder_grep":
			return "搜索内容..."
		case "mode_name":
			return "文件名"
		case "mode_grep":
			return "内容"
		case "missing_grep_tool":
			return "请安装 ripgrep (rg): brew install ripgrep"
		}
	}
	switch key {
	case "placeholder_name":
		return "Search files..."
	case "placeholder_grep":
		return "Search content..."
	case "mode_name":
		return "Name"
	case "mode_grep":
		return "Grep"
	case "missing_grep_tool":
		return "Install ripgrep (rg): brew install ripgrep"
	default:
		return key
	}
}

func (m *App) filesSearchActive() bool {
	return strings.TrimSpace(m.filesView.SearchInput.Value()) != ""
}

func (m *App) clearFilesSearch() {
	m.filesView.SearchInput.SetValue("")
	m.filesView.SearchQuery = ""
	m.filesView.SearchGen++
	m.filesView.SearchLoading = false
	m.filesView.SearchToolMissing = false
	m.filesView.SearchResults = nil
	m.filesView.SearchCursor = 0
	m.filesView.SearchOffset = 0
}

func (m *App) triggerFileSearchCmd() tea.Cmd {
	query := strings.TrimSpace(m.filesView.SearchInput.Value())
	if query == "" {
		m.filesView.SearchQuery = ""
		m.filesView.SearchGen++
		m.filesView.SearchLoading = false
		m.filesView.SearchToolMissing = false
		m.filesView.SearchResults = nil
		m.filesView.SearchCursor = 0
		m.filesView.SearchOffset = 0
		return nil
	}
	repoPath := m.activeRepoPath()
	if repoPath == "" {
		return nil
	}
	mode := m.filesView.SearchMode
	m.filesView.SearchGen++
	gen := m.filesView.SearchGen
	m.filesView.SearchQuery = query
	m.filesView.SearchLoading = true
	m.filesView.SearchToolMissing = false
	m.filesView.SearchCursor = 0
	m.filesView.SearchOffset = 0
	m.filesView.SearchSnap = true

	if mode == fileSearchGrep {
		return searchFileContentCmd(repoPath, gen, query, m.filesView.SearchRegex, m.filesView.SearchCaseSensitive, m.filesView.SearchIncludeHidden)
	}
	return searchFileNamesCmd(repoPath, gen, query, m.filesView.SearchRegex, m.filesView.SearchCaseSensitive, m.filesView.SearchIncludeHidden)
}

func isHiddenRelPath(rel string) bool {
	for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
		if strings.HasPrefix(seg, ".") && seg != "." && seg != ".." {
			return true
		}
	}
	return false
}

func searchFileNamesCmd(repoPath string, gen int, query string, useRegex, caseSensitive, includeHidden bool) tea.Cmd {
	return func() tea.Msg {
		const maxResults = 200
		var matches []string

		var re *regexp.Regexp
		if useRegex {
			pat := query
			if !caseSensitive {
				pat = "(?i)" + pat
			}
			var err error
			re, err = regexp.Compile(pat)
			if err != nil {
				return fileSearchLoadedMsg{
					repoPath: repoPath,
					gen:      gen,
					mode:     fileSearchName,
					query:    query,
					results:  nil,
				}
			}
		}
		qCmp := query
		if !caseSensitive {
			qCmp = strings.ToLower(query)
		}
		matchRel := func(rel string) bool {
			if !includeHidden && isHiddenRelPath(rel) {
				return false
			}
			if useRegex {
				return re.MatchString(rel)
			}
			if caseSensitive {
				return strings.Contains(rel, qCmp)
			}
			return strings.Contains(strings.ToLower(rel), qCmp)
		}

		if gitBin, err := exec.LookPath("git"); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			cmd := exec.CommandContext(ctx, gitBin, "-C", repoPath, "ls-files", "--cached", "--others", "--exclude-standard")
			out, runErr := cmd.Output()
			cancel()
			if runErr == nil {
				for _, ln := range strings.Split(string(out), "\n") {
					ln = strings.TrimSpace(ln)
					if ln == "" {
						continue
					}
					rel := filepath.ToSlash(ln)
					if matchRel(rel) {
						matches = append(matches, rel)
						if len(matches) >= maxResults {
							break
						}
					}
				}
			}
		}

		if len(matches) == 0 {
			visited := 0
			_ = filepath.WalkDir(repoPath, func(p string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return nil
				}
				name := d.Name()
				if d.IsDir() {
					if name == ".git" || name == "node_modules" || name == "_build" {
						return filepath.SkipDir
					}
					if !includeHidden && strings.HasPrefix(name, ".") && p != repoPath {
						return filepath.SkipDir
					}
					return nil
				}
				visited++
				if visited > 10000 {
					return filepath.SkipAll
				}
				rel, err := filepath.Rel(repoPath, p)
				if err != nil {
					return nil
				}
				rel = filepath.ToSlash(rel)
				if matchRel(rel) {
					matches = append(matches, rel)
					if len(matches) >= maxResults {
						return filepath.SkipAll
					}
				}
				return nil
			})
		}

		sort.Strings(matches)
		results := make([]fileSearchResult, 0, len(matches))
		for _, rel := range matches {
			results = append(results, fileSearchResult{
				RelPath: rel,
				AbsPath: filepath.Join(repoPath, filepath.FromSlash(rel)),
			})
		}
		return fileSearchLoadedMsg{
			repoPath: repoPath,
			gen:      gen,
			mode:     fileSearchName,
			query:    query,
			results:  results,
		}
	}
}

func searchFileContentCmd(repoPath string, gen int, query string, useRegex, caseSensitive, includeHidden bool) tea.Cmd {
	return func() tea.Msg {
		const maxResults = 200
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()

		var rawOut []byte
		var runErr error

		switch {
		case lookPathOK("rg"):
			args := []string{"-n", "--no-heading", "--color=never", "--max-count=5", "--max-filesize=1M"}
			if !useRegex {
				args = append(args, "-F")
			}
			if !caseSensitive {
				args = append(args, "-i")
			}
			if includeHidden {
				args = append(args, "--hidden", "--glob", "!.git")
			}
			args = append(args, "--", query, ".")
			cmd := exec.CommandContext(ctx, "rg", args...)
			cmd.Dir = repoPath
			rawOut, runErr = cmd.Output()
		case lookPathOK("git"):
			args := []string{"-C", repoPath, "grep", "-n", "-I"}
			if !useRegex {
				args = append(args, "-F")
			} else {
				args = append(args, "-E")
			}
			if !caseSensitive {
				args = append(args, "-i")
			}
			args = append(args, "--", query)
			cmd := exec.CommandContext(ctx, "git", args...)
			rawOut, runErr = cmd.Output()
		case lookPathOK("grep"):
			args := []string{"-rnI", "--exclude-dir=.git", "--exclude-dir=node_modules", "--exclude-dir=_build"}
			if !includeHidden {
				args = append(args, "--exclude=.*")
			}
			if !useRegex {
				args = append(args, "-F")
			} else {
				args = append(args, "-E")
			}
			if !caseSensitive {
				args = append(args, "-i")
			}
			args = append(args, "--", query, ".")
			cmd := exec.CommandContext(ctx, "grep", args...)
			cmd.Dir = repoPath
			rawOut, runErr = cmd.Output()
		default:
			return fileSearchLoadedMsg{
				repoPath:    repoPath,
				gen:         gen,
				mode:        fileSearchGrep,
				query:       query,
				toolMissing: true,
			}
		}

		if runErr != nil {
			var exitErr *exec.ExitError
			// rg, git grep, and grep return exit code 1 for "no matches found".
			if !errors.As(runErr, &exitErr) || exitErr.ExitCode() != 1 {
				return fileSearchLoadedMsg{
					repoPath: repoPath,
					gen:      gen,
					mode:     fileSearchGrep,
					query:    query,
					err:      runErr,
				}
			}
		}

		results := make([]fileSearchResult, 0, 64)
		for _, ln := range strings.Split(string(rawOut), "\n") {
			ln = strings.TrimSuffix(ln, "\r")
			if ln == "" {
				continue
			}
			parts := strings.SplitN(ln, ":", 3)
			if len(parts) < 3 {
				continue
			}
			rel := strings.TrimPrefix(filepath.ToSlash(parts[0]), "./")
			if !includeHidden && isHiddenRelPath(rel) {
				continue
			}
			lineNum, err := strconv.Atoi(strings.TrimSpace(parts[1]))
			if err != nil || lineNum <= 0 {
				continue
			}
			snippet := strings.TrimSpace(strings.ReplaceAll(parts[2], "\t", " "))
			results = append(results, fileSearchResult{
				RelPath: rel,
				AbsPath: filepath.Join(repoPath, filepath.FromSlash(rel)),
				Line:    lineNum,
				Snippet: snippet,
			})
			if len(results) >= maxResults {
				break
			}
		}
		return fileSearchLoadedMsg{
			repoPath: repoPath,
			gen:      gen,
			mode:     fileSearchGrep,
			query:    query,
			results:  results,
		}
	}
}

func lookPathOK(bin string) bool {
	_, err := exec.LookPath(bin)
	return err == nil
}

func formatFilePreviewContent(rawText, truncMsg string, truncated bool, width int, wordWrap bool) string {
	return formatFilePreviewContentForFile("", rawText, truncMsg, truncated, width, wordWrap)
}

func formatFilePreviewContentForFile(filename, rawText, truncMsg string, truncated bool, width int, wordWrap bool) string {
	dimSt := surfaceStyle(ColorTextDim, ColorBg)
	mutedSt := StyleMuted
	codeW := max(8, width-9) // "  %4d │ " is 9 cols
	expanded := rawText
	if strings.ContainsRune(expanded, '\r') {
		expanded = strings.ReplaceAll(expanded, "\r\n", "\n")
	}
	if strings.ContainsRune(expanded, '\t') {
		expanded = strings.ReplaceAll(expanded, "\t", "    ")
	}
	hlLines := highlightCodeLines(filename, expanded, ColorBg)
	var b strings.Builder
	b.Grow(len(expanded)*2 + 128)
	leadPad := surfaceStyle(ColorText, ColorBg).Render("  ")
	contPrefix := dimSt.Render("     │ ")
	dimProbe := dimSt.Render("X")
	dimIdx := strings.IndexByte(dimProbe, 'X')
	opaque := !TransparentMode
	for i, hl := range hlLines {
		if !strings.ContainsAny(hl, "\n\r\t") && (len(hl) <= codeW || ansi.StringWidth(hl) <= codeW) {
			b.WriteString(leadPad)
			writeLineNumGutter(&b, dimSt, dimProbe, dimIdx, i+1)
			if hl != "" {
				if opaque {
					b.WriteString(paintSolidBg(hl, ColorBg))
				} else {
					b.WriteString(hl)
				}
			}
			b.WriteByte('\n')
			continue
		}
		sub := wrapHighlightedLine(hl, codeW, wordWrap, ColorBg)
		for si, sl := range sub {
			b.WriteString(leadPad)
			if si == 0 {
				writeLineNumGutter(&b, dimSt, dimProbe, dimIdx, i+1)
			} else {
				b.WriteString(contPrefix)
			}
			b.WriteString(sl)
			b.WriteByte('\n')
		}
	}
	if truncated {
		b.WriteString(leadPad + mutedSt.Render(truncMsg) + "\n")
	}
	return b.String()
}

func writeLineNumGutter(b *strings.Builder, dimSt lipgloss.Style, dimProbe string, dimIdx, lineNum int) {
	if dimIdx < 0 {
		b.WriteString(dimSt.Render(fmt.Sprintf("%4d │ ", lineNum)))
		return
	}
	b.WriteString(dimProbe[:dimIdx])
	var buf [16]byte
	num := strconv.AppendInt(buf[:0], int64(lineNum), 10)
	for pad := 4 - len(num); pad > 0; pad-- {
		b.WriteByte(' ')
	}
	b.Write(num)
	b.WriteString(" │ ")
	b.WriteString(dimProbe[dimIdx+1:])
}

func isMutedTreeEntry(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	switch name {
	case "node_modules", "vendor", "target", "dist", "build", "venv", "__pycache__":
		return true
	}
	return false
}

func fileTypeGlyph(name string) (string, lipgloss.Color) {
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, ".") {
		return "◇ ", ColorRed
	}
	ext := strings.ToLower(filepath.Ext(lower))
	switch ext {
	case ".go":
		return "◈ ", ColorCyan
	case ".py":
		return "◆ ", ColorYellow
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		return "◇ ", ColorYellow
	case ".md", ".mdx", ".txt", ".rst":
		return "≡ ", ColorTextMuted
	case ".json", ".yaml", ".yml", ".toml", ".lock":
		return "▪ ", ColorOrange
	case ".html", ".htm", ".css", ".scss":
		return "◈ ", ColorRed
	case ".sh", ".bash", ".zsh", ".fish":
		return "▸ ", ColorGreen
	default:
		return "· ", ColorTextMuted
	}
}

func openLocalFileDefault(absPath string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", absPath)
	case "linux":
		cmd = exec.Command("xdg-open", absPath)
	default:
		return fmt.Errorf("unsupported platform %q", runtime.GOOS)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}

var knownGUIEditors = map[string]bool{
	"code":     true,
	"cursor":   true,
	"zed":      true,
	"subl":     true,
	"windsurf": true,
	"agy":      true,
	"idea":     true,
	"goland":   true,
	"nova":     true,
	"bbedit":   true,
	"mate":     true,
	"fleet":    true,
}

func resolveGUIEditorCmd(absPath string) (string, []string, bool) {
	for _, envKey := range []string{"VISUAL", "EDITOR"} {
		raw := strings.TrimSpace(os.Getenv(envKey))
		if raw == "" {
			continue
		}
		var bin string
		var extraArgs []string
		if info, err := os.Stat(raw); err == nil && !info.IsDir() {
			bin = raw
		} else {
			fields := strings.Fields(raw)
			if len(fields) == 0 {
				continue
			}
			bin = fields[0]
			extraArgs = fields[1:]
		}
		base := strings.ToLower(filepath.Base(bin))
		if !knownGUIEditors[base] {
			continue
		}
		resolved, err := exec.LookPath(bin)
		if err != nil {
			continue
		}
		args := make([]string, 0, len(extraArgs)+1)
		args = append(args, extraArgs...)
		args = append(args, absPath)
		return resolved, args, true
	}
	return "", nil, false
}

func openLocalFileInEditor(absPath string) error {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return fmt.Errorf("unsupported platform %q", runtime.GOOS)
	}
	if bin, args, ok := resolveGUIEditorCmd(absPath); ok {
		cmd := exec.Command(bin, args...)
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() {
			_ = cmd.Wait()
		}()
		return nil
	}
	switch runtime.GOOS {
	case "darwin":
		out, err := exec.Command("open", "-t", absPath).CombinedOutput()
		if err == nil {
			return nil
		}
		out2, err2 := exec.Command("open", absPath).CombinedOutput()
		if err2 == nil {
			return nil
		}
		if msg := strings.TrimSpace(string(out2)); msg != "" {
			return fmt.Errorf("%w: %s", err2, msg)
		}
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("%w: %s", err2, msg)
		}
		return err2
	case "linux":
		cmd := exec.Command("xdg-open", absPath)
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() {
			_ = cmd.Wait()
		}()
		return nil
	}
	return nil
}

func revealLocalPathInFinder(absPath string, isDir bool) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "-R", absPath)
	case "linux":
		target := absPath
		if !isDir {
			target = filepath.Dir(absPath)
		}
		cmd = exec.Command("xdg-open", target)
	default:
		return fmt.Errorf("unsupported platform %q", runtime.GOOS)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}

func (m *App) renderFilesPane(width, height int) string {
	if width < 8 || height < 4 {
		return ""
	}
	m.rebuildFileExplorer()

	focused := m.focus == FocusMain
	innerW := width
	contentW := max(8, innerW-2)
	innerH := height - 2
	if innerH < 1 {
		innerH = 1
	}

	title := "❐ " + m.tr.FilesHeader

	// Build git status lookup map
	statusMap := make(map[string]string, len(m.statusFiles))
	for _, f := range m.statusFiles {
		code := f.WorkStatus
		if f.Staged {
			code = f.IndexStatus
		}
		if f.Untracked {
			code = "?"
		}
		if strings.TrimSpace(code) == "" {
			code = "M"
		}
		statusMap[filepath.ToSlash(f.Path)] = code
	}

	entries := m.filesView.Entries
	lines := make([]string, 0, height)
	lines = append(lines, renderPaneHeader(title, "", width, focused, ColorBg))
	lines = append(lines, surfaceStyle(ColorBorder, ColorBg).Render(strings.Repeat("╌", max(1, width))))
	if len(entries) == 0 {
		if !m.repoDataLoaded {
			if m.showRepoSpinner {
				lines = append(lines, renderCenteredSpinner(width, innerH, m.spinner.View(), ColorBg)...)
			}
			return joinPaneLines(lines, width, height, ColorBg)
		}
		lines = append(lines, renderEmptyState(width, innerH, "\ue5ff", m.emptyStateText("no_repo_files"), ColorBg)...)
		return joinPaneLines(lines, width, height, ColorBg)
	}

	m.filesView.Cursor = clamp(m.filesView.Cursor, 0, len(entries)-1)
	if m.filesView.SnapToCursor {
		if m.filesView.Cursor < m.filesView.Offset {
			m.filesView.Offset = m.filesView.Cursor
		}
		if m.filesView.Cursor >= m.filesView.Offset+innerH {
			m.filesView.Offset = m.filesView.Cursor - innerH + 1
		}
		m.filesView.SnapToCursor = false
	}
	maxOff := len(entries) - innerH
	if maxOff < 0 {
		maxOff = 0
	}
	m.filesView.Offset = clamp(m.filesView.Offset, 0, maxOff)

	sb := renderScrollbar(innerH, len(entries), m.filesView.Offset, innerH)
	sbGap := padSurface(" ", 1, ColorBg)

	for r := 0; r < innerH; r++ {
		idx := m.filesView.Offset + r
		if idx >= len(entries) {
			lines = append(lines, padSurface("", contentW, ColorBg)+sb[r]+sbGap)
			continue
		}
		e := entries[idx]
		isSel := idx == m.filesView.Cursor
		mutedEntry := isMutedTreeEntry(e.Name)
		bg := ColorBg
		fg := ColorText
		if mutedEntry {
			fg = ColorTextDim
		}
		if isSel {
			bg = ColorSelectionDim
			fg = ColorTextBright
		}

		var icon string
		var iconFg lipgloss.Color
		if e.IsDir {
			if m.filesView.Expanded[e.RelPath] {
				icon = "\ue5fe "
			} else {
				icon = "\ue5ff "
			}
			iconFg = ColorBlue
			if mutedEntry && !isSel {
				iconFg = ColorTextDim
			}
		} else {
			icon, iconFg = fileTypeGlyph(e.Name)
			if mutedEntry && !isSel && iconFg == ColorRed {
				iconFg = ColorTextDim
			}
		}

		stCode := statusMap[e.RelPath]
		stPart := ""
		stW := 0
		if stCode != "" {
			stStyle := statusBadgeStyle(stCode)
			if isSel || !TransparentMode {
				stStyle = stStyle.Background(bg)
			}
			stPart = stStyle.Render(stCode) + rowStyle(fg, bg, isSel).Render(" ")
			stW = 2
		}

		sizePart := ""
		sizeW := 0
		if !e.IsDir && contentW > 36 {
			szStr := formatFileSize(e.Size)
			szFg := ColorTextDim
			if isSel {
				szFg = ColorTextMuted
			}
			sizePart = rowStyle(szFg, bg, isSel).Render(padLeft(szStr, 8) + "  ")
			sizeW = 10
		}

		prefix := rowStyle(ColorBorder, bg, isSel).Render("  " + e.TreePrefix)
		iconStr := rowStyle(iconFg, bg, isSel).Bold(e.IsDir).Render(icon)
		nameAvail := contentW - lipgloss.Width(prefix) - lipgloss.Width(iconStr) - stW - sizeW
		if nameAvail < 6 {
			nameAvail = 6
		}
		nameFg := fg
		if e.IsDir && !isSel && !mutedEntry {
			nameFg = ColorTextBright
		}
		nameStr := rowStyle(nameFg, bg, isSel).Bold(e.IsDir && !mutedEntry).Render(padRight(e.Name, nameAvail))

		line := prefix + iconStr + stPart + nameStr + sizePart
		lines = append(lines, padRowRight(line, contentW, bg, isSel)+sb[r]+sbGap)
	}

	return joinPaneLines(lines, width, height, ColorBg)
}

func formatFileSize(sz int64) string {
	switch {
	case sz >= 1<<20:
		return fmt.Sprintf("%.1fM", float64(sz)/(1<<20))
	case sz >= 1<<10:
		return fmt.Sprintf("%.1fK", float64(sz)/(1<<10))
	default:
		return fmt.Sprintf("%dB", sz)
	}
}
