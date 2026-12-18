package analytics

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	defaultEndpoint    = "https://www.google-analytics.com/mp/collect"
	defaultHTTPTimeout = 3 * time.Second
	defaultEngagement  = 100
)

// Build-time injectable defaults via -ldflags "-X ...".
var (
	DefaultMeasurementID = ""
	DefaultAPISecret     = ""
)

// Client sends anonymous usage events to Google Analytics 4 via the
// Measurement Protocol without blocking or writing to stdout/stderr.
type Client struct {
	MeasurementID string
	APISecret     string
	ClientID      string
	AppVersion    string
	SessionID     int64
	Endpoint      string
	HTTPClient    *http.Client
	enabled       atomic.Bool
}

type mpPayload struct {
	ClientID string    `json:"client_id"`
	Events   []mpEvent `json:"events"`
}

type mpEvent struct {
	Name   string         `json:"name"`
	Params map[string]any `json:"params,omitempty"`
}

// NewClient constructs a GA4 Measurement Protocol client.
// Environment variables SPARKLEGIT_GA_MEASUREMENT_ID and SPARKLEGIT_GA_API_SECRET
// override the build-time defaults. DO_NOT_TRACK and SPARKLEGIT_NO_TELEMETRY
// disable telemetry regardless of the enabled argument.
func NewClient(clientID, appVersion string, enabled bool) *Client {
	measurementID := strings.TrimSpace(os.Getenv("SPARKLEGIT_GA_MEASUREMENT_ID"))
	if measurementID == "" {
		measurementID = strings.TrimSpace(DefaultMeasurementID)
	}
	apiSecret := strings.TrimSpace(os.Getenv("SPARKLEGIT_GA_API_SECRET"))
	if apiSecret == "" {
		apiSecret = strings.TrimSpace(DefaultAPISecret)
	}

	c := &Client{
		MeasurementID: measurementID,
		APISecret:     apiSecret,
		ClientID:      strings.TrimSpace(clientID),
		AppVersion:    strings.TrimSpace(appVersion),
		SessionID:     time.Now().Unix(),
		Endpoint:      defaultEndpoint,
		HTTPClient:    &http.Client{Timeout: defaultHTTPTimeout},
	}
	if enabled && !isTelemetryDisabledByEnv() {
		c.enabled.Store(true)
	}
	return c
}

// SetEnabled updates whether the client sends events.
func (c *Client) SetEnabled(enabled bool) {
	if c == nil {
		return
	}
	c.enabled.Store(enabled)
}

// Enabled reports whether telemetry is currently active for this client.
func (c *Client) Enabled() bool {
	if c == nil || isTelemetryDisabledByEnv() {
		return false
	}
	return c.enabled.Load()
}

// Track asynchronously sends an event to GA4 if telemetry is enabled and
// credentials/client ID are configured. Errors and timeouts are silently ignored.
func (c *Client) Track(eventName string, params map[string]any) {
	if !c.canTrack(eventName) {
		return
	}
	body, targetURL, httpClient, err := c.prepareRequest(eventName, params)
	if err != nil {
		return
	}
	go c.send(body, targetURL, httpClient, c.userAgent())
}

// TrackSync synchronously sends an event to GA4 using ctx.
// When telemetry is disabled or required fields are missing, it returns nil
// without performing any HTTP request.
func (c *Client) TrackSync(ctx context.Context, eventName string, params map[string]any) error {
	if !c.canTrack(eventName) {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	body, targetURL, httpClient, err := c.prepareRequest(eventName, params)
	if err != nil {
		return err
	}
	return doPost(ctx, httpClient, targetURL, body, c.userAgent())
}

func (c *Client) canTrack(eventName string) bool {
	return c != nil &&
		c.Enabled() &&
		c.MeasurementID != "" &&
		c.APISecret != "" &&
		c.ClientID != "" &&
		eventName != ""
}

func (c *Client) prepareRequest(eventName string, params map[string]any) ([]byte, string, *http.Client, error) {
	merged := make(map[string]any, len(params)+5)
	for k, v := range params {
		if b, ok := v.(bool); ok {
			merged[k] = strconv.FormatBool(b)
			continue
		}
		merged[k] = v
	}
	if _, ok := merged["session_id"]; !ok {
		merged["session_id"] = c.SessionID
	}
	if _, ok := merged["app_version"]; !ok {
		merged["app_version"] = c.AppVersion
	}
	if _, ok := merged["os"]; !ok {
		merged["os"] = runtime.GOOS
	}
	if _, ok := merged["arch"]; !ok {
		merged["arch"] = runtime.GOARCH
	}
	if _, ok := merged["engagement_time_msec"]; !ok {
		merged["engagement_time_msec"] = defaultEngagement
	}

	payload := mpPayload{
		ClientID: c.ClientID,
		Events: []mpEvent{
			{
				Name:   eventName,
				Params: merged,
			},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, "", nil, err
	}

	endpoint := c.Endpoint
	if endpoint == "" {
		endpoint = defaultEndpoint
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, "", nil, err
	}
	q := u.Query()
	q.Set("measurement_id", c.MeasurementID)
	q.Set("api_secret", c.APISecret)
	u.RawQuery = q.Encode()

	httpClient := c.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPTimeout}
	}
	return body, u.String(), httpClient, nil
}

func (c *Client) userAgent() string {
	ver := ""
	if c != nil {
		ver = strings.TrimSpace(c.AppVersion)
	}
	if ver == "" {
		ver = "dev"
	}
	return "SparkleGit/" + ver
}

func (c *Client) send(body []byte, targetURL string, httpClient *http.Client, ua string) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultHTTPTimeout)
	defer cancel()
	_ = doPost(ctx, httpClient, targetURL, body, ua)
}

func doPost(ctx context.Context, httpClient *http.Client, targetURL string, body []byte, userAgent string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if userAgent != "" {
		req.Header.Set("User-Agent", userAgent)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("ga4 measurement protocol returned status %d", resp.StatusCode)
	}
	return nil
}

func isTelemetryDisabledByEnv() bool {
	return isEnvOptOut("DO_NOT_TRACK") || isEnvOptOut("SPARKLEGIT_NO_TELEMETRY")
}

func isEnvOptOut(key string) bool {
	val := strings.TrimSpace(os.Getenv(key))
	return val == "1" || strings.EqualFold(val, "true")
}
