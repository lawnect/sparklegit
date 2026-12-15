package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRequestDeviceCode(t *testing.T) {
	var gotClientID, gotScope, gotAccept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		gotAccept = r.Header.Get("Accept")
		if err := r.ParseForm(); err != nil {
			t.Fatalf("ParseForm error: %v", err)
		}
		gotClientID = r.FormValue("client_id")
		gotScope = r.FormValue("scope")

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(DeviceCodeResponse{
			DeviceCode:      "dev-123",
			UserCode:        "ABCD-1234",
			VerificationURI: "https://github.com/login/device",
			ExpiresIn:       900,
			Interval:        5,
		})
	}))
	defer srv.Close()

	origURL := deviceCodeURL
	deviceCodeURL = srv.URL
	t.Cleanup(func() { deviceCodeURL = origURL })

	resp, err := RequestDeviceCode(context.Background(), "client-abc", nil)
	if err != nil {
		t.Fatalf("RequestDeviceCode() error: %v", err)
	}
	if gotAccept != "application/json" {
		t.Fatalf("Accept header = %q, want application/json", gotAccept)
	}
	if gotClientID != "client-abc" {
		t.Fatalf("client_id = %q, want client-abc", gotClientID)
	}
	if gotScope != "repo read:user user:email" {
		t.Fatalf("scope = %q, want default scopes", gotScope)
	}
	if resp.DeviceCode != "dev-123" || resp.UserCode != "ABCD-1234" || resp.Interval != 5 {
		t.Fatalf("unexpected DeviceCodeResponse: %+v", resp)
	}
}

func TestPollAccessTokenFlow(t *testing.T) {
	origTick := pollTickUnit
	pollTickUnit = time.Millisecond
	t.Cleanup(func() { pollTickUnit = origTick })

	t.Run("handles authorization_pending and slow_down then succeeds", func(t *testing.T) {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			switch n {
			case 1:
				_, _ = w.Write([]byte(`{"error":"authorization_pending"}`))
			case 2:
				_, _ = w.Write([]byte(`{"error":"slow_down"}`))
			default:
				_, _ = w.Write([]byte(`{"access_token":"gho_test_token_123"}`))
			}
		}))
		defer srv.Close()

		origURL := accessTokenURL
		accessTokenURL = srv.URL
		t.Cleanup(func() { accessTokenURL = origURL })

		token, err := PollAccessToken(context.Background(), "client-abc", "dev-123", 1)
		if err != nil {
			t.Fatalf("PollAccessToken() error: %v", err)
		}
		if token != "gho_test_token_123" {
			t.Fatalf("token = %q, want gho_test_token_123", token)
		}
		if calls.Load() != 3 {
			t.Fatalf("calls = %d, want 3", calls.Load())
		}
	})

	t.Run("handles expired_token", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"error":"expired_token","error_description":"code expired"}`))
		}))
		defer srv.Close()

		origURL := accessTokenURL
		accessTokenURL = srv.URL
		t.Cleanup(func() { accessTokenURL = origURL })

		_, err := PollAccessToken(context.Background(), "client-abc", "dev-123", 1)
		if err == nil || !strings.Contains(err.Error(), "expired") {
			t.Fatalf("expected expired error, got %v", err)
		}
	})

	t.Run("handles access_denied", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"error":"access_denied","error_description":"user cancelled"}`))
		}))
		defer srv.Close()

		origURL := accessTokenURL
		accessTokenURL = srv.URL
		t.Cleanup(func() { accessTokenURL = origURL })

		_, err := PollAccessToken(context.Background(), "client-abc", "dev-123", 1)
		if err == nil || !strings.Contains(err.Error(), "denied") {
			t.Fatalf("expected denied error, got %v", err)
		}
	})
}

func TestClientGetUserWithEmailFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer tok-123" {
			t.Errorf("Authorization = %q, want Bearer tok-123", got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/user":
			_, _ = w.Write([]byte(`{"login":"octocat","name":"The Octocat","email":"","avatar_url":"https://img/1","html_url":"https://github.com/octocat"}`))
		case "/user/emails":
			_, _ = w.Write([]byte(`[
				{"email":"secondary@example.com","primary":false,"verified":true},
				{"email":"primary@example.com","primary":true,"verified":true}
			]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient("tok-123")
	if err := c.SetBaseURL(srv.URL); err != nil {
		t.Fatalf("SetBaseURL() error: %v", err)
	}

	u, err := c.GetUser(context.Background())
	if err != nil {
		t.Fatalf("GetUser() error: %v", err)
	}
	if u.Login != "octocat" || u.Name != "The Octocat" || u.Email != "primary@example.com" {
		t.Fatalf("unexpected user: %+v", u)
	}
}

func TestClientListRepos(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user/repos" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("sort") != "updated" || r.URL.Query().Get("per_page") != "100" {
			t.Errorf("unexpected query: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"full_name":"papership/sparklegit","name":"sparklegit","description":"Modern Git & GitHub TUI","stargazers_count":42,"private":false},
			{"full_name":"papership/notes","name":"notes","description":"Personal markdown notes","stargazers_count":3,"private":true}
		]`))
	}))
	defer srv.Close()

	c := NewClient("tok")
	if err := c.SetBaseURL(srv.URL); err != nil {
		t.Fatalf("SetBaseURL() error: %v", err)
	}

	all, err := c.ListRepos(context.Background(), "")
	if err != nil {
		t.Fatalf("ListRepos('') error: %v", err)
	}
	if len(all) != 2 || all[0].Stars != 42 {
		t.Fatalf("unexpected repos: %+v", all)
	}

	filtered, err := c.ListRepos(context.Background(), "TUI")
	if err != nil {
		t.Fatalf("ListRepos('TUI') error: %v", err)
	}
	if len(filtered) != 1 || filtered[0].FullName != "papership/sparklegit" {
		t.Fatalf("unexpected filtered repos: %+v", filtered)
	}
}

