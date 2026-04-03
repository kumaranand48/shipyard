package github

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

const baseURL = "https://api.github.com"

// cacheEntry holds a cached API response.
type cacheEntry struct {
	data      []byte
	expiresAt time.Time
	etag      string
}

// Client is a GitHub REST API client.
type Client struct {
	token      string
	httpClient *http.Client
	mu         sync.RWMutex
	cache      map[string]cacheEntry
}

// NewClient creates a new GitHub API client.
func NewClient(token string) *Client {
	return &Client{
		token:      token,
		httpClient: &http.Client{Timeout: 15 * time.Second},
		cache:      make(map[string]cacheEntry),
	}
}

// do executes an HTTP request against the GitHub API.
func (c *Client) do(method, path string, body interface{}) (*http.Response, error) {
	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshaling request body: %w", err)
		}
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, baseURL+path, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("executing request: %w", err)
	}
	return resp, nil
}

// get is a helper for GET requests.
func (c *Client) get(path string, result interface{}) error {
	resp, err := c.do("GET", path, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("not found: %s", path)
	}
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	return json.NewDecoder(resp.Body).Decode(result)
}

// getCached performs a GET with in-memory caching and ETag-based conditional
// requests. When the cache expires but we have a stored ETag, we send
// If-None-Match so GitHub can return 304 Not Modified without counting against
// the API rate limit.
func (c *Client) getCached(path string, result interface{}, ttl time.Duration) error {
	c.mu.RLock()
	entry, haveCached := c.cache[path]
	if haveCached && time.Now().Before(entry.expiresAt) {
		c.mu.RUnlock()
		return json.Unmarshal(entry.data, result)
	}
	c.mu.RUnlock()

	// Build the request directly so we can attach If-None-Match without
	// changing the do() signature.
	req, err := http.NewRequest("GET", baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if haveCached && entry.etag != "" {
		req.Header.Set("If-None-Match", entry.etag)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("executing request: %w", err)
	}
	defer resp.Body.Close()

	// 304 Not Modified — data unchanged, refresh TTL and return cached data.
	if resp.StatusCode == http.StatusNotModified && haveCached {
		c.mu.Lock()
		entry.expiresAt = time.Now().Add(ttl)
		c.cache[path] = entry
		c.mu.Unlock()
		return json.Unmarshal(entry.data, result)
	}

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("not found: %s", path)
	}
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	// 200 OK — store fresh data + ETag.
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("reading response: %w", err)
	}
	if err := json.Unmarshal(data, result); err != nil {
		return fmt.Errorf("decoding response: %w", err)
	}

	c.mu.Lock()
	c.cache[path] = cacheEntry{
		data:      data,
		expiresAt: time.Now().Add(ttl),
		etag:      resp.Header.Get("ETag"),
	}
	c.mu.Unlock()

	return nil
}

// post is a helper for POST requests.
func (c *Client) post(path string, reqBody interface{}, result interface{}) error {
	resp, err := c.do("POST", path, reqBody)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	return json.NewDecoder(resp.Body).Decode(result)
}

// GetBranches lists all branches for a repository.
func (c *Client) GetBranches(owner, repo string) ([]Branch, error) {
	var branches []Branch
	path := fmt.Sprintf("/repos/%s/%s/branches?per_page=100", owner, repo)
	if err := c.getCached(path, &branches, 5*time.Minute); err != nil {
		return nil, fmt.Errorf("getting branches for %s/%s: %w", owner, repo, err)
	}
	return branches, nil
}

// GetBranchHead returns the HEAD commit SHA for a branch.
func (c *Client) GetBranchHead(owner, repo, branch string) (string, error) {
	var b Branch
	path := fmt.Sprintf("/repos/%s/%s/branches/%s", owner, repo, url.PathEscape(branch))
	if err := c.getCached(path, &b, 30*time.Second); err != nil {
		return "", fmt.Errorf("getting branch head for %s/%s/%s: %w", owner, repo, branch, err)
	}
	return b.Commit.SHA, nil
}

// prListCacheKey returns the cache key used for open-PR list queries.
func prListCacheKey(owner, repo, base, head string) string {
	return fmt.Sprintf("/repos/%s/%s/pulls?state=open&base=%s&head=%s:%s&per_page=10",
		owner, repo, url.QueryEscape(base), owner, url.QueryEscape(head))
}

