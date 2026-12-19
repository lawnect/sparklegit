package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultAPIBaseURL   = "https://api.github.com"
	maxAPIResponseBytes = 10 << 20 // 10 MiB
	maxIssuePages       = 10
	maxIssuesPerList    = 500
)

// User represents a GitHub user profile.
type User struct {
	Login     string `json:"login"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	AvatarURL string `json:"avatar_url"`
	HTMLURL   string `json:"html_url"`
}

// Repo represents a GitHub repository.
type Repo struct {
	FullName      string    `json:"full_name"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	CloneURL      string    `json:"clone_url"`
	SSHURL        string    `json:"ssh_url"`
	HTMLURL       string    `json:"html_url"`
	DefaultBranch string    `json:"default_branch"`
	Language      string    `json:"language"`
	Private       bool      `json:"private"`
	Visibility    string    `json:"visibility"`
	Stars         int       `json:"stargazers_count"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// PullRequest represents a GitHub pull request.
type PullRequest struct {
	Number              int
	NodeID              string
	Title               string
	Body                string
	State               string
	StateReason         string
	HTMLURL             string
	HeadRef             string
	BaseRef             string
	Author              string
	Labels              []string
	Draft               bool
	PlanningStatus      *PlanningStatus
	CanSetPlanningState bool
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// PlanningStatusCategory describes how a planning status maps to issue state.
type PlanningStatusCategory struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	State       string `json:"state"`
	StateReason string `json:"stateReason"`
}

// PlanningStatus represents a GitHub issue/PR planning status such as Backlog or Done.
type PlanningStatus struct {
	ID       string                 `json:"id"`
	Name     string                 `json:"name"`
	Category PlanningStatusCategory `json:"category"`
}

// Issue represents a GitHub issue.
type Issue struct {
	Number         int
	NodeID         string
	Title          string
	Body           string
	State          string
	StateReason    string
	HTMLURL        string
	Author         string
	Labels         []string
	Comments       int
	PlanningStatus *PlanningStatus
	CanSetStatus   bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Comment represents a comment on a GitHub issue or pull request.
type Comment struct {
	ID        int64
	Author    string
	Body      string
	HTMLURL   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CheckRun represents a single GitHub Actions / Checks API check run.
type CheckRun struct {
	Name       string
	Status     string
	Conclusion string
	HTMLURL    string
}

// CheckRunDetail holds extended metadata for a single GitHub Actions / Checks API check run.
type CheckRunDetail struct {
	Name          string
	Status        string
	Conclusion    string
	HTMLURL       string
	StartedAt     time.Time
	CompletedAt   time.Time
	OutputTitle   string
	OutputSummary string
}

// CheckSummary aggregates check runs for a commit.
// State is one of "success", "failure", "pending", or "none".
type CheckSummary struct {
	State   string
	Total   int
	Success int
	Failure int
	Pending int
	Checks  []CheckRun
}

// Client is a minimal GitHub REST API v3 client.
type Client struct {
	token      string
	baseURL    string
	httpClient *http.Client
}

// NewClient constructs a GitHub API client authenticated with token.
func NewClient(token string) *Client {
	return &Client{
		token:      strings.TrimSpace(token),
		baseURL:    defaultAPIBaseURL,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// SetBaseURL overrides the API base URL (primarily for testing).
// It requires https:// except for loopback hosts (127.0.0.1, localhost, ::1).
func (c *Client) SetBaseURL(rawURL string) error {
	trimmed := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return fmt.Errorf("invalid base URL %q", rawURL)
	}
	switch u.Scheme {
	case "https":
	case "http":
		switch strings.ToLower(u.Hostname()) {
		case "127.0.0.1", "localhost", "::1":
		default:
			return fmt.Errorf("insecure base URL %q: https is required except for loopback hosts", rawURL)
		}
	default:
		return fmt.Errorf("unsupported base URL scheme %q", u.Scheme)
	}
	c.baseURL = trimmed
	return nil
}

// GetUser fetches the authenticated user's profile, falling back to /user/emails
// when the public email field is empty.
func (c *Client) GetUser(ctx context.Context) (*User, error) {
	var user User
	if err := c.doJSON(ctx, http.MethodGet, "/user", nil, &user); err != nil {
		return nil, err
	}

	if user.Email == "" {
		var emails []struct {
			Email    string `json:"email"`
			Primary  bool   `json:"primary"`
			Verified bool   `json:"verified"`
		}
		if err := c.doJSON(ctx, http.MethodGet, "/user/emails", nil, &emails); err == nil {
			user.Email = pickBestEmail(emails)
		}
	}

	return &user, nil
}

// GetRepo fetches repository metadata for owner/repo.
func (c *Client) GetRepo(ctx context.Context, owner, repo string) (*Repo, error) {
	endpoint := fmt.Sprintf("/repos/%s/%s", url.PathEscape(owner), url.PathEscape(repo))
	var r Repo
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

func pickBestEmail(emails []struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}) string {
	for _, e := range emails {
		if e.Primary && e.Verified && e.Email != "" {
			return e.Email
		}
	}
	for _, e := range emails {
		if e.Primary && e.Email != "" {
			return e.Email
		}
	}
	for _, e := range emails {
		if e.Verified && e.Email != "" {
			return e.Email
		}
	}
	for _, e := range emails {
		if e.Email != "" {
			return e.Email
		}
	}
	return ""
}

// ListRepos lists repositories accessible to the authenticated user, sorted by
// most recently updated. If query is non-empty, results are filtered locally by
// case-insensitive substring match against FullName and Description.
func (c *Client) ListRepos(ctx context.Context, query string) ([]Repo, error) {
	var repos []Repo
	endpoint := "/user/repos?sort=updated&per_page=100&affiliation=owner,collaborator,organization_member"
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &repos); err != nil {
		return nil, err
	}

	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return repos, nil
	}

	filtered := make([]Repo, 0, len(repos))
	for _, r := range repos {
		if strings.Contains(strings.ToLower(r.FullName), q) ||
			strings.Contains(strings.ToLower(r.Description), q) {
			filtered = append(filtered, r)
		}
	}
	return filtered, nil
}

type apiPullRequest struct {
	Number      int       `json:"number"`
	NodeID      string    `json:"node_id"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	State       string    `json:"state"`
	StateReason string    `json:"state_reason"`
	HTMLURL     string    `json:"html_url"`
	Draft       bool      `json:"draft"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	Head        struct {
		Ref string `json:"ref"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
	User struct {
		Login string `json:"login"`
	} `json:"user"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
}

func (p apiPullRequest) toPullRequest() PullRequest {
	var labels []string
	if len(p.Labels) > 0 {
		labels = make([]string, 0, len(p.Labels))
		for _, l := range p.Labels {
			if l.Name != "" {
				labels = append(labels, l.Name)
			}
		}
	}
	return PullRequest{
		Number:      p.Number,
		NodeID:      p.NodeID,
		Title:       p.Title,
		Body:        p.Body,
		State:       p.State,
		StateReason: p.StateReason,
		HTMLURL:     p.HTMLURL,
		HeadRef:     p.Head.Ref,
		BaseRef:     p.Base.Ref,
		Author:      p.User.Login,
		Labels:      labels,
		Draft:       p.Draft,
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}
}

// ListPullRequests lists pull requests for owner/repo filtered by state ("open", "closed", or "all").
func (c *Client) ListPullRequests(ctx context.Context, owner, repo, state string) ([]PullRequest, error) {
	state = strings.TrimSpace(state)
	if state == "" {
		state = "open"
	}

	endpoint := fmt.Sprintf(
		"/repos/%s/%s/pulls?state=%s&per_page=50",
		url.PathEscape(owner),
		url.PathEscape(repo),
		url.QueryEscape(state),
	)

	var raw []apiPullRequest
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &raw); err != nil {
		return nil, err
	}

	prs := make([]PullRequest, 0, len(raw))
	for _, p := range raw {
		prs = append(prs, p.toPullRequest())
	}
	return prs, nil
}

// CreatePullRequest opens a new pull request on owner/repo.
func (c *Client) CreatePullRequest(ctx context.Context, owner, repo, title, body, head, base string, draft bool) (*PullRequest, error) {
	endpoint := fmt.Sprintf(
		"/repos/%s/%s/pulls",
		url.PathEscape(owner),
		url.PathEscape(repo),
	)

	reqBody := struct {
		Title string `json:"title"`
		Body  string `json:"body"`
		Head  string `json:"head"`
		Base  string `json:"base"`
		Draft bool   `json:"draft"`
	}{
		Title: title,
		Body:  body,
		Head:  head,
		Base:  base,
		Draft: draft,
	}

	var raw apiPullRequest
	if err := c.doJSON(ctx, http.MethodPost, endpoint, reqBody, &raw); err != nil {
		return nil, err
	}

	pr := raw.toPullRequest()
	return &pr, nil
}

type apiIssue struct {
	Number      int       `json:"number"`
	NodeID      string    `json:"node_id"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	State       string    `json:"state"`
	StateReason string    `json:"state_reason"`
	HTMLURL     string    `json:"html_url"`
	Comments    int       `json:"comments"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	User        struct {
		Login string `json:"login"`
	} `json:"user"`
	Labels []struct {
		Name string `json:"name"`
	} `json:"labels"`
	PullRequest *struct{} `json:"pull_request"`
}

func (i apiIssue) toIssue() Issue {
	var labels []string
	if len(i.Labels) > 0 {
		labels = make([]string, 0, len(i.Labels))
		for _, l := range i.Labels {
			if l.Name != "" {
				labels = append(labels, l.Name)
			}
		}
	}
	return Issue{
		Number:      i.Number,
		NodeID:      i.NodeID,
		Title:       i.Title,
		Body:        i.Body,
		State:       i.State,
		StateReason: i.StateReason,
		HTMLURL:     i.HTMLURL,
		Author:      i.User.Login,
		Labels:      labels,
		Comments:    i.Comments,
		CreatedAt:   i.CreatedAt,
		UpdatedAt:   i.UpdatedAt,
	}
}

// ListIssues lists issues for owner/repo filtered by state ("open", "closed", or "all"),
// excluding pull requests returned by GitHub's issues endpoint.
// It follows Link rel="next" pagination up to 5 pages or until 50 non-PR issues are collected.
func (c *Client) ListIssues(ctx context.Context, owner, repo, state string) ([]Issue, error) {
	state = strings.TrimSpace(state)
	if state == "" {
		state = "open"
	}

	endpoint := fmt.Sprintf(
		"/repos/%s/%s/issues?state=%s&per_page=100",
		url.PathEscape(owner),
		url.PathEscape(repo),
		url.QueryEscape(state),
	)

	nextURL := c.baseURL + endpoint
	issues := make([]Issue, 0, maxIssuesPerList)

	for page := 0; page < maxIssuePages && nextURL != "" && len(issues) < maxIssuesPerList; page++ {
		var raw []apiIssue
		headers, err := c.doJSONRequest(ctx, http.MethodGet, nextURL, nil, &raw)
		if err != nil {
			return nil, err
		}

		for _, item := range raw {
			if item.PullRequest != nil {
				continue
			}
			issues = append(issues, item.toIssue())
			if len(issues) >= maxIssuesPerList {
				break
			}
		}

		if len(issues) >= maxIssuesPerList {
			break
		}
		nextURL = c.resolveNextLink(headers)
	}

	return issues, nil
}

// CreateIssue opens a new issue on owner/repo.
func (c *Client) CreateIssue(ctx context.Context, owner, repo, title, body string) (*Issue, error) {
	endpoint := fmt.Sprintf(
		"/repos/%s/%s/issues",
		url.PathEscape(owner),
		url.PathEscape(repo),
	)

	reqBody := struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}{
		Title: title,
		Body:  body,
	}

	var raw apiIssue
	if err := c.doJSON(ctx, http.MethodPost, endpoint, reqBody, &raw); err != nil {
		return nil, err
	}

	issue := raw.toIssue()
	return &issue, nil
}

// UpdateIssueState updates the state ("open" or "closed") of an issue or pull request on owner/repo.
func (c *Client) UpdateIssueState(ctx context.Context, owner, repo string, number int, state string) (*Issue, error) {
	endpoint := fmt.Sprintf(
		"/repos/%s/%s/issues/%d",
		url.PathEscape(owner),
		url.PathEscape(repo),
		number,
	)

	reqBody := struct {
		State string `json:"state"`
	}{
		State: state,
	}

	var raw apiIssue
	if err := c.doJSON(ctx, http.MethodPatch, endpoint, reqBody, &raw); err != nil {
		return nil, err
	}

	issue := raw.toIssue()
	return &issue, nil
}

// UpdateIssue updates the title and body of an issue or pull request on owner/repo.
func (c *Client) UpdateIssue(ctx context.Context, owner, repo string, number int, title, body string) (*Issue, error) {
	endpoint := fmt.Sprintf(
		"/repos/%s/%s/issues/%d",
		url.PathEscape(owner),
		url.PathEscape(repo),
		number,
	)

	reqBody := struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}{
		Title: title,
		Body:  body,
	}

	var raw apiIssue
	if err := c.doJSON(ctx, http.MethodPatch, endpoint, reqBody, &raw); err != nil {
		return nil, err
	}

	issue := raw.toIssue()
	return &issue, nil
}

type apiComment struct {
	ID        int64     `json:"id"`
	Body      string    `json:"body"`
	HTMLURL   string    `json:"html_url"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
}

