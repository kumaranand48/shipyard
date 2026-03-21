package github

import (
	"fmt"
	"net/url"
	"time"
)

// GetLatestWorkflowRun fetches the most recent workflow run for a given workflow file and branch.
func (c *Client) GetLatestWorkflowRun(owner, repo, workflowFile, branch string) (*WorkflowRun, error) {
	path := fmt.Sprintf("/repos/%s/%s/actions/workflows/%s/runs?branch=%s&per_page=1",
		owner, repo, url.PathEscape(workflowFile), url.QueryEscape(branch))

	var result WorkflowRunsResponse
	if err := c.getCached(path, &result, 60*time.Second); err != nil {
		return nil, fmt.Errorf("getting workflow runs for %s/%s (%s on %s): %w",
			owner, repo, workflowFile, branch, err)
	}

	if len(result.WorkflowRuns) == 0 {
		return nil, nil
	}
	return &result.WorkflowRuns[0], nil
}

// ListRecentWorkflowRuns fetches recent workflow runs across multiple branches for the activity feed.
func (c *Client) ListRecentWorkflowRuns(owner, repo, workflowFile string, branches []string, limit int) ([]WorkflowRun, error) {
	var allRuns []WorkflowRun

	for _, branch := range branches {
		path := fmt.Sprintf("/repos/%s/%s/actions/workflows/%s/runs?branch=%s&per_page=%d",
			owner, repo, url.PathEscape(workflowFile), url.QueryEscape(branch), limit)

		var result WorkflowRunsResponse
		if err := c.get(path, &result); err != nil {
			// Non-fatal — just skip this branch
			continue
		}
		allRuns = append(allRuns, result.WorkflowRuns...)
	}

	return allRuns, nil
}

// GetWorkflowRunLogsURL returns the URL to the workflow run logs page.
// (GitHub API returns a redirect to the actual log archive; we just return the HTML URL.)
func (c *Client) GetWorkflowRunLogsURL(owner, repo string, runID int64) string {
	return fmt.Sprintf("https://github.com/%s/%s/actions/runs/%d", owner, repo, runID)
}