func TestClientPullRequests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/octo/demo/pulls":
			if got := r.URL.Query().Get("state"); got != "open" {
				t.Errorf("state = %q, want open", got)
			}
			_, _ = w.Write([]byte(`[
				{
					"number": 7,
					"title": "Add OAuth",
					"body": "Implements device flow",
					"state": "open",
					"html_url": "https://github.com/octo/demo/pull/7",
					"draft": false,
					"head": {"ref": "feat/oauth"},
					"base": {"ref": "main"},
					"user": {"login": "octocat"},
					"created_at": "2026-01-01T00:00:00Z",
					"updated_at": "2026-01-02T00:00:00Z"
				}
			]`))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/octo/demo/pulls":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode create PR body: %v", err)
			}
			if body["title"] != "New PR" || body["head"] != "feat/x" || body["base"] != "main" || body["draft"] != true {
				t.Fatalf("unexpected create PR payload: %+v", body)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{
				"number": 8,
				"title": "New PR",
				"body": "Details",
				"state": "open",
				"html_url": "https://github.com/octo/demo/pull/8",
				"draft": true,
				"head": {"ref": "feat/x"},
				"base": {"ref": "main"},
				"user": {"login": "octocat"}
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient("tok")
	if err := c.SetBaseURL(srv.URL); err != nil {
		t.Fatalf("SetBaseURL() error: %v", err)
	}

	prs, err := c.ListPullRequests(context.Background(), "octo", "demo", "open")
	if err != nil {
		t.Fatalf("ListPullRequests() error: %v", err)
	}
	if len(prs) != 1 || prs[0].Number != 7 || prs[0].HeadRef != "feat/oauth" || prs[0].BaseRef != "main" || prs[0].Author != "octocat" {
		t.Fatalf("unexpected PRs: %+v", prs)
	}

	created, err := c.CreatePullRequest(context.Background(), "octo", "demo", "New PR", "Details", "feat/x", "main", true)
	if err != nil {
		t.Fatalf("CreatePullRequest() error: %v", err)
	}
	if created.Number != 8 || !created.Draft || created.HeadRef != "feat/x" {
		t.Fatalf("unexpected created PR: %+v", created)
	}
}

func TestClientIssues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/octo/demo/issues":
			if got := r.URL.Query().Get("state"); got != "open" {
				t.Errorf("state = %q, want open", got)
			}
			if got := r.URL.Query().Get("per_page"); got != "100" {
				t.Errorf("per_page = %q, want 100", got)
			}
			_, _ = w.Write([]byte(`[
				{
					"number": 10,
					"title": "Bug in diff view",
					"body": "Steps to reproduce",
					"state": "open",
					"html_url": "https://github.com/octo/demo/issues/10",
					"user": {"login": "octocat"},
					"labels": [{"name": "bug"}, {"name": "ui"}],
					"comments": 3,
					"created_at": "2026-01-01T00:00:00Z",
					"updated_at": "2026-01-02T00:00:00Z"
				},
				{
					"number": 11,
					"title": "PR masquerading as issue",
					"body": "Should be filtered out",
					"state": "open",
					"html_url": "https://github.com/octo/demo/pull/11",
					"user": {"login": "contrib"},
					"labels": [],
					"comments": 1,
					"pull_request": {"url": "https://api.github.com/repos/octo/demo/pulls/11"},
					"created_at": "2026-01-03T00:00:00Z",
					"updated_at": "2026-01-04T00:00:00Z"
				},
				{
					"number": 12,
					"title": "Null pull_request issue",
					"body": "Should be kept",
					"state": "open",
					"html_url": "https://github.com/octo/demo/issues/12",
					"user": {"login": "alice"},
					"labels": [{"name": "enhancement"}],
					"comments": 0,
					"pull_request": null,
					"created_at": "2026-01-05T00:00:00Z",
					"updated_at": "2026-01-06T00:00:00Z"
				}
			]`))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/octo/demo/issues":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode create issue body: %v", err)
			}
			if body["title"] != "New Issue" || body["body"] != "Issue body" || len(body) != 2 {
				t.Fatalf("unexpected create issue payload: %+v", body)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{
				"number": 13,
				"title": "New Issue",
				"body": "Issue body",
				"state": "open",
				"html_url": "https://github.com/octo/demo/issues/13",
				"user": {"login": "octocat"},
				"labels": [],
				"comments": 0,
				"created_at": "2026-01-07T00:00:00Z",
				"updated_at": "2026-01-07T00:00:00Z"
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient("tok")
	if err := c.SetBaseURL(srv.URL); err != nil {
		t.Fatalf("SetBaseURL() error: %v", err)
	}

	issues, err := c.ListIssues(context.Background(), "octo", "demo", "")
	if err != nil {
		t.Fatalf("ListIssues() error: %v", err)
	}
	if len(issues) != 2 {
		t.Fatalf("len(issues) = %d, want 2 (PR #11 should be filtered): %+v", len(issues), issues)
	}
	if issues[0].Number != 10 || issues[0].Author != "octocat" || issues[0].Comments != 3 ||
		len(issues[0].Labels) != 2 || issues[0].Labels[0] != "bug" || issues[0].Labels[1] != "ui" {
		t.Fatalf("unexpected first issue: %+v", issues[0])
	}
	if issues[1].Number != 12 || issues[1].Author != "alice" || len(issues[1].Labels) != 1 || issues[1].Labels[0] != "enhancement" {
		t.Fatalf("unexpected second issue: %+v", issues[1])
	}

	created, err := c.CreateIssue(context.Background(), "octo", "demo", "New Issue", "Issue body")
	if err != nil {
		t.Fatalf("CreateIssue() error: %v", err)
	}
	if created.Number != 13 || created.Title != "New Issue" || created.Body != "Issue body" || created.Author != "octocat" {
		t.Fatalf("unexpected created issue: %+v", created)
	}
}

func TestClientGetCommitChecks(t *testing.T) {
	tests := []struct {
		name        string
		payload     string
		wantState   string
		wantTotal   int
		wantSuccess int
		wantFailure int
		wantPending int
	}{
		{
			name:      "none",
			payload:   `{"total_count":0,"check_runs":[]}`,
			wantState: "none",
		},
		{
			name: "all success",
			payload: `{"total_count":2,"check_runs":[
				{"name":"test","status":"completed","conclusion":"success","html_url":"https://ci/1"},
				{"name":"lint","status":"completed","conclusion":"skipped","html_url":"https://ci/2"}
			]}`,
			wantState:   "success",
			wantTotal:   2,
			wantSuccess: 2,
		},
		{
			name: "pending",
			payload: `{"total_count":2,"check_runs":[
				{"name":"test","status":"completed","conclusion":"success","html_url":"https://ci/1"},
				{"name":"build","status":"in_progress","conclusion":"","html_url":"https://ci/2"}
			]}`,
			wantState:   "pending",
			wantTotal:   2,
			wantSuccess: 1,
			wantPending: 1,
		},
		{
			name: "failure beats pending",
			payload: `{"total_count":3,"check_runs":[
				{"name":"test","status":"completed","conclusion":"failure","html_url":"https://ci/1"},
				{"name":"build","status":"queued","conclusion":"","html_url":"https://ci/2"},
				{"name":"lint","status":"completed","conclusion":"success","html_url":"https://ci/3"}
			]}`,
			wantState:   "failure",
			wantTotal:   3,
			wantSuccess: 1,
			wantFailure: 1,
			wantPending: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/repos/octo/demo/commits/abc123/check-runs" {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.payload))
			}))
			defer srv.Close()

			c := NewClient("tok")
			c.SetBaseURL(srv.URL)

			summary, err := c.GetCommitChecks(context.Background(), "octo", "demo", "abc123")
			if err != nil {
				t.Fatalf("GetCommitChecks() error: %v", err)
			}
			if summary.State != tc.wantState || summary.Total != tc.wantTotal ||
				summary.Success != tc.wantSuccess || summary.Failure != tc.wantFailure || summary.Pending != tc.wantPending {
				t.Fatalf("summary = %+v, want state=%s total=%d success=%d failure=%d pending=%d",
					summary, tc.wantState, tc.wantTotal, tc.wantSuccess, tc.wantFailure, tc.wantPending)
			}
		})
	}
}