func (cm apiComment) toComment() Comment {
	return Comment{
		ID:        cm.ID,
		Author:    cm.User.Login,
		Body:      cm.Body,
		HTMLURL:   cm.HTMLURL,
		CreatedAt: cm.CreatedAt,
		UpdatedAt: cm.UpdatedAt,
	}
}

// ListIssueComments lists comments on an issue or pull request on owner/repo.
func (c *Client) ListIssueComments(ctx context.Context, owner, repo string, number int) ([]Comment, error) {
	endpoint := fmt.Sprintf(
		"/repos/%s/%s/issues/%d/comments?per_page=100",
		url.PathEscape(owner),
		url.PathEscape(repo),
		number,
	)

	var raw []apiComment
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &raw); err != nil {
		return nil, err
	}

	comments := make([]Comment, 0, len(raw))
	for _, item := range raw {
		comments = append(comments, item.toComment())
	}
	return comments, nil
}

// CreateIssueComment posts a new comment on an issue or pull request on owner/repo.
func (c *Client) CreateIssueComment(ctx context.Context, owner, repo string, number int, body string) (*Comment, error) {
	endpoint := fmt.Sprintf(
		"/repos/%s/%s/issues/%d/comments",
		url.PathEscape(owner),
		url.PathEscape(repo),
		number,
	)

	reqBody := struct {
		Body string `json:"body"`
	}{
		Body: body,
	}

	var raw apiComment
	if err := c.doJSON(ctx, http.MethodPost, endpoint, reqBody, &raw); err != nil {
		return nil, err
	}

	comment := raw.toComment()
	return &comment, nil
}

