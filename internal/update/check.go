package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultLatestReleaseAPIURL = "https://api.github.com/repos/lawnect/sparklegit/releases/latest"
	DefaultReleasesHTMLURL     = "https://github.com/lawnect/sparklegit/releases/latest"
	defaultRequestTimeout      = 4 * time.Second
)

// LatestReleaseURL is the endpoint queried by CheckLatest.
// Tests may override it or call CheckLatestFromURL directly.
var LatestReleaseURL = DefaultLatestReleaseAPIURL

// HTTPClient is used by CheckLatestFromURL to execute HTTP requests.
// Tests may override it with a custom Transport to avoid opening sockets.
var HTTPClient = &http.Client{Timeout: defaultRequestTimeout}

// Result describes the outcome of checking for a newer SparkleGit release.
type Result struct {
	LatestVersion string
	ReleaseURL    string
	Available     bool
}

type githubRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
}

// CheckLatest queries LatestReleaseURL for the newest release and compares it
// against currentVersion.
func CheckLatest(ctx context.Context, currentVersion string) (Result, error) {
	return CheckLatestFromURL(ctx, LatestReleaseURL, currentVersion)
}

// CheckLatestFromURL queries endpointURL for the newest GitHub release and
// reports whether it is newer than currentVersion.
func CheckLatestFromURL(ctx context.Context, endpointURL, currentVersion string) (Result, error) {
	if strings.TrimSpace(endpointURL) == "" {
		endpointURL = DefaultLatestReleaseAPIURL
	}
	if ctx == nil {
		ctx = context.Background()
	}
	reqCtx, cancel := context.WithTimeout(ctx, defaultRequestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpointURL, nil)
	if err != nil {
		return Result{}, fmt.Errorf("create update request: %w", err)
	}
	uaVersion := strings.TrimSpace(currentVersion)
	if uaVersion == "" {
		uaVersion = "unknown"
	}
	req.Header.Set("User-Agent", "SparkleGit/"+uaVersion)
	req.Header.Set("Accept", "application/vnd.github+json")

	client := HTTPClient
	if client == nil {
		client = &http.Client{Timeout: defaultRequestTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return Result{}, fmt.Errorf("fetch latest release: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return Result{}, fmt.Errorf("unexpected release status %d", resp.StatusCode)
	}

	var rel githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return Result{}, fmt.Errorf("decode release response: %w", err)
	}

	latest := strings.TrimSpace(rel.TagName)
	releaseURL := strings.TrimSpace(rel.HTMLURL)
	if releaseURL == "" {
		releaseURL = DefaultReleasesHTMLURL
	}
	return Result{
		LatestVersion: latest,
		ReleaseURL:    releaseURL,
		Available:     IsNewer(latest, currentVersion),
	}, nil
}

// IsNewer reports whether latest represents a strictly newer vMAJOR.MINOR.PATCH
// version than current. Optional leading "v"/"V" and "-..." suffixes are ignored.
// It returns false if either string cannot be parsed or latest <= current.
func IsNewer(latest, current string) bool {
	lMaj, lMin, lPat, okL := parseSemver(latest)
	cMaj, cMin, cPat, okC := parseSemver(current)
	if !okL || !okC {
		return false
	}
	if lMaj != cMaj {
		return lMaj > cMaj
	}
	if lMin != cMin {
		return lMin > cMin
	}
	return lPat > cPat
}

func parseSemver(raw string) (major, minor, patch int, ok bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, 0, 0, false
	}
	if strings.HasPrefix(s, "v") || strings.HasPrefix(s, "V") {
		s = s[1:]
	}
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	nums := make([]int, 3)
	for i, part := range parts {
		if part == "" || !isASCIIDigits(part) {
			return 0, 0, 0, false
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return 0, 0, 0, false
		}
		nums[i] = n
	}
	return nums[0], nums[1], nums[2], true
}

func isASCIIDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