func TestClientCommitChecksStatusFallback(t *testing.T) {
	tests := []struct {
		name           string
		statusCode     int
		statusPayload  string
		wantState      string
		wantTotal      int
		wantSuccess    int
		wantFailure    int
		wantPending    int
		wantFirstCheck CheckRun
	}{
		{
			name:          "pending status",
			statusCode:    http.StatusOK,
			statusPayload: `{"state":"pending","statuses":[{"context":"coolify/deploy","state":"pending","description":"Deploying","target_url":"https://coolify.example/1"}]}`,
			wantState:     "pending",
			wantTotal:     1,
			wantPending:   1,
			wantFirstCheck: CheckRun{
				Name:       "coolify/deploy",
				Status:     "in_progress",
				Conclusion: "pending",
				HTMLURL:    "https://coolify.example/1",
			},
		},
		{
			name:          "success status",
			statusCode:    http.StatusOK,
			statusPayload: `{"state":"success","statuses":[{"context":"vercel/preview","state":"success","description":"Ready","target_url":"https://vercel.example/1"}]}`,
			wantState:     "success",
			wantTotal:     1,
			wantSuccess:   1,
			wantFirstCheck: CheckRun{
				Name:       "vercel/preview",
				Status:     "completed",
				Conclusion: "success",
				HTMLURL:    "https://vercel.example/1",
			},
		},
		{
			name:       "failure and error beat pending and success",
			statusCode: http.StatusOK,
			statusPayload: `{"state":"failure","statuses":[
				{"context":"buildkite/test","state":"failure","description":"Failed","target_url":"https://bk.example/1"},
				{"context":"webhook/lint","state":"error","description":"Errored","target_url":"https://wh.example/2"},
				{"context":"coolify/deploy","state":"pending","description":"Building","target_url":"https://coolify.example/3"},
				{"context":"vercel/preview","state":"success","description":"Ready","target_url":"https://vercel.example/4"}
			]}`,
			wantState:   "failure",
			wantTotal:   4,
			wantSuccess: 1,
			wantFailure: 2,
			wantPending: 1,
			wantFirstCheck: CheckRun{
				Name:       "buildkite/test",
				Status:     "completed",
				Conclusion: "failure",
				HTMLURL:    "https://bk.example/1",
			},
		},
		{
			name:       "status endpoint error gracefully returns none",
			statusCode: http.StatusForbidden,
			wantState:  "none",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/repos/octo/demo/commits/abc123/check-runs":
					_, _ = w.Write([]byte(`{"total_count":0,"check_runs":[]}`))
				case "/repos/octo/demo/commits/abc123/status":
					w.WriteHeader(tc.statusCode)
					if tc.statusPayload != "" {
						_, _ = w.Write([]byte(tc.statusPayload))
					}
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()

			c := NewClient("tok")
			if err := c.SetBaseURL(srv.URL); err != nil {
				t.Fatalf("SetBaseURL() error: %v", err)
			}

			summary, err := c.GetCommitChecks(context.Background(), "octo", "demo", "abc123")
			if err != nil {
				t.Fatalf("GetCommitChecks() error: %v", err)
			}
			if summary.State != tc.wantState || summary.Total != tc.wantTotal ||
				summary.Success != tc.wantSuccess || summary.Failure != tc.wantFailure || summary.Pending != tc.wantPending {
				t.Fatalf("summary = %+v, want state=%s total=%d success=%d failure=%d pending=%d",
					summary, tc.wantState, tc.wantTotal, tc.wantSuccess, tc.wantFailure, tc.wantPending)
			}
			if tc.wantTotal > 0 && (len(summary.Checks) == 0 || summary.Checks[0] != tc.wantFirstCheck) {
				t.Fatalf("first check = %+v, want %+v", summary.Checks, tc.wantFirstCheck)
			}
		})
	}
}