// GetPRs lists open pull requests from head branch to base branch.
func (c *Client) GetPRs(owner, repo, base, head string) ([]PullRequest, error) {
	var prs []PullRequest
	path := prListCacheKey(owner, repo, base, head)
	if err := c.getCached(path, &prs, 10*time.Second); err != nil {
		return nil, fmt.Errorf("getting PRs for %s/%s (%s→%s): %w", owner, repo, head, base, err)
	}
	return prs, nil
}

// GetMergedPRs lists recently merged pull requests for a base branch.
func (c *Client) GetMergedPRs(owner, repo, base string, perPage int) ([]PullRequest, error) {
	var prs []PullRequest
	path := fmt.Sprintf("/repos/%s/%s/pulls?state=closed&base=%s&per_page=%d",
		owner, repo, url.QueryEscape(base), perPage)
	if err := c.getCached(path, &prs, 2*time.Minute); err != nil {
		return nil, fmt.Errorf("getting merged PRs for %s/%s: %w", owner, repo, err)
	}
	// Filter to only actually merged PRs
	var merged []PullRequest
	for _, pr := range prs {
		if pr.MergedAt != nil {
			merged = append(merged, pr)
		}
	}
	return merged, nil
}

// InvalidateCache removes a specific cache entry by its exact key.
func (c *Client) InvalidateCache(key string) {
	c.mu.Lock()
	delete(c.cache, key)
	c.mu.Unlock()
}

// InvalidatePRListCache removes the cached open-PR list for a specific stage so
// the next call to GetPRs fetches fresh data from GitHub.
func (c *Client) InvalidatePRListCache(owner, repo, base, head string) {
	c.InvalidateCache(prListCacheKey(owner, repo, base, head))
}

// CreatePR creates a pull request.
func (c *Client) CreatePR(owner, repo, title, body, head, base string) (*CreatePRResponse, error) {
	reqBody := CreatePRRequest{
		Title:               title,
		Body:                body,
		Head:                head,
		Base:                base,
		MaintainerCanModify: true,
	}

	var result CreatePRResponse
	path := fmt.Sprintf("/repos/%s/%s/pulls", owner, repo)
	if err := c.post(path, reqBody, &result); err != nil {
		return nil, fmt.Errorf("creating PR for %s/%s: %w", owner, repo, err)
	}
	return &result, nil
}

// CompareBranches compares two branches and returns the commit diff.
func (c *Client) CompareBranches(owner, repo, base, head string) (*CompareResult, error) {
	var result CompareResult
	path := fmt.Sprintf("/repos/%s/%s/compare/%s...%s",
		owner, repo, url.PathEscape(base), url.PathEscape(head))
	if err := c.getCached(path, &result, 5*time.Minute); err != nil {
		return nil, fmt.Errorf("comparing %s...%s in %s/%s: %w", base, head, owner, repo, err)
	}
	return &result, nil
}

// BranchExists checks whether a branch exists in the repo.
func (c *Client) BranchExists(owner, repo, branch string) bool {
	_, err := c.GetBranchHead(owner, repo, branch)
	return err == nil
}

// GetPRFiles returns the count of files changed, additions, and deletions for a PR.
func (c *Client) GetPRFiles(owner, repo string, prNumber int) (filesChanged, additions, deletions int, err error) {
	var files []PRFile
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d/files?per_page=100", owner, repo, prNumber)
	if err = c.getCached(path, &files, 5*time.Minute); err != nil {
		return 0, 0, 0, err
	}
	for _, f := range files {
		additions += f.Additions
		deletions += f.Deletions
	}
	return len(files), additions, deletions, nil
}

// GetReleases returns the latest releases for a repository, newest first.
func (c *Client) GetReleases(owner, repo string, perPage int) ([]GitHubRelease, error) {
	var releases []GitHubRelease
	path := fmt.Sprintf("/repos/%s/%s/releases?per_page=%d", owner, repo, perPage)
	if err := c.getCached(path, &releases, 5*time.Minute); err != nil {
		return nil, fmt.Errorf("getting releases for %s/%s: %w", owner, repo, err)
	}
	return releases, nil
}

// GetWorkflowRunJobs returns the jobs for a specific workflow run.
func (c *Client) GetWorkflowRunJobs(owner, repo string, runID int64) ([]WorkflowJob, error) {
	var result WorkflowJobsResponse
	path := fmt.Sprintf("/repos/%s/%s/actions/runs/%d/jobs", owner, repo, runID)
	if err := c.getCached(path, &result, 60*time.Second); err != nil {
		return nil, fmt.Errorf("getting jobs for run %d: %w", runID, err)
	}
	return result.Jobs, nil
}
