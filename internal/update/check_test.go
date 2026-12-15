package update

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func withMockHTTPClient(t *testing.T, fn roundTripFunc) {
	t.Helper()
	prev := HTTPClient
	HTTPClient = &http.Client{Transport: fn}
	t.Cleanup(func() { HTTPClient = prev })
}

func TestIsNewer(t *testing.T) {
	cases := []struct {
		name    string
		latest  string
		current string
		want    bool
	}{
		{name: "patch bump", latest: "v0.0.9", current: "v0.0.8", want: true},
		{name: "double digit patch", latest: "v0.0.10", current: "v0.0.9", want: true},
		{name: "minor bump", latest: "v0.1.0", current: "v0.0.9", want: true},
		{name: "major bump", latest: "v1.0.0", current: "v0.99.99", want: true},
		{name: "without v prefix", latest: "0.2.1", current: "0.2.0", want: true},
		{name: "mixed v prefix", latest: "0.2.1", current: "v0.2.0", want: true},
		{name: "hyphen suffix on current", latest: "v0.0.9", current: "v0.0.8-3-gabcdef", want: true},
		{name: "hyphen suffix on latest", latest: "v0.0.10-rc1", current: "v0.0.9", want: true},
		{name: "equal versions", latest: "v0.0.9", current: "v0.0.9", want: false},
		{name: "equal with suffix", latest: "v0.0.9-rc1", current: "v0.0.9", want: false},
		{name: "older patch", latest: "v0.0.8", current: "v0.0.9", want: false},
		{name: "older minor", latest: "v0.1.9", current: "v0.2.0", want: false},
		{name: "older major", latest: "v0.9.9", current: "v1.0.0", want: false},
		{name: "empty latest", latest: "", current: "v0.0.1", want: false},
		{name: "empty current", latest: "v0.0.2", current: "", want: false},
		{name: "missing patch", latest: "v0.1", current: "v0.0.1", want: false},
		{name: "extra segment", latest: "v0.0.2.1", current: "v0.0.1", want: false},
		{name: "non numeric", latest: "v0.0.x", current: "v0.0.1", want: false},
		{name: "plus sign in segment", latest: "v0.0.+2", current: "v0.0.1", want: false},
		{name: "dev string", latest: "dev", current: "v0.0.1", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsNewer(tc.latest, tc.current); got != tc.want {
				t.Fatalf("IsNewer(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
			}
		})
	}
}

func TestCheckLatestFromURL(t *testing.T) {
	t.Run("newer version with headers and html_url", func(t *testing.T) {
		var gotURL, gotUA, gotAccept string
		withMockHTTPClient(t, func(r *http.Request) (*http.Response, error) {
			gotURL = r.URL.String()
			gotUA = r.Header.Get("User-Agent")
			gotAccept = r.Header.Get("Accept")
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"tag_name":"v0.0.10","html_url":"https://github.com/lawnect/sparklegit/releases/tag/v0.0.10"}`)),
			}, nil
		})

		res, err := CheckLatestFromURL(context.Background(), "https://example.invalid/releases/latest", "v0.0.9")
		if err != nil {
			t.Fatalf("CheckLatestFromURL() error: %v", err)
		}
		if gotURL != "https://example.invalid/releases/latest" {
			t.Fatalf("URL = %q, want %q", gotURL, "https://example.invalid/releases/latest")
		}
		if gotUA != "SparkleGit/v0.0.9" {
			t.Fatalf("User-Agent = %q, want %q", gotUA, "SparkleGit/v0.0.9")
		}
		if gotAccept != "application/vnd.github+json" {
			t.Fatalf("Accept = %q, want %q", gotAccept, "application/vnd.github+json")
		}
		if !res.Available || res.LatestVersion != "v0.0.10" || res.ReleaseURL != "https://github.com/lawnect/sparklegit/releases/tag/v0.0.10" {
			t.Fatalf("unexpected result: %+v", res)
		}
	})

	t.Run("fallback html_url and up-to-date version", func(t *testing.T) {
		withMockHTTPClient(t, func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"tag_name":"v0.0.9"}`)),
			}, nil
		})

		res, err := CheckLatestFromURL(context.Background(), "https://example.invalid/releases/latest", "v0.0.9")
		if err != nil {
			t.Fatalf("CheckLatestFromURL() error: %v", err)
		}
		if res.Available {
			t.Fatalf("expected Available=false for same version, got %+v", res)
		}
		if res.ReleaseURL != DefaultReleasesHTMLURL {
			t.Fatalf("ReleaseURL = %q, want fallback %q", res.ReleaseURL, DefaultReleasesHTMLURL)
		}
	})

	t.Run("non-200 status returns error", func(t *testing.T) {
		withMockHTTPClient(t, func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil
		})

		if _, err := CheckLatestFromURL(context.Background(), "https://example.invalid/releases/latest", "v0.0.9"); err == nil {
			t.Fatalf("expected error on 503 status")
		}
	})
}