func TestClientListRecentCommitChecks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/repos/octo/demo/actions/runs" {
			http.NotFound(w, r)
			return
		}
		if got := r.URL.Query().Get("per_page"); got != "100" {
			t.Errorf("per_page = %q, want 100", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"total_count": 10,
			"workflow_runs": [
				{"name": "ci", "head_sha": "sha-fail", "status": "completed", "conclusion": "success"},
				{"name": "lint", "head_sha": "sha-fail", "status": "in_progress", "conclusion": ""},
				{"name": "e2e", "head_sha": "sha-fail", "status": "completed", "conclusion": "failure"},
				{"name": "build", "head_sha": "sha-pending", "status": "completed", "conclusion": "success"},
				{"name": "deploy", "head_sha": "sha-pending", "status": "queued", "conclusion": ""},
				{"name": "unit", "head_sha": "sha-ok", "status": "completed", "conclusion": "success"},
				{"name": "docs", "head_sha": "sha-ok", "status": "completed", "conclusion": "skipped"},
				{"name": "coverage", "head_sha": "sha-ok", "status": "completed", "conclusion": "neutral"},
				{"name": "cancel-only", "head_sha": "sha-cancelled", "status": "completed", "conclusion": "cancelled"},
				{"name": "orphan", "head_sha": "", "status": "completed", "conclusion": "failure"}
			]
		}`))
	}))
	defer srv.Close()

	c := NewClient("tok")
	if err := c.SetBaseURL(srv.URL); err != nil {
		t.Fatalf("SetBaseURL() error: %v", err)
	}

	checks, err := c.ListRecentCommitChecks(context.Background(), "octo", "demo")
	if err != nil {
		t.Fatalf("ListRecentCommitChecks() error: %v", err)
	}
	if _, exists := checks[""]; exists {
		t.Fatalf("expected empty head_sha to be ignored")
	}

	failSum := checks["sha-fail"]
	if failSum == nil || failSum.State != "failure" || failSum.Total != 3 || failSum.Success != 1 || failSum.Pending != 1 || failSum.Failure != 1 {
		t.Fatalf("sha-fail summary = %+v, want state=failure total=3 success=1 pending=1 failure=1", failSum)
	}

	pendSum := checks["sha-pending"]
	if pendSum == nil || pendSum.State != "pending" || pendSum.Total != 2 || pendSum.Success != 1 || pendSum.Pending != 1 || pendSum.Failure != 0 {
		t.Fatalf("sha-pending summary = %+v, want state=pending total=2 success=1 pending=1 failure=0", pendSum)
	}

	okSum := checks["sha-ok"]
	if okSum == nil || okSum.State != "success" || okSum.Total != 3 || okSum.Success != 3 || okSum.Pending != 0 || okSum.Failure != 0 {
		t.Fatalf("sha-ok summary = %+v, want state=success total=3 success=3 pending=0 failure=0", okSum)
	}

	if cancelSum := checks["sha-cancelled"]; cancelSum != nil && cancelSum.State != "none" {
		t.Fatalf("sha-cancelled summary = %+v, want nil or state=none", cancelSum)
	}
}

func TestClientListCheckRunsStatusFallback(t *testing.T) {
	t.Run("falls back to commit status when check-runs is empty", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/repos/octo/demo/commits/abc123/check-runs":
				if got := r.URL.Query().Get("per_page"); got != "100" {
					t.Errorf("per_page = %q, want 100", got)
				}
				_, _ = w.Write([]byte(`{"total_count":0,"check_runs":[]}`))
			case "/repos/octo/demo/commits/abc123/status":
				_, _ = w.Write([]byte(`{
					"state": "failure",
					"statuses": [
						{
							"context": "coolify/deploy",
							"state": "pending",
							"description": "Deploying preview",
							"target_url": "https://coolify.example/deploy/1",
							"created_at": "2026-03-01T10:00:00Z",
							"updated_at": "2026-03-01T10:01:00Z"
						},
						{
							"context": "vercel/preview",
							"state": "success",
							"description": "Deployment ready",
							"target_url": "https://vercel.example/1",
							"created_at": "2026-03-01T10:02:00Z",
							"updated_at": "2026-03-01T10:03:00Z"
						},
						{
							"context": "buildkite/ci",
							"state": "failure",
							"description": "Unit tests failed",
							"target_url": "https://buildkite.example/1",
							"created_at": "2026-03-01T10:04:00Z",
							"updated_at": "2026-03-01T10:05:00Z"
						},
						{
							"context": "webhook/security",
							"state": "error",
							"description": "Scanner errored",
							"target_url": "https://webhook.example/1",
							"created_at": "2026-03-01T10:06:00Z",
							"updated_at": "2026-03-01T10:07:00Z"
						}
					]
				}`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		c := NewClient("tok")
		if err := c.SetBaseURL(srv.URL); err != nil {
			t.Fatalf("SetBaseURL() error: %v", err)
		}

		runs, err := c.ListCheckRuns(context.Background(), "octo", "demo", "abc123")
		if err != nil {
			t.Fatalf("ListCheckRuns() error: %v", err)
		}
		if len(runs) != 4 {
			t.Fatalf("len(runs) = %d, want 4: %+v", len(runs), runs)
		}

		if runs[0].Name != "coolify/deploy" || runs[0].Status != "in_progress" || runs[0].Conclusion != "pending" ||
			runs[0].HTMLURL != "https://coolify.example/deploy/1" || runs[0].OutputTitle != "Deploying preview" ||
			runs[0].StartedAt.IsZero() || runs[0].CompletedAt.IsZero() {
			t.Fatalf("unexpected pending run[0]: %+v", runs[0])
		}
		if runs[1].Name != "vercel/preview" || runs[1].Status != "completed" || runs[1].Conclusion != "success" ||
			runs[1].OutputTitle != "Deployment ready" {
			t.Fatalf("unexpected success run[1]: %+v", runs[1])
		}
		if runs[2].Name != "buildkite/ci" || runs[2].Status != "completed" || runs[2].Conclusion != "failure" {
			t.Fatalf("unexpected failure run[2]: %+v", runs[2])
		}
		if runs[3].Name != "webhook/security" || runs[3].Status != "completed" || runs[3].Conclusion != "error" {
			t.Fatalf("unexpected error run[3]: %+v", runs[3])
		}
	})

	t.Run("prefers check-runs when present", func(t *testing.T) {
		var statusCalled atomic.Bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch r.URL.Path {
			case "/repos/octo/demo/commits/abc123/check-runs":
				_, _ = w.Write([]byte(`{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"success","html_url":"https://ci/1"}]}`))
			case "/repos/octo/demo/commits/abc123/status":
				statusCalled.Store(true)
				http.NotFound(w, r)
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		c := NewClient("tok")
		_ = c.SetBaseURL(srv.URL)
		runs, err := c.ListCheckRuns(context.Background(), "octo", "demo", "abc123")
		if err != nil {
			t.Fatalf("ListCheckRuns() error: %v", err)
		}
		if len(runs) != 1 || runs[0].Name != "test" || statusCalled.Load() {
			t.Fatalf("unexpected runs=%+v statusCalled=%v", runs, statusCalled.Load())
		}
	})

	t.Run("gracefully returns empty slice when status fails", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Path == "/repos/octo/demo/commits/abc123/check-runs" {
				_, _ = w.Write([]byte(`{"total_count":0,"check_runs":[]}`))
				return
			}
			http.NotFound(w, r)
		}))
		defer srv.Close()

		c := NewClient("tok")
		_ = c.SetBaseURL(srv.URL)
		runs, err := c.ListCheckRuns(context.Background(), "octo", "demo", "abc123")
		if err != nil {
			t.Fatalf("ListCheckRuns() error: %v", err)
		}
		if len(runs) != 0 {
			t.Fatalf("len(runs) = %d, want 0", len(runs))
		}
	})
}

func TestURLHelpers(t *testing.T) {
	if got := RepoURL("octo", "demo"); got != "https://github.com/octo/demo" {
		t.Fatalf("RepoURL = %q", got)
	}
	if got := CommitURL("octo", "demo", "deadbeef"); got != "https://github.com/octo/demo/commit/deadbeef" {
		t.Fatalf("CommitURL = %q", got)
	}
	if got := BranchURL("octo", "demo", "feat/oauth"); got != "https://github.com/octo/demo/tree/feat/oauth" {
		t.Fatalf("BranchURL = %q", got)
	}
	if got := BranchURL("octo", "demo", "feat/my branch#1?x=2"); got != "https://github.com/octo/demo/tree/feat/my%20branch%231%3Fx=2" {
		t.Fatalf("BranchURL escaped = %q", got)
	}
}

func TestOpenBrowserValidation(t *testing.T) {
	invalid := []string{
		"",
		"   ",
		"-a",
		"-https://github.com",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"ftp://example.com/file",
		"ssh://git@github.com/octo/demo",
		"https:///no-host",
		"http://",
	}
	for _, raw := range invalid {
		if err := OpenBrowser(raw); err == nil {
			t.Errorf("OpenBrowser(%q) expected error, got nil", raw)
		}
	}

	valid := []string{
		"https://github.com/octo/demo",
		"http://127.0.0.1:8080/callback",
		"  https://github.com/login/device  ",
	}
	for _, raw := range valid {
		if _, err := validateBrowserURL(raw); err != nil {
			t.Errorf("validateBrowserURL(%q) unexpected error: %v", raw, err)
		}
	}
}

func TestClientSetBaseURL(t *testing.T) {
	c := NewClient("tok")

	valid := []string{
		"https://api.github.com/",
		"https://ghe.example.com/api/v3",
		"http://127.0.0.1:8080",
		"http://localhost:3000",
		"http://[::1]:8080",
	}
	for _, u := range valid {
		if err := c.SetBaseURL(u); err != nil {
			t.Errorf("SetBaseURL(%q) unexpected error: %v", u, err)
		}
	}

	prev := c.baseURL
	invalid := []string{
		"",
		"http://api.github.com",
		"http://example.com/api",
		"http://localhost.evil.com",
		"http://127.0.0.1.evil.com",
		"ftp://127.0.0.1:21",
		"https:///missing-host",
	}
	for _, u := range invalid {
		if err := c.SetBaseURL(u); err == nil {
			t.Errorf("SetBaseURL(%q) expected error, got nil", u)
		}
		if c.baseURL != prev {
			t.Fatalf("SetBaseURL(%q) mutated baseURL to %q on error", u, c.baseURL)
		}
	}
}

func TestClientListIssuesPagination(t *testing.T) {
	t.Run("follows Link rel=next past pages of PRs", func(t *testing.T) {
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			page := r.URL.Query().Get("page")
			switch page {
			case "", "1":
				if got := r.URL.Query().Get("per_page"); got != "100" {
					t.Errorf("per_page = %q, want 100", got)
				}
				w.Header().Set("Link", `<`+srv.URL+`/repos/octo/demo/issues?state=open&per_page=100&page=2>; rel="next", <`+srv.URL+`/repos/octo/demo/issues?page=3>; rel="last"`)
				// Page 1 contains only PRs (100 PRs)
				prs := make([]map[string]any, 100)
				for i := range prs {
					prs[i] = map[string]any{
						"number":       i + 1,
						"title":        "PR",
						"state":        "open",
						"pull_request": map[string]any{"url": "https://api.github.com/pulls/1"},
					}
				}
				_ = json.NewEncoder(w).Encode(prs)
			case "2":
				w.Header().Set("Link", `<`+srv.URL+`/repos/octo/demo/issues?state=open&per_page=100&page=3>; rel="next"`)
				_, _ = w.Write([]byte(`[
					{"number": 101, "title": "Issue 101", "state": "open", "user": {"login": "alice"}},
					{"number": 102, "title": "PR 102", "state": "open", "pull_request": {"url": "x"}}
				]`))
			case "3":
				_, _ = w.Write([]byte(`[
					{"number": 103, "title": "Issue 103", "state": "open", "user": {"login": "bob"}}
				]`))
			default:
				t.Fatalf("unexpected page %q requested", page)
			}
		}))
		defer srv.Close()

		c := NewClient("tok")
		if err := c.SetBaseURL(srv.URL); err != nil {
			t.Fatalf("SetBaseURL() error: %v", err)
		}

		issues, err := c.ListIssues(context.Background(), "octo", "demo", "open")
		if err != nil {
			t.Fatalf("ListIssues() error: %v", err)
		}
		if len(issues) != 2 || issues[0].Number != 101 || issues[1].Number != 103 {
			t.Fatalf("issues = %+v, want [101, 103]", issues)
		}
	})

	t.Run("stops at max 10 pages and max 500 issues", func(t *testing.T) {
		var pages atomic.Int32
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := pages.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Link", `<`+srv.URL+`/repos/octo/demo/issues?page=next>; rel="next"`)
			// Return 80 real issues per page -> 7 pages = 560 issues, capped at 500 on page 7.
			items := make([]map[string]any, 80)
			for i := range items {
				items[i] = map[string]any{
					"number": int(n)*100 + i,
					"title":  "Issue",
					"state":  "open",
				}
			}
			_ = json.NewEncoder(w).Encode(items)
		}))
		defer srv.Close()

		c := NewClient("tok")
		_ = c.SetBaseURL(srv.URL)
		issues, err := c.ListIssues(context.Background(), "octo", "demo", "open")
		if err != nil {
			t.Fatalf("ListIssues() error: %v", err)
		}
		if len(issues) != 500 {
			t.Fatalf("len(issues) = %d, want 500", len(issues))
		}
		if pages.Load() != 7 {
			t.Fatalf("pages fetched = %d, want 7", pages.Load())
		}

		// Also verify 10-page cap when each page has 1 issue.
		pages.Store(0)
		srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := pages.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Link", `</repos/octo/demo/issues?page=next>; rel="next"`)
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"number": int(n), "title": "Issue", "state": "open"},
			})
		}))
		defer srv2.Close()

		_ = c.SetBaseURL(srv2.URL)
		issues, err = c.ListIssues(context.Background(), "octo", "demo", "open")
		if err != nil {
			t.Fatalf("ListIssues() error: %v", err)
		}
		if len(issues) != 10 || pages.Load() != 10 {
			t.Fatalf("len(issues)=%d pages=%d, want 10 and 10", len(issues), pages.Load())
		}
	})

	t.Run("ignores cross-origin Link header", func(t *testing.T) {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Link", `<https://evil.example.com/steal-token>; rel="next"`)
			_, _ = w.Write([]byte(`[{"number": 1, "title": "Issue 1", "state": "open"}]`))
		}))
		defer srv.Close()

		c := NewClient("tok")
		_ = c.SetBaseURL(srv.URL)
		issues, err := c.ListIssues(context.Background(), "octo", "demo", "open")
		if err != nil {
			t.Fatalf("ListIssues() error: %v", err)
		}
		if len(issues) != 1 || calls.Load() != 1 {
			t.Fatalf("len(issues)=%d calls=%d, want 1 and 1", len(issues), calls.Load())
		}
	})
}

