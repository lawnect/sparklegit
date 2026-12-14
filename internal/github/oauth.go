package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"time"
)

const (
	defaultDeviceCodeURL  = "https://github.com/login/device/code"
	defaultAccessTokenURL = "https://github.com/login/oauth/access_token"
	deviceGrantType       = "urn:ietf:params:oauth:grant-type:device_code"
	maxOAuthResponseBytes = 1 << 20 // 1 MiB
)

var (
	deviceCodeURL   = defaultDeviceCodeURL
	accessTokenURL  = defaultAccessTokenURL
	oauthHTTPClient = &http.Client{Timeout: 30 * time.Second}
	pollTickUnit    = time.Second
)

var defaultOAuthScopes = []string{"repo", "read:user", "user:email"}

// DeviceCodeResponse is returned by GitHub's OAuth device authorization endpoint.
type DeviceCodeResponse struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

// HasGHCLI reports whether the GitHub CLI (`gh`) binary is available on PATH.
func HasGHCLI() bool {
	_, err := exec.LookPath("gh")
	return err == nil
}

// TokenFromGHCLI retrieves the active OAuth token from `gh auth token` with a 3s timeout.
func TokenFromGHCLI(ctx context.Context) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	cmd := exec.CommandContext(runCtx, "gh", "auth", "token")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return "", fmt.Errorf("gh auth token failed: %s", msg)
		}
		return "", fmt.Errorf("gh auth token failed (run 'gh auth login' first): %w", err)
	}
	token := strings.TrimSpace(stdout.String())
	if token == "" {
		return "", errors.New("gh auth token returned empty token (run 'gh auth login' first)")
	}
	return token, nil
}

// RequestDeviceCode initiates GitHub's OAuth Device Flow.
// If scopes is empty, it defaults to ["repo", "read:user", "user:email"].
func RequestDeviceCode(ctx context.Context, clientID string, scopes []string) (*DeviceCodeResponse, error) {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return nil, errors.New("github client ID is required")
	}
	if len(scopes) == 0 {
		scopes = defaultOAuthScopes
	}

	form := url.Values{}
	form.Set("client_id", clientID)
	form.Set("scope", strings.Join(scopes, " "))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, deviceCodeURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("build device code request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "sparklegit")

	resp, err := oauthHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request device code: %w", err)
	}
	defer resp.Body.Close()

	body, err := readLimitedBody(resp.Body, maxOAuthResponseBytes)
	if err != nil {
		return nil, fmt.Errorf("read device code response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("device code request failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var payload struct {
		DeviceCodeResponse
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode device code response: %w", err)
	}
	if payload.Error != "" {
		if payload.ErrorDescription != "" {
			return nil, fmt.Errorf("github oauth error (%s): %s", payload.Error, payload.ErrorDescription)
		}
		return nil, fmt.Errorf("github oauth error: %s", payload.Error)
	}
	if payload.DeviceCode == "" || payload.UserCode == "" {
		return nil, errors.New("incomplete device code response from github")
	}
	if payload.Interval <= 0 {
		payload.Interval = 5
	}

	result := payload.DeviceCodeResponse
	return &result, nil
}

// PollAccessToken polls GitHub's OAuth token endpoint until the user authorizes
// the device code, the code expires, access is denied, or ctx is cancelled.
func PollAccessToken(ctx context.Context, clientID, deviceCode string, interval int) (string, error) {
	clientID = strings.TrimSpace(clientID)
	deviceCode = strings.TrimSpace(deviceCode)
	if clientID == "" {
		return "", errors.New("github client ID is required")
	}
	if deviceCode == "" {
		return "", errors.New("device code is required")
	}
	if interval <= 0 {
		interval = 5
	}

	wait := time.Duration(interval) * pollTickUnit

	for {
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", ctx.Err()
		case <-timer.C:
		}

		token, errCode, errDesc, err := exchangeDeviceCode(ctx, clientID, deviceCode)
		if err != nil {
			return "", err
		}
		if token != "" {
			return token, nil
		}

		switch errCode {
		case "authorization_pending":
			continue
		case "slow_down":
			interval += 5
			wait = time.Duration(interval) * pollTickUnit
			continue
		case "expired_token":
			return "", formatOAuthError("device code expired", errDesc)
		case "access_denied":
			return "", formatOAuthError("authorization denied", errDesc)
		default:
			if errCode == "" {
				return "", errors.New("unexpected empty oauth token response")
			}
			return "", formatOAuthError(fmt.Sprintf("github oauth error (%s)", errCode), errDesc)
		}
	}
}

func exchangeDeviceCode(ctx context.Context, clientID, deviceCode string) (token, errCode, errDesc string, err error) {
	form := url.Values{}
	form.Set("client_id", clientID)
	form.Set("device_code", deviceCode)
	form.Set("grant_type", deviceGrantType)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, accessTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", "", fmt.Errorf("build access token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "sparklegit")

	resp, err := oauthHTTPClient.Do(req)
	if err != nil {
		return "", "", "", fmt.Errorf("poll access token: %w", err)
	}
	defer resp.Body.Close()

	body, err := readLimitedBody(resp.Body, maxOAuthResponseBytes)
	if err != nil {
		return "", "", "", fmt.Errorf("read access token response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", "", fmt.Errorf("access token request failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var payload struct {
		AccessToken      string `json:"access_token"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", "", "", fmt.Errorf("decode access token response: %w", err)
	}

	return payload.AccessToken, payload.Error, payload.ErrorDescription, nil
}

func formatOAuthError(prefix, desc string) error {
	if strings.TrimSpace(desc) != "" {
		return fmt.Errorf("%s: %s", prefix, strings.TrimSpace(desc))
	}
	return errors.New(prefix)
}