type apiCheckRunsResponse struct {
	TotalCount int `json:"total_count"`
	CheckRuns  []struct {
		Name        string    `json:"name"`
		Status      string    `json:"status"`
		Conclusion  string    `json:"conclusion"`
		HTMLURL     string    `json:"html_url"`
		StartedAt   time.Time `json:"started_at"`
		CompletedAt time.Time `json:"completed_at"`
		Output      struct {
			Title   string `json:"title"`
			Summary string `json:"summary"`
		} `json:"output"`
	} `json:"check_runs"`
}

func (c *Client) fetchCheckRunsRaw(ctx context.Context, owner, repo, ref, query string) (*apiCheckRunsResponse, error) {
	endpoint := fmt.Sprintf(
		"/repos/%s/%s/commits/%s/check-runs%s",
		url.PathEscape(owner),
		url.PathEscape(repo),
		url.PathEscape(ref),
		query,
	)
	var raw apiCheckRunsResponse
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &raw); err != nil {
		return nil, err
	}
	return &raw, nil
}

type apiCombinedStatusResponse struct {
	State    string `json:"state"` // "success", "pending", "failure", "error"
	Statuses []struct {
		Context     string    `json:"context"`
		State       string    `json:"state"` // "success", "pending", "failure", "error"
		Description string    `json:"description"`
		TargetURL   string    `json:"target_url"`
		CreatedAt   time.Time `json:"created_at"`
		UpdatedAt   time.Time `json:"updated_at"`
	} `json:"statuses"`
}

