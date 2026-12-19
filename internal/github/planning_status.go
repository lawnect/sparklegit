package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

const planningStatusFields = `id name category { key name state stateReason }`

type graphQLRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables,omitempty"`
}

type graphQLEnvelope struct {
	Data   json.RawMessage `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// doGraphQL sends a GraphQL request to the GitHub GraphQL endpoint.
func (c *Client) doGraphQL(ctx context.Context, query string, variables map[string]any, out any) error {
	payload, err := json.Marshal(graphQLRequest{Query: query, Variables: variables})
	if err != nil {
		return fmt.Errorf("marshal graphql request: %w", err)
	}
	endpoint := c.baseURL + "/graphql"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build request POST %s: %w", endpoint, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "sparklegit")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("github graphql: %w", err)
	}
	defer resp.Body.Close()

	data, err := readLimitedBody(resp.Body, maxAPIResponseBytes)
	if err != nil {
		return fmt.Errorf("read graphql response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(data, &apiErr) == nil && apiErr.Message != "" {
			return fmt.Errorf("github graphql (%d): %s", resp.StatusCode, apiErr.Message)
		}
		return fmt.Errorf("github graphql (%d): %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}

	var env graphQLEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return fmt.Errorf("decode graphql response: %w", err)
	}
	if len(env.Errors) > 0 {
		msgs := make([]string, 0, len(env.Errors))
		for _, e := range env.Errors {
			if msg := strings.TrimSpace(e.Message); msg != "" {
				msgs = append(msgs, msg)
			}
		}
		if len(msgs) > 0 {
			return fmt.Errorf("github graphql: %s", strings.Join(msgs, "; "))
		}
		return fmt.Errorf("github graphql request failed")
	}
	if out != nil && len(env.Data) > 0 && string(env.Data) != "null" {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return fmt.Errorf("decode graphql data: %w", err)
		}
	}
	return nil
}

// ListPlanningStatuses returns the repository's available planning statuses in display order.
func (c *Client) ListPlanningStatuses(ctx context.Context, owner, repo string) ([]PlanningStatus, error) {
	const query = `query($owner:String!,$repo:String!){ repository(owner:$owner,name:$repo){ planningStatuses(first:50){ nodes { ` + planningStatusFields + ` } } } }`
	var resp struct {
		Repository struct {
			PlanningStatuses struct {
				Nodes []PlanningStatus `json:"nodes"`
			} `json:"planningStatuses"`
		} `json:"repository"`
	}
	if err := c.doGraphQL(ctx, query, map[string]any{"owner": owner, "repo": repo}, &resp); err != nil {
		return nil, err
	}
	return resp.Repository.PlanningStatuses.Nodes, nil
}

// EnrichIssuePlanningStatuses fetches planning status metadata for issues using their Node IDs.
func (c *Client) EnrichIssuePlanningStatuses(ctx context.Context, issues []Issue) error {
	ids := make([]string, 0, len(issues))
	seen := make(map[string]bool, len(issues))
	for i := range issues {
		id := strings.TrimSpace(issues[i].NodeID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}

	type gqlNode struct {
		ID     string          `json:"id"`
		Status *PlanningStatus `json:"status"`
	}
	const query = `query($ids:[ID!]!){ nodes(ids:$ids){ ... on Issue { id status { ` + planningStatusFields + ` } } } }`
	statuses := make(map[string]*PlanningStatus)
	for start := 0; start < len(ids); start += 100 {
		end := min(start+100, len(ids))
		var resp struct {
			Nodes []*gqlNode `json:"nodes"`
		}
		if err := c.doGraphQL(ctx, query, map[string]any{"ids": ids[start:end]}, &resp); err != nil {
			return err
		}
		for _, n := range resp.Nodes {
			if n != nil && n.ID != "" && n.Status != nil {
				statuses[n.ID] = n.Status
			}
		}
	}
	for i := range issues {
		if st, ok := statuses[strings.TrimSpace(issues[i].NodeID)]; ok {
			issues[i].PlanningStatus = st
		}
	}
	return nil
}

// EnrichPullRequestPlanningStatuses fetches planning status metadata for pull requests using their Node IDs.
func (c *Client) EnrichPullRequestPlanningStatuses(ctx context.Context, prs []PullRequest) error {
	ids := make([]string, 0, len(prs))
	seen := make(map[string]bool, len(prs))
	for i := range prs {
		id := strings.TrimSpace(prs[i].NodeID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}

	type gqlNode struct {
		ID             string          `json:"id"`
		PlanningStatus *PlanningStatus `json:"planningStatus"`
	}
	const query = `query($ids:[ID!]!){ nodes(ids:$ids){ ... on PullRequest { id planningStatus { ` + planningStatusFields + ` } } } }`
	statuses := make(map[string]*PlanningStatus)
	for start := 0; start < len(ids); start += 100 {
		end := min(start+100, len(ids))
		var resp struct {
			Nodes []*gqlNode `json:"nodes"`
		}
		if err := c.doGraphQL(ctx, query, map[string]any{"ids": ids[start:end]}, &resp); err != nil {
			return err
		}
		for _, n := range resp.Nodes {
			if n != nil && n.ID != "" && n.PlanningStatus != nil {
				statuses[n.ID] = n.PlanningStatus
			}
		}
	}
	for i := range prs {
		if st, ok := statuses[strings.TrimSpace(prs[i].NodeID)]; ok {
			prs[i].PlanningStatus = st
		}
	}
	return nil
}

// SetIssuePlanningStatus updates an issue's planning status via GraphQL.
// duplicateIssueID is required only when the target status closes an issue as duplicate.
func (c *Client) SetIssuePlanningStatus(ctx context.Context, issueID, statusID, duplicateIssueID string) (*Issue, error) {
	const mutation = `mutation($input:SetIssueStatusInput!){ setIssueStatus(input:$input){ issue { id number state stateReason status { ` + planningStatusFields + ` } } } }`
	input := map[string]any{
		"issueId":  issueID,
		"statusId": statusID,
	}
	if dup := strings.TrimSpace(duplicateIssueID); dup != "" {
		input["duplicateIssueId"] = dup
	}
	var resp struct {
		SetIssueStatus struct {
			Issue *struct {
				ID          string          `json:"id"`
				Number      int             `json:"number"`
				State       string          `json:"state"`
				StateReason string          `json:"stateReason"`
				Status      *PlanningStatus `json:"status"`
			} `json:"issue"`
		} `json:"setIssueStatus"`
	}
	if err := c.doGraphQL(ctx, mutation, map[string]any{"input": input}, &resp); err != nil {
		return nil, err
	}
	if resp.SetIssueStatus.Issue == nil {
		return nil, fmt.Errorf("github graphql: setIssueStatus returned no issue")
	}
	iss := resp.SetIssueStatus.Issue
	return &Issue{
		Number:         iss.Number,
		NodeID:         iss.ID,
		State:          strings.ToLower(iss.State),
		StateReason:    strings.ToLower(iss.StateReason),
		PlanningStatus: iss.Status,
	}, nil
}

// SetPullRequestPlanningStatus updates a pull request's planning status via GraphQL.
func (c *Client) SetPullRequestPlanningStatus(ctx context.Context, prID, statusID string) (*PullRequest, error) {
	const mutation = `mutation($input:SetPullRequestStatusInput!){ setPullRequestStatus(input:$input){ pullRequest { id number state planningStatus { ` + planningStatusFields + ` } } } }`
	input := map[string]any{
		"pullRequestId": prID,
		"statusId":      statusID,
	}
	var resp struct {
		SetPullRequestStatus struct {
			PullRequest *struct {
				ID             string          `json:"id"`
				Number         int             `json:"number"`
				State          string          `json:"state"`
				PlanningStatus *PlanningStatus `json:"planningStatus"`
			} `json:"pullRequest"`
		} `json:"setPullRequestStatus"`
	}
	if err := c.doGraphQL(ctx, mutation, map[string]any{"input": input}, &resp); err != nil {
		return nil, err
	}
	if resp.SetPullRequestStatus.PullRequest == nil {
		return nil, fmt.Errorf("github graphql: setPullRequestStatus returned no pull request")
	}
	pr := resp.SetPullRequestStatus.PullRequest
	return &PullRequest{
		Number:         pr.Number,
		NodeID:         pr.ID,
		State:          strings.ToLower(pr.State),
		PlanningStatus: pr.PlanningStatus,
	}, nil
}

// ResolveIssueNodeID returns the GraphQL node ID for an issue number in owner/repo.
func (c *Client) ResolveIssueNodeID(ctx context.Context, owner, repo string, number int) (string, error) {
	const query = `query($owner:String!,$repo:String!,$number:Int!){ repository(owner:$owner,name:$repo){ issue(number:$number){ id } } }`
	var resp struct {
		Repository struct {
			Issue *struct {
				ID string `json:"id"`
			} `json:"issue"`
		} `json:"repository"`
	}
	if err := c.doGraphQL(ctx, query, map[string]any{"owner": owner, "repo": repo, "number": number}, &resp); err != nil {
		return "", err
	}
	if resp.Repository.Issue == nil || resp.Repository.Issue.ID == "" {
		return "", fmt.Errorf("issue #%d not found", number)
	}
	return resp.Repository.Issue.ID, nil
}
