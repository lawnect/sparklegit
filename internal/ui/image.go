package ui

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	imageFetchTimeout    = 5 * time.Second
	maxImageBytes        = 5 * 1024 * 1024 // 5 MB
	maxImageCacheEntries = 32
)

// MarkdownImage represents an image reference extracted from Markdown or HTML.
type MarkdownImage struct {
	Alt string
	URL string
}

type imageCacheKey struct {
	url     string
	maxCols int
	maxRows int
}

var (
	imageRenderCacheMu sync.Mutex
	imageRenderCache   = make(map[imageCacheKey]string)
	imageHTTPTransport http.RoundTripper // nil uses http.DefaultTransport

	mdImageRe    = regexp.MustCompile(`!\[([^\r\n\]]*)\]\(([^\r\n)]+)\)`)
	htmlImgTagRe = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	htmlImgSrcRe = regexp.MustCompile(`(?i)\bsrc\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+))`)
	htmlImgAltRe = regexp.MustCompile(`(?i)\balt\s*=\s*(?:"([^"]*)"|'([^']*)')`)
)

// ExtractMarkdownImages extracts both ![alt](url) and <img ... src="url" ...>
// images from markdown text, deduplicated by URL while preserving document order.
func ExtractMarkdownImages(md string) []MarkdownImage {
	type positionedImage struct {
		pos int
		img MarkdownImage
	}

	var found []positionedImage

	for _, m := range mdImageRe.FindAllStringSubmatchIndex(md, -1) {
		alt := strings.TrimSpace(md[m[2]:m[3]])
		target := parseMarkdownImageTarget(md[m[4]:m[5]])
		if target == "" {
			continue
		}
		found = append(found, positionedImage{
			pos: m[0],
			img: MarkdownImage{Alt: alt, URL: target},
		})
	}

	for _, loc := range htmlImgTagRe.FindAllStringIndex(md, -1) {
		tag := md[loc[0]:loc[1]]
		srcMatch := htmlImgSrcRe.FindStringSubmatch(tag)
		if srcMatch == nil {
			continue
		}
		src := firstNonEmpty(srcMatch[1], srcMatch[2], srcMatch[3])
		src = strings.TrimSpace(src)
		if src == "" {
			continue
		}
		var alt string
		if altMatch := htmlImgAltRe.FindStringSubmatch(tag); altMatch != nil {
			alt = strings.TrimSpace(firstNonEmpty(altMatch[1], altMatch[2]))
		}
		found = append(found, positionedImage{
			pos: loc[0],
			img: MarkdownImage{Alt: alt, URL: src},
		})
	}

	sort.SliceStable(found, func(i, j int) bool {
		return found[i].pos < found[j].pos
	})

	seen := make(map[string]struct{}, len(found))
	out := make([]MarkdownImage, 0, len(found))
	for _, item := range found {
		if _, ok := seen[item.img.URL]; ok {
			continue
		}
		seen[item.img.URL] = struct{}{}
		out = append(out, item.img)
	}
	return out
}

func parseMarkdownImageTarget(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "<") {
		if end := strings.IndexByte(s, '>'); end > 1 {
			return strings.TrimSpace(s[1:end])
		}
	}
	// Strip optional markdown image title (e.g. `url "title"`).
	if fields := strings.Fields(s); len(fields) > 0 {
		return fields[0]
	}
	return s
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// IsImageFile reports whether path has a supported image extension
// (.png, .jpg, .jpeg, .gif), case-insensitively.
func IsImageFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(path)))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif":
		return true
	default:
		return false
	}
}

// RenderImageFromFile decodes an image file and renders it as Unicode half-block
// 24-bit TrueColor ANSI art preserving aspect ratio within maxCols x maxRows cells.
func RenderImageFromFile(path string, maxCols, maxRows int) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open image %q: %w", path, err)
	}
	defer f.Close()

	return decodeAndRenderImage(f, maxCols, maxRows)
}

// RenderImageFromURL downloads an image with a 5s timeout and 5MB limit
// (attaching a GitHub Bearer token for github.com / githubusercontent.com hosts),
// caches the rendered ANSI string in memory, and returns the TrueColor half-block render.
func RenderImageFromURL(ctx context.Context, rawURL, ghToken string, maxCols, maxRows int) (string, error) {
	if maxCols <= 0 || maxRows <= 0 {
		return "", nil
	}

	key := imageCacheKey{url: rawURL, maxCols: maxCols, maxRows: maxRows}
	imageRenderCacheMu.Lock()
	if cached, ok := imageRenderCache[key]; ok {
		imageRenderCacheMu.Unlock()
		return cached, nil
	}
	imageRenderCacheMu.Unlock()

	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("parse image URL %q: %w", rawURL, err)
	}

	if ctx == nil {
		ctx = context.Background()
	}
	reqCtx, cancel := context.WithTimeout(ctx, imageFetchTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", fmt.Errorf("create image request: %w", err)
	}
	if ghToken != "" && parsedURL.Scheme == "https" && isGitHubHost(parsedURL.Hostname()) {
		req.Header.Set("Authorization", "Bearer "+ghToken)
	}

	client := &http.Client{
		Timeout:   imageFetchTimeout,
		Transport: imageHTTPTransport,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("stopped after 10 redirects")
			}
			if ghToken != "" && r.URL.Scheme == "https" && isGitHubHost(r.URL.Hostname()) {
				r.Header.Set("Authorization", "Bearer "+ghToken)
			} else {
				r.Header.Del("Authorization")
			}
			return nil
		},
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("fetch image %q: %w", rawURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("fetch image %q: HTTP %d", rawURL, resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return "", fmt.Errorf("read image %q: %w", rawURL, err)
	}
	if len(data) > maxImageBytes {
		return "", fmt.Errorf("image %q exceeds 5MB limit", rawURL)
	}

	rendered, err := decodeAndRenderImage(bytes.NewReader(data), maxCols, maxRows)
	if err != nil {
		return "", err
	}

	imageRenderCacheMu.Lock()
	if _, exists := imageRenderCache[key]; !exists {
		for len(imageRenderCache) >= maxImageCacheEntries {
			for k := range imageRenderCache {
				delete(imageRenderCache, k)
				break
			}
		}
	}
	imageRenderCache[key] = rendered
	imageRenderCacheMu.Unlock()

	return rendered, nil
}

func isGitHubHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	return h == "github.com" ||
		strings.HasSuffix(h, ".github.com") ||
		h == "githubusercontent.com" ||
		strings.HasSuffix(h, ".githubusercontent.com")
}

func decodeAndRenderImage(r io.Reader, maxCols, maxRows int) (string, error) {
	img, _, err := image.Decode(r)
	if err != nil {
		return "", fmt.Errorf("decode image: %w", err)
	}
	return RenderImage(img, maxCols, maxRows)
}

// RenderImage renders an in-memory image.Image using Unicode Half-Block (▀)
// 24-bit TrueColor ANSI escape sequences, preserving aspect ratio.
func RenderImage(img image.Image, maxCols, maxRows int) (string, error) {
	if img == nil {
		return "", fmt.Errorf("nil image")
	}
	if maxCols <= 0 || maxRows <= 0 {
		return "", nil
	}

	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return "", fmt.Errorf("empty image bounds: %dx%d", srcW, srcH)
	}

	maxPixW := maxCols
	maxPixH := maxRows * 2

	scale := math.Min(float64(maxPixW)/float64(srcW), float64(maxPixH)/float64(srcH))
	if scale > 1.0 {
		scale = 1.0
	}

	targetW := max(1, min(maxPixW, int(math.Round(float64(srcW)*scale))))
	targetH := max(1, min(maxPixH, int(math.Round(float64(srcH)*scale))))

	var sb strings.Builder
	// Pre-size roughly 40 bytes per terminal cell.
	sb.Grow(targetW * ((targetH + 1) / 2) * 40)

	for y := 0; y < targetH; y += 2 {
		if y > 0 {
			sb.WriteByte('\n')
		}
		hasBot := y+1 < targetH
		for x := 0; x < targetW; x++ {
			tr, tg, tb, ta := sampleTargetPixel(img, bounds, srcW, srcH, targetW, targetH, x, y)
			var br, bg, bb, ba uint8
			if hasBot {
				br, bg, bb, ba = sampleTargetPixel(img, bounds, srcW, srcH, targetW, targetH, x, y+1)
			}

			switch {
			case ta == 0 && (!hasBot || ba == 0):
				sb.WriteByte(' ')
			case ta > 0 && hasBot && ba > 0:
				fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀\x1b[0m", tr, tg, tb, br, bg, bb)
			case ta > 0:
				fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm▀\x1b[0m", tr, tg, tb)
			default:
				fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm▄\x1b[0m", br, bg, bb)
			}
		}
	}

	return sb.String(), nil
}

func sampleTargetPixel(img image.Image, bounds image.Rectangle, srcW, srcH, targetW, targetH, tx, ty int) (uint8, uint8, uint8, uint8) {
	if targetW == srcW && targetH == srcH {
		r, g, b, a := img.At(bounds.Min.X+tx, bounds.Min.Y+ty).RGBA()
		return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)
	}

	x0 := bounds.Min.X + (tx*srcW)/targetW
	x1 := bounds.Min.X + ((tx+1)*srcW)/targetW
	if x1 <= x0 {
		x1 = x0 + 1
	}
	if x1 > bounds.Max.X {
		x1 = bounds.Max.X
	}

	y0 := bounds.Min.Y + (ty*srcH)/targetH
	y1 := bounds.Min.Y + ((ty+1)*srcH)/targetH
	if y1 <= y0 {
		y1 = y0 + 1
	}
	if y1 > bounds.Max.Y {
		y1 = bounds.Max.Y
	}

	var sumR, sumG, sumB, sumA uint64
	var count uint64
	for sy := y0; sy < y1; sy++ {
		for sx := x0; sx < x1; sx++ {
			r, g, b, a := img.At(sx, sy).RGBA()
			sumR += uint64(r)
			sumG += uint64(g)
			sumB += uint64(b)
			sumA += uint64(a)
			count++
		}
	}
	if count == 0 {
		return 0, 0, 0, 0
	}
	return uint8((sumR / count) >> 8),
		uint8((sumG / count) >> 8),
		uint8((sumB / count) >> 8),
		uint8((sumA / count) >> 8)
}
