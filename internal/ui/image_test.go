package ui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestImageExtractMarkdownImages(t *testing.T) {
	md := `
# Release Notes

First HTML image:
<img src="https://example.com/one.png" alt="First" width="400" />

Second markdown image:
![Second](https://example.com/two.jpg "optional title")

Duplicate URL in HTML:
<img alt="Duplicate" src='https://example.com/one.png'>

Duplicate URL in Markdown:
![Dup MD](https://example.com/two.jpg)

Third image with empty alt:
![](https://github.com/user-attachments/assets/three.gif)

Fourth HTML without alt:
<IMG SRC="https://example.com/four.jpeg">
`

	got := ExtractMarkdownImages(md)
	want := []MarkdownImage{
		{Alt: "First", URL: "https://example.com/one.png"},
		{Alt: "Second", URL: "https://example.com/two.jpg"},
		{Alt: "", URL: "https://github.com/user-attachments/assets/three.gif"},
		{Alt: "", URL: "https://example.com/four.jpeg"},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExtractMarkdownImages() = %#v, want %#v", got, want)
	}
}

func TestImageIsImageFile(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"screenshot.png", true},
		{"assets/PHOTO.JPG", true},
		{"assets/photo.Jpeg", true},
		{"anim.GiF", true},
		{"main.go", false},
		{"vector.svg", false},
		{"README.md", false},
		{"noext", false},
		{"", false},
	}

	for _, tc := range cases {
		if got := IsImageFile(tc.path); got != tc.want {
			t.Errorf("IsImageFile(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestImageRenderSynthetic4x4PNG(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	green := color.NRGBA{R: 0, G: 255, B: 0, A: 255}
	blue := color.NRGBA{R: 0, G: 0, B: 255, A: 255}
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}

	for x := 0; x < 4; x++ {
		img.SetNRGBA(x, 0, red)
		img.SetNRGBA(x, 1, green)
		img.SetNRGBA(x, 2, blue)
		img.SetNRGBA(x, 3, white)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}

	rendered, err := decodeAndRenderImage(bytes.NewReader(buf.Bytes()), 80, 24)
	if err != nil {
		t.Fatalf("decodeAndRenderImage: %v", err)
	}

	lines := strings.Split(rendered, "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 terminal rows for 4x4 image, got %d:\n%q", len(lines), rendered)
	}

	wantRow0 := strings.Repeat("\x1b[38;2;255;0;0m\x1b[48;2;0;255;0m▀\x1b[0m", 4)
	wantRow1 := strings.Repeat("\x1b[38;2;0;0;255m\x1b[48;2;255;255;255m▀\x1b[0m", 4)
	if lines[0] != wantRow0 {
		t.Errorf("row 0 = %q, want %q", lines[0], wantRow0)
	}
	if lines[1] != wantRow1 {
		t.Errorf("row 1 = %q, want %q", lines[1], wantRow1)
	}

	// Also verify RenderImageFromFile reads and renders the same PNG file cleanly.
	tmpFile := filepath.Join(t.TempDir(), "test.png")
	if err := os.WriteFile(tmpFile, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("os.WriteFile: %v", err)
	}
	fromFile, err := RenderImageFromFile(tmpFile, 80, 24)
	if err != nil {
		t.Fatalf("RenderImageFromFile: %v", err)
	}
	if fromFile != rendered {
		t.Errorf("RenderImageFromFile mismatch:\ngot:  %q\nwant: %q", fromFile, rendered)
	}

	// Verify downscaling preserves aspect ratio within maxCols x maxRows.
	scaled, err := decodeAndRenderImage(bytes.NewReader(buf.Bytes()), 2, 1)
	if err != nil {
		t.Fatalf("decodeAndRenderImage scaled: %v", err)
	}
	scaledLines := strings.Split(scaled, "\n")
	if len(scaledLines) != 1 {
		t.Fatalf("expected 1 row when maxRows=1, got %d", len(scaledLines))
	}
	if count := strings.Count(scaledLines[0], "▀"); count != 2 {
		t.Errorf("expected 2 columns when maxCols=2, got %d", count)
	}
}

func TestImageRenderFromURLAndCache(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	img.SetNRGBA(1, 0, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	img.SetNRGBA(0, 1, color.NRGBA{R: 40, G: 50, B: 60, A: 255})
	img.SetNRGBA(1, 1, color.NRGBA{R: 40, G: 50, B: 60, A: 255})

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	pngBytes := buf.Bytes()

	prevTransport := imageHTTPTransport
	imageRenderCacheMu.Lock()
	imageRenderCache = make(map[imageCacheKey]string)
	imageRenderCacheMu.Unlock()
	defer func() {
		imageHTTPTransport = prevTransport
	}()

	var hits atomic.Int32
	var gotAuthGH, gotAuthExt string
	imageHTTPTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		hits.Add(1)
		switch r.URL.Host {
		case "private-user-images.githubusercontent.com":
			gotAuthGH = r.Header.Get("Authorization")
		case "example.com":
			gotAuthExt = r.Header.Get("Authorization")
		case "oversize.example.com":
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(make([]byte, maxImageBytes+10))),
				Header:     make(http.Header),
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(bytes.NewReader(pngBytes)),
			Header:     http.Header{"Content-Type": []string{"image/png"}},
		}, nil
	})

	ghURL := "https://private-user-images.githubusercontent.com/123/img.png"
	first, err := RenderImageFromURL(context.Background(), ghURL, "secret-token", 10, 10)
	if err != nil {
		t.Fatalf("RenderImageFromURL first: %v", err)
	}
	second, err := RenderImageFromURL(context.Background(), ghURL, "secret-token", 10, 10)
	if err != nil {
		t.Fatalf("RenderImageFromURL second: %v", err)
	}
	if first != second {
		t.Fatalf("cached output mismatch: %q vs %q", first, second)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 HTTP request due to cache, got %d", hits.Load())
	}
	if gotAuthGH != "Bearer secret-token" {
		t.Errorf("expected Bearer token on githubusercontent.com, got %q", gotAuthGH)
	}
	if !strings.Contains(first, "\x1b[38;2;10;20;30m\x1b[48;2;40;50;60m▀\x1b[0m") {
		t.Errorf("unexpected rendered output: %q", first)
	}

	if _, err := RenderImageFromURL(context.Background(), "https://example.com/public.png", "secret-token", 10, 10); err != nil {
		t.Fatalf("RenderImageFromURL external: %v", err)
	}
	if gotAuthExt != "" {
		t.Errorf("expected no Authorization header on non-GitHub host, got %q", gotAuthExt)
	}

	if _, err := RenderImageFromURL(context.Background(), "https://oversize.example.com/big.png", "", 10, 10); err == nil {
		t.Errorf("expected error for >5MB image, got nil")
	}
}
