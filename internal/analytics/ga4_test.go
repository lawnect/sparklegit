package analytics

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func TestTrackSyncPayloadAndQueryParams(t *testing.T) {
	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("SPARKLEGIT_NO_TELEMETRY", "")
	t.Setenv("SPARKLEGIT_GA_MEASUREMENT_ID", "G-TEST12345")
	t.Setenv("SPARKLEGIT_GA_API_SECRET", "secret-xyz")

	var gotMethod string
	var gotContentType string
	var gotUserAgent string
	var gotMeasurementID string
	var gotAPISecret string
	var gotBody []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotContentType = r.Header.Get("Content-Type")
		gotUserAgent = r.Header.Get("User-Agent")
		gotMeasurementID = r.URL.Query().Get("measurement_id")
		gotAPISecret = r.URL.Query().Get("api_secret")
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("ReadAll(r.Body) error: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	client := NewClient("550e8400-e29b-41d4-a716-446655440000", "1.2.3", true)
	if client.SessionID <= 0 {
		t.Fatalf("client.SessionID = %d, want > 0", client.SessionID)
	}
	client.Endpoint = srv.URL

	err := client.TrackSync(context.Background(), "app_launch", map[string]any{
		"theme":  "sparkle-dark",
		"layout": "vertical",
	})
	if err != nil {
		t.Fatalf("TrackSync() unexpected error: %v", err)
	}

	if gotMethod != http.MethodPost {
		t.Fatalf("HTTP method = %q, want %q", gotMethod, http.MethodPost)
	}
	if gotContentType != "application/json" {
		t.Fatalf("Content-Type = %q, want %q", gotContentType, "application/json")
	}
	if gotUserAgent != "SparkleGit/1.2.3" {
		t.Fatalf("User-Agent = %q, want %q", gotUserAgent, "SparkleGit/1.2.3")
	}
	if gotMeasurementID != "G-TEST12345" {
		t.Fatalf("measurement_id query param = %q, want %q", gotMeasurementID, "G-TEST12345")
	}
	if gotAPISecret != "secret-xyz" {
		t.Fatalf("api_secret query param = %q, want %q", gotAPISecret, "secret-xyz")
	}

	var parsed struct {
		ClientID string `json:"client_id"`
		Events   []struct {
			Name   string         `json:"name"`
			Params map[string]any `json:"params"`
		} `json:"events"`
	}
	if err := json.Unmarshal(gotBody, &parsed); err != nil {
		t.Fatalf("Unmarshal payload error: %v (body=%s)", err, string(gotBody))
	}

	if parsed.ClientID != "550e8400-e29b-41d4-a716-446655440000" {
		t.Fatalf("payload client_id = %q, want %q", parsed.ClientID, "550e8400-e29b-41d4-a716-446655440000")
	}
	if len(parsed.Events) != 1 {
		t.Fatalf("len(events) = %d, want 1", len(parsed.Events))
	}
	ev := parsed.Events[0]
	if ev.Name != "app_launch" {
		t.Fatalf("events[0].name = %q, want %q", ev.Name, "app_launch")
	}
	if gotSessionID, ok := ev.Params["session_id"].(float64); !ok || gotSessionID <= 0 {
		t.Fatalf("params.session_id = %v (%T), want > 0", ev.Params["session_id"], ev.Params["session_id"])
	} else if gotSessionID != float64(client.SessionID) {
		t.Fatalf("params.session_id = %v, want %v", gotSessionID, float64(client.SessionID))
	}
	if ev.Params["app_version"] != "1.2.3" {
		t.Fatalf("params.app_version = %v, want %q", ev.Params["app_version"], "1.2.3")
	}
	if ev.Params["os"] != runtime.GOOS {
		t.Fatalf("params.os = %v, want %q", ev.Params["os"], runtime.GOOS)
	}
	if ev.Params["arch"] != runtime.GOARCH {
		t.Fatalf("params.arch = %v, want %q", ev.Params["arch"], runtime.GOARCH)
	}
	if ev.Params["engagement_time_msec"] != float64(100) {
		t.Fatalf("params.engagement_time_msec = %v, want 100", ev.Params["engagement_time_msec"])
	}
	if ev.Params["theme"] != "sparkle-dark" {
		t.Fatalf("params.theme = %v, want %q", ev.Params["theme"], "sparkle-dark")
	}
	if ev.Params["layout"] != "vertical" {
		t.Fatalf("params.layout = %v, want %q", ev.Params["layout"], "vertical")
	}
}

func TestTrackSkipsWhenDisabledOrMissingFields(t *testing.T) {
	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("SPARKLEGIT_NO_TELEMETRY", "")
	t.Setenv("SPARKLEGIT_GA_MEASUREMENT_ID", "")
	t.Setenv("SPARKLEGIT_GA_API_SECRET", "")

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	t.Run("nil client", func(t *testing.T) {
		var nilClient *Client
		nilClient.Track("app_launch", nil)
		if err := nilClient.TrackSync(context.Background(), "app_launch", nil); err != nil {
			t.Fatalf("nilClient.TrackSync() error = %v, want nil", err)
		}
	})

	t.Run("disabled at construction", func(t *testing.T) {
		c := NewClient("cid-1", "1.0.0", false)
		c.MeasurementID = "G-TEST"
		c.APISecret = "sec"
		c.Endpoint = srv.URL
		if err := c.TrackSync(context.Background(), "app_launch", nil); err != nil {
			t.Fatalf("TrackSync() error = %v", err)
		}
	})

	t.Run("opted out via SetEnabled(false)", func(t *testing.T) {
		c := NewClient("cid-1", "1.0.0", true)
		c.MeasurementID = "G-TEST"
		c.APISecret = "sec"
		c.Endpoint = srv.URL
		c.SetEnabled(false)
		if c.Enabled() {
			t.Fatalf("Enabled() = true after SetEnabled(false)")
		}
		if err := c.TrackSync(context.Background(), "app_launch", nil); err != nil {
			t.Fatalf("TrackSync() error = %v", err)
		}
	})

	t.Run("missing measurement ID", func(t *testing.T) {
		c := NewClient("cid-1", "1.0.0", true)
		c.APISecret = "sec"
		c.Endpoint = srv.URL
		if err := c.TrackSync(context.Background(), "app_launch", nil); err != nil {
			t.Fatalf("TrackSync() error = %v", err)
		}
	})

	t.Run("missing api secret", func(t *testing.T) {
		c := NewClient("cid-1", "1.0.0", true)
		c.MeasurementID = "G-TEST"
		c.Endpoint = srv.URL
		if err := c.TrackSync(context.Background(), "app_launch", nil); err != nil {
			t.Fatalf("TrackSync() error = %v", err)
		}
	})

	t.Run("missing client ID", func(t *testing.T) {
		c := NewClient("", "1.0.0", true)
		c.MeasurementID = "G-TEST"
		c.APISecret = "sec"
		c.Endpoint = srv.URL
		if err := c.TrackSync(context.Background(), "app_launch", nil); err != nil {
			t.Fatalf("TrackSync() error = %v", err)
		}
	})

	t.Run("empty event name", func(t *testing.T) {
		c := NewClient("cid-1", "1.0.0", true)
		c.MeasurementID = "G-TEST"
		c.APISecret = "sec"
		c.Endpoint = srv.URL
		if err := c.TrackSync(context.Background(), "", nil); err != nil {
			t.Fatalf("TrackSync() error = %v", err)
		}
	})

	t.Run("DO_NOT_TRACK disables client", func(t *testing.T) {
		t.Setenv("DO_NOT_TRACK", "1")
		c := NewClient("cid-1", "1.0.0", true)
		c.MeasurementID = "G-TEST"
		c.APISecret = "sec"
		c.Endpoint = srv.URL
		if c.Enabled() {
			t.Fatalf("Enabled() = true when DO_NOT_TRACK=1, want false")
		}
		if err := c.TrackSync(context.Background(), "app_launch", nil); err != nil {
			t.Fatalf("TrackSync() error = %v", err)
		}
	})

	t.Run("SPARKLEGIT_NO_TELEMETRY disables client", func(t *testing.T) {
		t.Setenv("SPARKLEGIT_NO_TELEMETRY", "true")
		c := NewClient("cid-1", "1.0.0", true)
		c.MeasurementID = "G-TEST"
		c.APISecret = "sec"
		c.Endpoint = srv.URL
		if c.Enabled() {
			t.Fatalf("Enabled() = true when SPARKLEGIT_NO_TELEMETRY=true, want false")
		}
		if err := c.TrackSync(context.Background(), "app_launch", nil); err != nil {
			t.Fatalf("TrackSync() error = %v", err)
		}
	})

	if hits.Load() != 0 {
		t.Fatalf("received %d HTTP requests, want 0", hits.Load())
	}
}

func TestNewClientFallsBackToPackageDefaults(t *testing.T) {
	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("SPARKLEGIT_NO_TELEMETRY", "")
	t.Setenv("SPARKLEGIT_GA_MEASUREMENT_ID", "")
	t.Setenv("SPARKLEGIT_GA_API_SECRET", "")

	origID, origSecret := DefaultMeasurementID, DefaultAPISecret
	DefaultMeasurementID = "G-BUILDTIME"
	DefaultAPISecret = "buildtime-secret"
	t.Cleanup(func() {
		DefaultMeasurementID = origID
		DefaultAPISecret = origSecret
	})

	c := NewClient("cid-1", "2.0.0", true)
	if c.MeasurementID != "G-BUILDTIME" {
		t.Fatalf("MeasurementID = %q, want %q", c.MeasurementID, "G-BUILDTIME")
	}
	if c.APISecret != "buildtime-secret" {
		t.Fatalf("APISecret = %q, want %q", c.APISecret, "buildtime-secret")
	}
	if c.Endpoint != defaultEndpoint {
		t.Fatalf("Endpoint = %q, want %q", c.Endpoint, defaultEndpoint)
	}
}

func TestTrackAsyncSendsRequest(t *testing.T) {
	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("SPARKLEGIT_NO_TELEMETRY", "")
	t.Setenv("SPARKLEGIT_GA_MEASUREMENT_ID", "G-ASYNC")
	t.Setenv("SPARKLEGIT_GA_API_SECRET", "async-sec")

	done := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		done <- string(body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	c := NewClient("cid-async", "0.9.0", true)
	c.Endpoint = srv.URL

	params := map[string]any{"view": "changes"}
	c.Track("view_open", params)
	// Mutating caller map after Track must not race.
	params["view"] = "mutated"

	select {
	case body := <-done:
		if body == "" {
			t.Fatalf("expected non-empty body from async Track")
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for async Track request")
	}
}

func TestTrackSyncNormalizesBoolParams(t *testing.T) {
	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("SPARKLEGIT_NO_TELEMETRY", "")
	t.Setenv("SPARKLEGIT_GA_MEASUREMENT_ID", "G-BOOL")
	t.Setenv("SPARKLEGIT_GA_API_SECRET", "bool-sec")

	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		gotBody, err = io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("ReadAll(r.Body) error: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	client := NewClient("cid-bool", "1.2.3", true)
	client.Endpoint = srv.URL

	err := client.TrackSync(context.Background(), "feature_toggle", map[string]any{
		"flag_on":  true,
		"flag_off": false,
		"count":    3,
		"label":    "test",
	})
	if err != nil {
		t.Fatalf("TrackSync() unexpected error: %v", err)
	}

	var parsed struct {
		Events []struct {
			Params map[string]any `json:"params"`
		} `json:"events"`
	}
	if err := json.Unmarshal(gotBody, &parsed); err != nil {
		t.Fatalf("Unmarshal payload error: %v (body=%s)", err, string(gotBody))
	}
	if len(parsed.Events) != 1 {
		t.Fatalf("len(events) = %d, want 1", len(parsed.Events))
	}
	params := parsed.Events[0].Params
	if got, ok := params["flag_on"].(string); !ok || got != "true" {
		t.Fatalf("params.flag_on = %#v (%T), want %q", params["flag_on"], params["flag_on"], "true")
	}
	if got, ok := params["flag_off"].(string); !ok || got != "false" {
		t.Fatalf("params.flag_off = %#v (%T), want %q", params["flag_off"], params["flag_off"], "false")
	}
	if params["count"] != float64(3) {
		t.Fatalf("params.count = %#v, want 3", params["count"])
	}
	if params["label"] != "test" {
		t.Fatalf("params.label = %#v, want %q", params["label"], "test")
	}
}

func TestTrackSyncUserAgentHeader(t *testing.T) {
	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("SPARKLEGIT_NO_TELEMETRY", "")
	t.Setenv("SPARKLEGIT_GA_MEASUREMENT_ID", "G-UA")
	t.Setenv("SPARKLEGIT_GA_API_SECRET", "ua-sec")

	cases := []struct {
		name       string
		appVersion string
		wantUA     string
	}{
		{
			name:       "with app version",
			appVersion: "2.4.1",
			wantUA:     "SparkleGit/2.4.1",
		},
		{
			name:       "empty app version falls back to dev",
			appVersion: "",
			wantUA:     "SparkleGit/dev",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotUA string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotUA = r.Header.Get("User-Agent")
				w.WriteHeader(http.StatusNoContent)
			}))
			defer srv.Close()

			client := NewClient("cid-ua", tc.appVersion, true)
			client.Endpoint = srv.URL

			if err := client.TrackSync(context.Background(), "app_launch", nil); err != nil {
				t.Fatalf("TrackSync() unexpected error: %v", err)
			}
			if gotUA != tc.wantUA {
				t.Fatalf("User-Agent = %q, want %q", gotUA, tc.wantUA)
			}
		})
	}
}
