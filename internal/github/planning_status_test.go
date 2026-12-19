package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientPlanningStatusGraphQL(t *testing.T) {
	var requests []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/graphql" {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("Authorization = %q, want Bearer tok", got)
		}
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		requests = append(requests, map[string]any{"query": req.Query, "variables": req.Variables})
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(req.Query, "planningStatuses"):
			_, _ = w.Write([]byte(`{"data":{"repository":{"planningStatuses":{"nodes":[
				{"id":"IS_1","name":"Backlog","category":{"key":"backlog","name":"Backlog","state":"OPEN","stateReason":""}},
				{"id":"IS_5","name":"Done","category":{"key":"completed","name":"Completed","state":"CLOSED","stateReason":"COMPLETED"}}
			]}}}}`))
		case strings.Contains(req.Query, "nodes(ids"):
			if strings.Contains(req.Query, "planningStatus") {
				_, _ = w.Write([]byte(`{"data":{"nodes":[{"id":"PR_1","planningStatus":{"id":"IS_2","name":"In progress","category":{"key":"started","name":"Started","state":"OPEN"}}}]}}`))
			} else {
				_, _ = w.Write([]byte(`{"data":{"nodes":[{"id":"I_1","status":{"id":"IS_1","name":"Backlog","category":{"key":"backlog","name":"Backlog","state":"OPEN"}}}]}}`))
			}
		case strings.Contains(req.Query, "setIssueStatus"):
			input, _ := req.Variables["input"].(map[string]any)
			if input["duplicateIssueId"] != "I_9" || input["statusId"] != "IS_8" {
				t.Errorf("unexpected setIssueStatus input: %#v", input)
			}
			_, _ = w.Write([]byte(`{"data":{"setIssueStatus":{"issue":{"id":"I_1","number":42,"state":"CLOSED","stateReason":"DUPLICATE","status":{"id":"IS_8","name":"Duplicate","category":{"key":"duplicate","name":"Duplicate","state":"CLOSED","stateReason":"DUPLICATE"}}}}}}`))
		case strings.Contains(req.Query, "setPullRequestStatus"):
			_, _ = w.Write([]byte(`{"data":{"setPullRequestStatus":{"pullRequest":{"id":"PR_1","number":7,"state":"OPEN","planningStatus":{"id":"IS_3","name":"In review","category":{"key":"started","name":"Started","state":"OPEN"}}}}}}`))
		case strings.Contains(req.Query, "issue(number"):
			_, _ = w.Write([]byte(`{"data":{"repository":{"issue":{"id":"I_9"}}}}`))
		default:
			_, _ = w.Write([]byte(`{"errors":[{"message":"unexpected query"}]}`))
		}
	}))
	defer srv.Close()

	c := NewClient("tok")
	if err := c.SetBaseURL(srv.URL); err != nil {
		t.Fatalf("SetBaseURL() error: %v", err)
	}
	ctx := context.Background()

	statuses, err := c.ListPlanningStatuses(ctx, "octo", "demo")
	if err != nil {
		t.Fatalf("ListPlanningStatuses() error: %v", err)
	}
	if len(statuses) != 2 || statuses[0].Name != "Backlog" || statuses[1].Category.Key != "completed" {
		t.Fatalf("unexpected planning statuses: %+v", statuses)
	}

	issues := []Issue{{Number: 42, NodeID: "I_1"}}
	if err := c.EnrichIssuePlanningStatuses(ctx, issues); err != nil {
		t.Fatalf("EnrichIssuePlanningStatuses() error: %v", err)
	}
	if issues[0].PlanningStatus == nil || issues[0].PlanningStatus.ID != "IS_1" {
		t.Fatalf("issue planning status not enriched: %+v", issues[0])
	}

	prs := []PullRequest{{Number: 7, NodeID: "PR_1"}}
	if err := c.EnrichPullRequestPlanningStatuses(ctx, prs); err != nil {
		t.Fatalf("EnrichPullRequestPlanningStatuses() error: %v", err)
	}
	if prs[0].PlanningStatus == nil || prs[0].PlanningStatus.Name != "In progress" {
		t.Fatalf("PR planning status not enriched: %+v", prs[0])
	}

	dupID, err := c.ResolveIssueNodeID(ctx, "octo", "demo", 9)
	if err != nil || dupID != "I_9" {
		t.Fatalf("ResolveIssueNodeID() = %q, %v", dupID, err)
	}
	updated, err := c.SetIssuePlanningStatus(ctx, "I_1", "IS_8", dupID)
	if err != nil {
		t.Fatalf("SetIssuePlanningStatus() error: %v", err)
	}
	if updated.State != "closed" || updated.PlanningStatus == nil || updated.PlanningStatus.Name != "Duplicate" {
		t.Fatalf("unexpected updated issue: %+v", updated)
	}
	updatedPR, err := c.SetPullRequestPlanningStatus(ctx, "PR_1", "IS_3")
	if err != nil {
		t.Fatalf("SetPullRequestPlanningStatus() error: %v", err)
	}
	if updatedPR.State != "open" || updatedPR.PlanningStatus == nil || updatedPR.PlanningStatus.Name != "In review" {
		t.Fatalf("unexpected updated PR: %+v", updatedPR)
	}
	if len(requests) < 6 {
		t.Fatalf("expected GraphQL requests, got %d", len(requests))
	}
}

func TestClientPlanningStatusGraphQLErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"errors":[{"message":"Resource not accessible by personal access token"}]}`))
	}))
	defer srv.Close()
	c := NewClient("tok")
	_ = c.SetBaseURL(srv.URL)
	if _, err := c.ListPlanningStatuses(context.Background(), "octo", "demo"); err == nil || !strings.Contains(err.Error(), "Resource not accessible") {
		t.Fatalf("expected graphql error message, got %v", err)
	}
}
