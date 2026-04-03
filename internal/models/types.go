package models

import "time"

// RepoStatus represents the full status of a repository's release pipeline.
type RepoStatus struct {
	Name          string                 `json:"name"`
	Label         string                 `json:"label"`
	GitHubPath    string                 `json:"github_path"`
	Stages        map[string]StageStatus `json:"stages"`
	BranchSHAs    map[string]string      `json:"branch_shas"`
	DriftWarnings []DriftWarning         `json:"drift_warnings"`
	EnvironmentURLs map[string]string    `json:"environment_urls"`
	HasLTS        bool                   `json:"has_lts"`
	LatestReleases map[string]*RepoRelease `json:"latest_releases,omitempty"`
}

// StageStatus represents the status of a single promotion stage.
type StageStatus struct {
	Stage           string          `json:"stage"`
	SourceBranch    string          `json:"source_branch"`
	TargetBranch    string          `json:"target_branch"`
	PR              *PRInfo         `json:"pr,omitempty"`
	Blocked         bool            `json:"blocked"`
	BlockReason     string          `json:"block_reason,omitempty"`
	WorkflowHealth       WorkflowHealth `json:"workflow_health"`        // target branch deploy status
	SourceWorkflowHealth WorkflowHealth `json:"source_workflow_health"` // source branch pipeline status
	K8sHealth            K8sHealth      `json:"k8s_health"`
	CommitsAhead         int            `json:"commits_ahead"`
}

// WorkflowHealth represents the health of a GitHub Actions workflow.
type WorkflowHealth struct {
	Status    string `json:"status"` // "success", "failure", "in_progress", "unknown"
	RunURL    string `json:"run_url,omitempty"`
	RunID     int64  `json:"run_id,omitempty"`
	Commit    string `json:"commit,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
	CompletedAt string `json:"completed_at,omitempty"`
	Jobs []WorkflowJobSummary `json:"jobs,omitempty"`
}

// K8sHealth represents the health of pods in a Kubernetes namespace.
type K8sHealth struct {
	Total     int    `json:"total"`
	Ready     int    `json:"ready"`
	Failed    int    `json:"failed"`
	Status    string `json:"status"` // "healthy", "degraded", "unknown"
	Namespace string `json:"namespace"`
}

// PRInfo represents a GitHub pull request.
type PRInfo struct {
	Number  int    `json:"number"`
	URL     string `json:"url"`
	Status  string `json:"status"` // "open", "merged", "approved", "changes_requested"
	Title   string `json:"title"`
	Author  string `json:"author"`
	FilesChanged int    `json:"files_changed,omitempty"`
	Additions    int    `json:"additions,omitempty"`
	Deletions    int    `json:"deletions,omitempty"`
}

// DriftWarning represents a branch drift between two branches.
type DriftWarning struct {
	Base   string `json:"base"`
	Head   string `json:"head"`
	Ahead  int    `json:"ahead"`
	Behind int    `json:"behind"`
}

// ActivityEvent represents a single event in the activity feed.
type ActivityEvent struct {
	Type      string    `json:"type"` // "pr_created", "pr_merged", "workflow_success", "workflow_failure"
	Repo      string    `json:"repo"`
	RepoLabel string    `json:"repo_label"`
	Branch    string    `json:"branch"`
	Actor     string    `json:"actor"`
	Message   string    `json:"message"`
	URL       string    `json:"url"`
	Timestamp time.Time `json:"timestamp"`
}

// CommitInfo represents a single commit in a comparison.
type CommitInfo struct {
	SHA       string    `json:"sha"`
	ShortSHA  string    `json:"short_sha"`
	Message   string    `json:"message"`
	Author    string    `json:"author"`
	Date      time.Time `json:"date"`
	URL       string    `json:"url"`
	LinearIDs []string  `json:"linear_ids,omitempty"`
}

// CompareResult represents the result of a branch comparison.
type CompareResult struct {
	AheadBy  int          `json:"ahead_by"`
	BehindBy int          `json:"behind_by"`
	Commits  []CommitInfo `json:"commits"`
	BaseRef  string       `json:"base_ref"`
	HeadRef  string       `json:"head_ref"`
}

// PromoteRequest is the request body for a promotion.
type PromoteRequest struct {
	Stage string `json:"stage"` // "dev-to-staging", "staging-to-main", "main-to-lts"
}

// HotfixRequest is the request body for a hotfix.
type HotfixRequest struct {
	SourceBranch string `json:"source_branch"`
	TargetBranch string `json:"target_branch"`
}

// PromoteResponse is the response from a promotion.
type PromoteResponse struct {
	PRURL   string `json:"pr_url"`
	PRNumber int   `json:"pr_number"`
	Message string `json:"message"`
}

// UserInfo represents the current authenticated user.
type UserInfo struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}

// ErrorResponse is a standard error response.
type ErrorResponse struct {
	Error string `json:"error"`
}

// RepoHistory represents release history for a repository.
type RepoHistory struct {
	Name   string         `json:"name"`
	Label  string         `json:"label"`
	Stages []StageHistory `json:"stages"`
}

// StageHistory represents release history for a single promotion stage.
type StageHistory struct {
	Stage    string         `json:"stage"`
	Source   string         `json:"source"`
	Target   string         `json:"target"`
	Releases []ReleaseEntry `json:"releases"`
}

// ReleaseEntry represents a single merged release PR.
type ReleaseEntry struct {
	PRNumber       int        `json:"pr_number"`
	PRURL          string     `json:"pr_url"`
	Title          string     `json:"title"`
	MergedAt       time.Time  `json:"merged_at"`
	MergedBy       string     `json:"merged_by"`
	MergeSHA       string     `json:"merge_sha"`
	WorkflowStatus string     `json:"workflow_status"` // "success", "failure", "in_progress", ""
	WorkflowURL    string     `json:"workflow_url,omitempty"`
	DeployedAt     *time.Time `json:"deployed_at,omitempty"`
}

// WorkflowJobSummary is a compact job summary for the UI pipeline view.
type WorkflowJobSummary struct {
	Name       string `json:"name"`
	Status     string `json:"status"`     // "queued", "in_progress", "completed"
	Conclusion string `json:"conclusion"` // "success", "failure", "skipped", "cancelled", ""
	DurationS  int    `json:"duration_s"` // wall-clock seconds, 0 if not completed
}

// RepoRelease is a GitHub release shown in the Release Notes section.
type RepoRelease struct {
	ReleaseID   int64     `json:"release_id"`
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	PublishedAt time.Time `json:"published_at"`
}

// GardenPartyUpdateRequest is the request body for updating the GardenParty scene.
type GardenPartyUpdateRequest struct {
	SceneID string `json:"scene_id"`
	Backend string `json:"backend"` // "erth.ai" or "next.erth.ai"
}

// GardenPartyUpdateResponse is the response from a GardenParty update.
type GardenPartyUpdateResponse struct {
	JobID   string `json:"job_id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// GardenPartyInfo represents the current GardenParty configuration.
type GardenPartyInfo struct {
	SceneID  string `json:"scene_id"`
	Backend  string `json:"backend"`
	SceneURL string `json:"scene_url"`
}

// GardenPartyBuildStatus represents the status of an Amplify build.
type GardenPartyBuildStatus struct {
	JobID     string               `json:"job_id"`
	Status    string               `json:"status"` // "PENDING","RUNNING","SUCCEED","FAILED","CANCELLING","CANCELLED"
	Steps     []WorkflowJobSummary `json:"steps"`
	StartedAt string              `json:"started_at,omitempty"`
	EndedAt   string              `json:"ended_at,omitempty"`
}