func TestResponseBodyLimits(t *testing.T) {
	t.Run("client rejects response exceeding 10 MiB", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"login":"`))
			chunk := strings.Repeat("a", 1024*1024)
			for i := 0; i < 11; i++ {
				_, _ = w.Write([]byte(chunk))
			}
			_, _ = w.Write([]byte(`"}`))
		}))
		defer srv.Close()

		c := NewClient("tok")
		_ = c.SetBaseURL(srv.URL)
		if _, err := c.GetUser(context.Background()); err == nil || !strings.Contains(err.Error(), "exceeds") {
			t.Fatalf("GetUser() error = %v, want size limit error", err)
		}
	})

	t.Run("oauth rejects response exceeding 1 MiB", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"device_code":"`))
			_, _ = w.Write([]byte(strings.Repeat("b", maxOAuthResponseBytes+100)))
			_, _ = w.Write([]byte(`"}`))
		}))
		defer srv.Close()

		origURL := deviceCodeURL
		deviceCodeURL = srv.URL
		t.Cleanup(func() { deviceCodeURL = origURL })

		if _, err := RequestDeviceCode(context.Background(), "client-id", nil); err == nil || !strings.Contains(err.Error(), "exceeds") {
			t.Fatalf("RequestDeviceCode() error = %v, want size limit error", err)
		}
	})
}