func (c *Client) fetchCommitStatusRaw(ctx context.Context, owner, repo, ref string) (*apiCombinedStatusResponse, error) {
	endpoint := fmt.Sprintf(
		"/repos/%s/%s/commits/%s/status",
		url.PathEscape(owner),
		url.PathEscape(repo),
		url.PathEscape(ref),
	)
	var raw apiCombinedStatusResponse
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &raw); err != nil {
		return nil, err
	}
	return &raw, nil
}

func commitStatusToRunStatus(state string) string {
	if state == "pending" {
		return "in_progress"
	}
	return "completed"
}

// ListCheckRuns fetches detailed check runs for a commit/ref (up to 100 entries).
// When no Check Runs exist, it falls back to the Commit Status API so external CI
// statuses (Coolify, Vercel, Buildkite, webhooks, etc.) are also returned.
func (c *Client) ListCheckRuns(ctx context.Context, owner, repo, ref string) ([]CheckRunDetail, error) {
	raw, err := c.fetchCheckRunsRaw(ctx, owner, repo, ref, "?per_page=100")
	if err != nil {
		return nil, err
	}
	runs := make([]CheckRunDetail, 0, len(raw.CheckRuns))
	for _, cr := range raw.CheckRuns {
		runs = append(runs, CheckRunDetail{
			Name:          cr.Name,
			Status:        cr.Status,
			Conclusion:    cr.Conclusion,
			HTMLURL:       cr.HTMLURL,
			StartedAt:     cr.StartedAt,
			CompletedAt:   cr.CompletedAt,
			OutputTitle:   cr.Output.Title,
			OutputSummary: cr.Output.Summary,
		})
	}
	if len(runs) == 0 {
		if statusResp, err := c.fetchCommitStatusRaw(ctx, owner, repo, ref); err == nil && statusResp != nil {
			runs = make([]CheckRunDetail, 0, len(statusResp.Statuses))
			for _, st := range statusResp.Statuses {
				runs = append(runs, CheckRunDetail{
					Name:        st.Context,
					Status:      commitStatusToRunStatus(st.State),
					Conclusion:  st.State,
					HTMLURL:     st.TargetURL,
					OutputTitle: st.Description,
					StartedAt:   st.CreatedAt,
					CompletedAt: st.UpdatedAt,
				})
			}
		}
	}
	return runs, nil
}