func TestLinkParsingAndReadLimitedBody(t *testing.T) {
	h := http.Header{}
	h.Add("Link", `<https://api.github.com/repositories/1/issues?page=2>; rel="next", <https://api.github.com/repositories/1/issues?page=5>; rel="last"`)
	if got := parseNextLink(h); got != "https://api.github.com/repositories/1/issues?page=2" {
		t.Fatalf("parseNextLink() = %q", got)
	}

	c := NewClient("tok")
	if got := c.resolveNextLink(h); got != "https://api.github.com/repositories/1/issues?page=2" {
		t.Fatalf("resolveNextLink(same origin) = %q", got)
	}

	cross := http.Header{}
	cross.Add("Link", `<https://evil.example.com/issues?page=2>; rel="next"`)
	if got := c.resolveNextLink(cross); got != "" {
		t.Fatalf("resolveNextLink(cross origin) = %q, want empty", got)
	}

	rel := http.Header{}
	rel.Add("Link", `</repos/octo/demo/issues?page=2>; rel="next"`)
	if got := c.resolveNextLink(rel); got != "https://api.github.com/repos/octo/demo/issues?page=2" {
		t.Fatalf("resolveNextLink(relative) = %q", got)
	}

	if data, err := readLimitedBody(strings.NewReader("hello"), 5); err != nil || string(data) != "hello" {
		t.Fatalf("readLimitedBody(exact) = %q, %v", data, err)
	}
	if _, err := readLimitedBody(strings.NewReader("hello!"), 5); err == nil {
		t.Fatal("readLimitedBody(over limit) expected error")
	}
}

func TestClientCommentsAndUpdate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/octo/demo/issues/42/comments":
			if got := r.URL.Query().Get("per_page"); got != "100" {
				t.Errorf("per_page = %q, want 100", got)
			}
			_, _ = w.Write([]byte(`[
				{
					"id": 1001,
					"body": "Looks good!",
					"html_url": "https://github.com/octo/demo/issues/42#issuecomment-1001",
					"user": {"login": "alice"},
					"created_at": "2026-02-01T10:00:00Z",
					"updated_at": "2026-02-01T10:05:00Z"
				},
				{
					"id": 1002,
					"body": "One small nit",
					"html_url": "https://github.com/octo/demo/issues/42#issuecomment-1002",
					"user": {"login": "bob"},
					"created_at": "2026-02-01T11:00:00Z",
					"updated_at": "2026-02-01T11:00:00Z"
				}
			]`))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/octo/demo/issues/42/comments":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode create comment body: %v", err)
			}
			if body["body"] != "Ship it!" || len(body) != 1 {
				t.Fatalf("unexpected create comment payload: %+v", body)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{
				"id": 1003,
				"body": "Ship it!",
				"html_url": "https://github.com/octo/demo/issues/42#issuecomment-1003",
				"user": {"login": "octocat"},
				"created_at": "2026-02-02T09:00:00Z",
				"updated_at": "2026-02-02T09:00:00Z"
			}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/octo/demo/issues/42":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode update issue body: %v", err)
			}
			if body["title"] != "Updated title" || body["body"] != "Updated body" || len(body) != 2 {
				t.Fatalf("unexpected update issue payload: %+v", body)
			}
			_, _ = w.Write([]byte(`{
				"number": 42,
				"title": "Updated title",
				"body": "Updated body",
				"state": "open",
				"html_url": "https://github.com/octo/demo/issues/42",
				"user": {"login": "octocat"},
				"labels": [{"name": "bug"}],
				"comments": 3,
				"created_at": "2026-01-01T00:00:00Z",
				"updated_at": "2026-02-02T12:00:00Z"
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient("tok")
	if err := c.SetBaseURL(srv.URL); err != nil {
		t.Fatalf("SetBaseURL() error: %v", err)
	}

	comments, err := c.ListIssueComments(context.Background(), "octo", "demo", 42)
	if err != nil {
		t.Fatalf("ListIssueComments() error: %v", err)
	}
	if len(comments) != 2 {
		t.Fatalf("len(comments) = %d, want 2", len(comments))
	}
	if comments[0].ID != 1001 || comments[0].Author != "alice" || comments[0].Body != "Looks good!" ||
		comments[0].HTMLURL != "https://github.com/octo/demo/issues/42#issuecomment-1001" ||
		comments[0].CreatedAt.IsZero() || comments[0].UpdatedAt.IsZero() {
		t.Fatalf("unexpected first comment: %+v", comments[0])
	}
	if comments[1].ID != 1002 || comments[1].Author != "bob" || comments[1].Body != "One small nit" {
		t.Fatalf("unexpected second comment: %+v", comments[1])
	}

	created, err := c.CreateIssueComment(context.Background(), "octo", "demo", 42, "Ship it!")
	if err != nil {
		t.Fatalf("CreateIssueComment() error: %v", err)
	}
	if created.ID != 1003 || created.Author != "octocat" || created.Body != "Ship it!" ||
		created.HTMLURL != "https://github.com/octo/demo/issues/42#issuecomment-1003" {
		t.Fatalf("unexpected created comment: %+v", created)
	}

	updated, err := c.UpdateIssue(context.Background(), "octo", "demo", 42, "Updated title", "Updated body")
	if err != nil {
		t.Fatalf("UpdateIssue() error: %v", err)
	}
	if updated.Number != 42 || updated.Title != "Updated title" || updated.Body != "Updated body" ||
		updated.Author != "octocat" || updated.Comments != 3 ||
		len(updated.Labels) != 1 || updated.Labels[0] != "bug" {
		t.Fatalf("unexpected updated issue: %+v", updated)
	}
}