// GetCommitChecks fetches check runs for a commit SHA and returns an aggregated summary.
// When no Check Runs exist, it falls back to the Commit Status API.
func (c *Client) GetCommitChecks(ctx context.Context, owner, repo, sha string) (*CheckSummary, error) {
	raw, err := c.fetchCheckRunsRaw(ctx, owner, repo, sha, "")
	if err != nil {
		return nil, err
	}

	summary := &CheckSummary{
		State:  "none",
		Total:  len(raw.CheckRuns),
		Checks: make([]CheckRun, 0, len(raw.CheckRuns)),
	}

	for _, cr := range raw.CheckRuns {
		summary.Checks = append(summary.Checks, CheckRun{
			Name:       cr.Name,
			Status:     cr.Status,
			Conclusion: cr.Conclusion,
			HTMLURL:    cr.HTMLURL,
		})

		if cr.Status != "completed" {
			summary.Pending++
			continue
		}

		switch cr.Conclusion {
		case "success", "neutral", "skipped":
			summary.Success++
		default:
			summary.Failure++
		}
	}

	if summary.Total == 0 {
		if statusResp, err := c.fetchCommitStatusRaw(ctx, owner, repo, sha); err == nil && statusResp != nil {
			summary.Total = len(statusResp.Statuses)
			summary.Checks = make([]CheckRun, 0, len(statusResp.Statuses))
			for _, st := range statusResp.Statuses {
				summary.Checks = append(summary.Checks, CheckRun{
					Name:       st.Context,
					Status:     commitStatusToRunStatus(st.State),
					Conclusion: st.State,
					HTMLURL:    st.TargetURL,
				})
				switch st.State {
				case "success":
					summary.Success++
				case "pending":
					summary.Pending++
				default:
					summary.Failure++
				}
			}
		}
	}

	switch {
	case summary.Total == 0:
		summary.State = "none"
	case summary.Failure > 0:
		summary.State = "failure"
	case summary.Pending > 0:
		summary.State = "pending"
	default:
		summary.State = "success"
	}

	return summary, nil
}

type apiWorkflowRunsResponse struct {
	WorkflowRuns []struct {
		Name       string `json:"name"`
		HeadSHA    string `json:"head_sha"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		HTMLURL    string `json:"html_url"`
	} `json:"workflow_runs"`
}

// ListRecentCommitChecks fetches up to 100 recent GitHub Actions workflow runs
// for owner/repo in a single API call and aggregates check summaries by head_sha.
func (c *Client) ListRecentCommitChecks(ctx context.Context, owner, repo string) (map[string]*CheckSummary, error) {
	if strings.TrimSpace(owner) == "" || strings.TrimSpace(repo) == "" {
		return nil, fmt.Errorf("owner and repo are required")
	}
	endpoint := fmt.Sprintf(
		"/repos/%s/%s/actions/runs?per_page=100",
		url.PathEscape(owner),
		url.PathEscape(repo),
	)
	var raw apiWorkflowRunsResponse
	if err := c.doJSON(ctx, http.MethodGet, endpoint, nil, &raw); err != nil {
		return nil, err
	}

	out := make(map[string]*CheckSummary)
	for _, run := range raw.WorkflowRuns {
		sha := strings.TrimSpace(run.HeadSHA)
		if sha == "" {
			continue
		}
		summary := out[sha]
		if summary == nil {
			summary = &CheckSummary{State: "none"}
			out[sha] = summary
		}
		summary.Total++
		if run.Name != "" {
			summary.Checks = append(summary.Checks, CheckRun{
				Name:       run.Name,
				Status:     run.Status,
				Conclusion: run.Conclusion,
				HTMLURL:    run.HTMLURL,
			})
		}
		if run.Status != "completed" {
			summary.Pending++
			continue
		}
		switch run.Conclusion {
		case "success", "neutral", "skipped":
			summary.Success++
		case "failure", "timed_out", "action_required":
			summary.Failure++
		}
	}

	for _, summary := range out {
		switch {
		case summary.Failure > 0:
			summary.State = "failure"
		case summary.Pending > 0:
			summary.State = "pending"
		case summary.Success > 0:
			summary.State = "success"
		default:
			summary.State = "none"
		}
	}

	return out, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, reqBody any, out any) error {
	_, err := c.doJSONRequest(ctx, method, c.baseURL+path, reqBody, out)
	return err
}

func (c *Client) doJSONRequest(ctx context.Context, method, fullURL string, reqBody any, out any) (http.Header, error) {
	var bodyReader io.Reader
	if reqBody != nil {
		buf, err := json.Marshal(reqBody)
		if err != nil {
			return nil, fmt.Errorf("marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(buf)
	}

	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("build request %s %s: %w", method, fullURL, err)
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "sparklegit")
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("github api %s %s: %w", method, fullURL, err)
	}
	defer resp.Body.Close()

	data, err := readLimitedBody(resp.Body, maxAPIResponseBytes)
	if err != nil {
		return nil, fmt.Errorf("read response %s %s: %w", method, fullURL, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(data, &apiErr) == nil && apiErr.Message != "" {
			return nil, fmt.Errorf("github api %s %s (%d): %s", method, fullURL, resp.StatusCode, apiErr.Message)
		}
		return nil, fmt.Errorf("github api %s %s (%d): %s", method, fullURL, resp.StatusCode, strings.TrimSpace(string(data)))
	}

	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return nil, fmt.Errorf("decode response %s %s: %w", method, fullURL, err)
		}
	}
	return resp.Header, nil
}

func readLimitedBody(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("response body exceeds %d bytes", limit)
	}
	return data, nil
}

func (c *Client) resolveNextLink(headers http.Header) string {
	rawNext := parseNextLink(headers)
	if rawNext == "" {
		return ""
	}
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return ""
	}
	next, err := url.Parse(rawNext)
	if err != nil {
		return ""
	}
	resolved := base.ResolveReference(next)
	if resolved.Scheme != base.Scheme || !strings.EqualFold(resolved.Host, base.Host) {
		return ""
	}
	basePath := strings.TrimRight(base.Path, "/")
	if basePath != "" && !strings.HasPrefix(resolved.Path, basePath+"/") && resolved.Path != basePath {
		return ""
	}
	return resolved.String()
}

func parseNextLink(headers http.Header) string {
	for _, headerVal := range headers.Values("Link") {
		rest := headerVal
		for {
			start := strings.IndexByte(rest, '<')
			if start < 0 {
				break
			}
			end := strings.IndexByte(rest[start+1:], '>')
			if end < 0 {
				break
			}
			linkURL := strings.TrimSpace(rest[start+1 : start+1+end])
			after := rest[start+1+end+1:]

			// Find the end of this link-value entry (before any next `<...>`).
			nextEntry := strings.IndexByte(after, '<')
			paramSection := after
			if nextEntry >= 0 {
				paramSection = strings.TrimRight(after[:nextEntry], " \t,")
			}

			if hasRelNext(paramSection) {
				return linkURL
			}
			if nextEntry < 0 {
				break
			}
			rest = after[nextEntry:]
		}
	}
	return ""
}

func hasRelNext(params string) bool {
	for _, part := range strings.Split(params, ";") {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(k), "rel") {
			continue
		}
		v = strings.TrimSpace(v)
		v = strings.Trim(v, `"'`)
		for _, tok := range strings.Fields(v) {
			if strings.EqualFold(tok, "next") {
				return true
			}
		}
	}
	return false
}
