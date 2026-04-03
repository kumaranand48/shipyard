package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/dotErth/release-orchestrator/internal/auth"
	"github.com/dotErth/release-orchestrator/internal/config"
	ghclient "github.com/dotErth/release-orchestrator/internal/github"
	"github.com/dotErth/release-orchestrator/internal/k8s"
	"github.com/dotErth/release-orchestrator/internal/models"
	"github.com/dotErth/release-orchestrator/internal/store"
)

// Pipeline stages in order
var stageOrder = []struct {
	Name   string
	Source string
	Target string
}{
	{"dev-to-staging", "development", "staging"},
	{"staging-to-main", "staging", "main"},
	{"main-to-lts", "main", "lts"},
}

var linearTicketRe = regexp.MustCompile(`DOT-\d+`)

// RepoHandler handles repository-related API routes.
type RepoHandler struct {
	github *ghclient.Client
	k8s    *k8s.Client
	org    string
	repos  []config.RepoConfig
	store  *store.Store
}

// NewRepoHandler creates a new RepoHandler.
func NewRepoHandler(gh *ghclient.Client, k8sClient *k8s.Client, org string, repos []config.RepoConfig, st *store.Store) *RepoHandler {
	return &RepoHandler{
		github: gh,
		k8s:    k8sClient,
		org:    org,
		repos:  repos,
		store:  st,
	}
}

// HandleListRepos returns status for all repositories.
func (h *RepoHandler) HandleListRepos(w http.ResponseWriter, r *http.Request) {
	var (
		mu      sync.Mutex
		wg      sync.WaitGroup
		results = make([]models.RepoStatus, len(h.repos))
	)

	for i, repo := range h.repos {
		wg.Add(1)
		go func(idx int, rc config.RepoConfig) {
			defer wg.Done()
			status := h.buildRepoStatus(rc)
			mu.Lock()
			results[idx] = status
			mu.Unlock()
		}(i, repo)
	}

	wg.Wait()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

// HandleGetRepo returns detailed status for a single repository.
func (h *RepoHandler) HandleGetRepo(w http.ResponseWriter, r *http.Request) {
	repoName := chi.URLParam(r, "repo")
	rc, ok := config.GetRepoByName(repoName)
	if !ok {
		writeError(w, http.StatusNotFound, "repository not found")
		return
	}

	status := h.buildRepoStatus(*rc)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}

// HandlePromote creates a PR for the next promotion stage.
func (h *RepoHandler) HandlePromote(w http.ResponseWriter, r *http.Request) {
	repoName := chi.URLParam(r, "repo")
	rc, ok := config.GetRepoByName(repoName)
	if !ok {
		writeError(w, http.StatusNotFound, "repository not found")
		return
	}

	var req models.PromoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Find the stage
	var stageSource, stageTarget string
	for _, s := range stageOrder {
		if s.Name == req.Stage {
			stageSource = s.Source
			stageTarget = s.Target
			break
		}
	}
	if stageSource == "" {
		writeError(w, http.StatusBadRequest, "invalid stage: must be dev-to-staging, staging-to-main, or main-to-lts")
		return
	}

	// For main-to-lts, verify LTS branch exists
	if req.Stage == "main-to-lts" {
		if !h.github.BranchExists(h.org, rc.Name, "lts") {
			writeError(w, http.StatusBadRequest, "lts branch does not exist in this repository")
			return
		}
	}

	// Check if promotion is blocked
	blocked, reason := h.isPromotionBlocked(*rc, req.Stage)
	if blocked {
		writeError(w, http.StatusConflict, fmt.Sprintf("promotion blocked: %s", reason))
		return
	}

	// Build PR body with commit list
	compare, err := h.github.CompareBranches(h.org, rc.Name, stageTarget, stageSource)
	prBody := buildPRBody(rc.Label, stageSource, stageTarget, compare, err)

	// Create the PR
	title := fmt.Sprintf("[Promote] %s — %s → %s", rc.Label, stageSource, stageTarget)
	created, err := h.github.CreatePR(h.org, rc.Name, title, prBody, stageSource, stageTarget)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create PR")
		return
	}

	// Bust the PR list cache so the next /api/repos call sees the new PR immediately
	h.github.InvalidatePRListCache(h.org, rc.Name, stageTarget, stageSource)

	userEmail := "unknown"
	if u := auth.GetUser(r); u != nil {
		userEmail = u.Email
	}
	log.Printf("audit: promote repo=%s stage=%s pr=%d user=%s", rc.Name, req.Stage, created.Number, userEmail)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(models.PromoteResponse{
		PRURL:    created.HTMLURL,
		PRNumber: created.Number,
		Message:  fmt.Sprintf("PR #%d created: %s", created.Number, created.HTMLURL),
	})
}

// allowedBranches is the fixed set of release branches this tool operates on.
var allowedBranches = map[string]bool{
	"development": true,
	"staging":     true,
	"main":        true,
	"lts":         true,
}

// HandleCompare returns the commit diff between two branches.
// base and head are validated against the fixed release branch allowlist.
func (h *RepoHandler) HandleCompare(w http.ResponseWriter, r *http.Request) {
	repoName := chi.URLParam(r, "repo")
	base := chi.URLParam(r, "base")
	head := chi.URLParam(r, "head")

	rc, ok := config.GetRepoByName(repoName)
	if !ok {
		writeError(w, http.StatusNotFound, "repository not found")
		return
	}

	if !allowedBranches[base] || !allowedBranches[head] {
		writeError(w, http.StatusBadRequest, "base and head must be release branches: development, staging, main, lts")
		return
	}

	compare, err := h.github.CompareBranches(h.org, rc.Name, base, head)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "comparison failed")
		return
	}

	result := buildCompareResult(compare, base, head)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// HandleGetBranches returns the branches for a repository.
func (h *RepoHandler) HandleGetBranches(w http.ResponseWriter, r *http.Request) {
	repoName := chi.URLParam(r, "repo")
	rc, ok := config.GetRepoByName(repoName)
	if !ok {
		writeError(w, http.StatusNotFound, "repository not found")
		return
	}

	branches, err := h.github.GetBranches(h.org, rc.Name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to get branches")
		return
	}

	type branchInfo struct {
		Name string `json:"name"`
		SHA  string `json:"sha"`
	}
	result := make([]branchInfo, 0, len(branches))
	for _, b := range branches {
		result = append(result, branchInfo{Name: b.Name, SHA: b.Commit.SHA})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// --- internal helpers ---

func (h *RepoHandler) buildRepoStatus(rc config.RepoConfig) models.RepoStatus {
	releaseBranches := []string{"development", "staging", "main"}

	// Check for LTS branch
	hasLTS := h.github.BranchExists(h.org, rc.Name, "lts")
	if hasLTS {
		releaseBranches = append(releaseBranches, "lts")
	}

	// Gather branch HEAD SHAs in parallel
	branchSHAs := make(map[string]string)
	var shaMu sync.Mutex
	var shaWG sync.WaitGroup
	for _, branch := range releaseBranches {
		shaWG.Add(1)
		go func(b string) {
			defer shaWG.Done()
			sha, err := h.github.GetBranchHead(h.org, rc.Name, b)
			shaMu.Lock()
			if err == nil {
				branchSHAs[b] = sha
			}
			shaMu.Unlock()
		}(branch)
	}
	shaWG.Wait()

	// Build stage statuses in parallel
	stages := make(map[string]models.StageStatus)
	var stageMu sync.Mutex
	var stageWG sync.WaitGroup

	for _, s := range stageOrder {
		// Skip LTS stage if no LTS branch
		if s.Target == "lts" && !hasLTS {
			continue
		}

		stageWG.Add(1)
		go func(stageName, source, target string) {
			defer stageWG.Done()
			ss := h.buildStageStatus(rc, stageName, source, target, branchSHAs)
			stageMu.Lock()
			stages[stageName] = ss
			stageMu.Unlock()
		}(s.Name, s.Source, s.Target)
	}
	stageWG.Wait()

	// Fetch GitHub releases from store (disk-cached, never stale)
	latestReleasesMap := h.store.GetLatestReleasesByBranch(rc.Name, releaseBranches)
	latestReleases := make(map[string]*models.RepoRelease)
	for k, v := range latestReleasesMap {
		cp := *v
		latestReleases[k] = &cp
	}

	// Compute drift warnings
	driftWarnings := computeDriftWarnings(stages)

	return models.RepoStatus{
		Name:            rc.Name,
		Label:           rc.Label,
		GitHubPath:      rc.GitHubPath,
		Stages:          stages,
		BranchSHAs:      branchSHAs,
		DriftWarnings:   driftWarnings,
		EnvironmentURLs: rc.EnvironmentURLs,
		HasLTS:          hasLTS,
		LatestReleases:  latestReleases,
	}
}

func (h *RepoHandler) buildStageStatus(rc config.RepoConfig, stageName, source, target string, branchSHAs map[string]string) models.StageStatus {
	ss := models.StageStatus{
		Stage:        stageName,
		SourceBranch: source,
		TargetBranch: target,
	}

	// Find open PRs
	prs, err := h.github.GetPRs(h.org, rc.Name, target, source)
	if err == nil && len(prs) > 0 {
		pr := prs[0]
		prInfo := &models.PRInfo{
			Number: pr.Number,
			URL:    pr.HTMLURL,
			Status: "open",
			Title:  pr.Title,
			Author: pr.User.Login,
		}
		// Fetch files changed for this PR (best-effort)
		if fc, add, del, ferr := h.github.GetPRFiles(h.org, rc.Name, pr.Number); ferr == nil {
			prInfo.FilesChanged = fc
			prInfo.Additions = add
			prInfo.Deletions = del
		}
		ss.PR = prInfo
	}

	// Workflow health for the TARGET branch (post-merge deploy status)
	if _, ok := branchSHAs[target]; ok {
		ss.WorkflowHealth = h.getWorkflowHealthForBranch(rc, target)
	} else {
		ss.WorkflowHealth = models.WorkflowHealth{Status: "unknown"}
	}

	// Workflow health for the SOURCE branch (pipeline currently running on source)
	if _, ok := branchSHAs[source]; ok {
		ss.SourceWorkflowHealth = h.getWorkflowHealthForBranch(rc, source)
	} else {
		ss.SourceWorkflowHealth = models.WorkflowHealth{Status: "unknown"}
	}

	// K8s health for the target namespace
	if ns, ok := rc.Namespaces[target]; ok {
		ph := h.k8s.GetPodHealth(ns)
		ss.K8sHealth = models.K8sHealth{
			Total:     ph.Total,
			Ready:     ph.Ready,
			Failed:    ph.Failed,
			Status:    ph.Status,
			Namespace: ph.Namespace,
		}
	} else {
		ss.K8sHealth = models.K8sHealth{Status: "unknown"}
	}

	// Commits ahead (source ahead of target)
	if _, hasSource := branchSHAs[source]; hasSource {
		if compare, err := h.github.CompareBranches(h.org, rc.Name, target, source); err == nil {
			ss.CommitsAhead = compare.AheadBy
		}
	}

	// Determine if blocked
	ss.Blocked, ss.BlockReason = h.isPromotionBlocked(rc, stageName)

	return ss
}

// isPromotionBlocked returns (blocked, reason) for a given promotion stage.
func (h *RepoHandler) isPromotionBlocked(rc config.RepoConfig, stageName string) (bool, string) {
	// dev-to-staging is never blocked by a prior stage
	if stageName == "dev-to-staging" {
		return false, ""
	}

	// staging-to-main requires staging to be healthy
	if stageName == "staging-to-main" {
		wh := h.getWorkflowHealthForBranch(rc, "staging")
		if wh.Status == "failure" {
			return true, "staging workflow is failing"
		}
		if wh.Status == "unknown" {
			return false, "" // allow when unknown, don't hard block
		}
		return false, ""
	}

	// main-to-lts requires main to be healthy
	if stageName == "main-to-lts" {
		wh := h.getWorkflowHealthForBranch(rc, "main")
		if wh.Status == "failure" {
			return true, "main workflow is failing"
		}
		return false, ""
	}

	return false, ""
}

func (h *RepoHandler) getWorkflowHealth(rc config.RepoConfig, branch, _ string) models.WorkflowHealth {
	return h.getWorkflowHealthForBranch(rc, branch)
}

func (h *RepoHandler) getWorkflowHealthForBranch(rc config.RepoConfig, branch string) models.WorkflowHealth {
	run, err := h.github.GetLatestWorkflowRun(h.org, rc.Name, rc.MonitorWorkflow, branch)
	if err != nil || run == nil {
		return models.WorkflowHealth{Status: "unknown"}
	}

	status := "unknown"
	switch {
	case run.Status == "in_progress" || run.Status == "queued":
		status = "in_progress"
	case run.Conclusion == "success":
		status = "success"
	case run.Conclusion == "failure" || run.Conclusion == "cancelled":
		status = "failure"
	}

	wh := models.WorkflowHealth{
		Status:    status,
		RunURL:    run.HTMLURL,
		RunID:     run.ID,
		Commit:    run.HeadSHA,
		UpdatedAt: run.UpdatedAt.Format(time.RFC3339),
	}
	if run.Status == "completed" {
		wh.CompletedAt = run.UpdatedAt.Format(time.RFC3339)
	}

	// Fetch jobs for this run (best-effort, cached 60s)
	if jobs, jerr := h.github.GetWorkflowRunJobs(h.org, rc.Name, run.ID); jerr == nil {
		for _, j := range jobs {
			dur := 0
			if j.Status == "completed" && !j.CompletedAt.IsZero() && !j.StartedAt.IsZero() {
				dur = int(j.CompletedAt.Sub(j.StartedAt).Seconds())
			}
			wh.Jobs = append(wh.Jobs, models.WorkflowJobSummary{
				Name:       j.Name,
				Status:     j.Status,
				Conclusion: j.Conclusion,
				DurationS:  dur,
			})
		}
	}

	return wh
}

func buildPRBody(label, source, target string, compare *ghclient.CompareResult, compareErr error) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("## Promote %s: `%s` → `%s`\n\n", label, source, target))
	sb.WriteString("This PR was automatically created by the Release Orchestrator.\n\n")

	if compareErr != nil || compare == nil {
		sb.WriteString("_Unable to fetch commit list._\n")
		return sb.String()
	}

	sb.WriteString(fmt.Sprintf("**%d commits** ahead\n\n", compare.AheadBy))

	if len(compare.Commits) > 0 {
		sb.WriteString("### Commits\n\n")
		for _, commit := range compare.Commits {
			sha := commit.SHA
			if len(sha) > 7 {
				sha = sha[:7]
			}
			msg := firstLine(commit.Commit.Message)
			author := commit.Commit.Author.Name

			// Find Linear ticket references
			tickets := linearTicketRe.FindAllString(msg, -1)
			ticketLinks := ""
			if len(tickets) > 0 {
				for _, t := range tickets {
					ticketLinks += fmt.Sprintf(" [%s](https://linear.app/dotearth/issue/%s)", t, t)
				}
			}

			sb.WriteString(fmt.Sprintf("- `%s` %s (%s)%s\n", sha, msg, author, ticketLinks))
		}
		sb.WriteString("\n")

		// Collect unique Linear IDs
		allTickets := map[string]bool{}
		for _, commit := range compare.Commits {
			for _, t := range linearTicketRe.FindAllString(commit.Commit.Message, -1) {
				allTickets[t] = true
			}
		}
		if len(allTickets) > 0 {
			sb.WriteString("### Linear Tickets\n\n")
			for t := range allTickets {
				sb.WriteString(fmt.Sprintf("- [%s](https://linear.app/dotearth/issue/%s)\n", t, t))
			}
		}
	}

	return sb.String()
}

func buildCompareResult(compare *ghclient.CompareResult, base, head string) models.CompareResult {
	result := models.CompareResult{
		AheadBy:  compare.AheadBy,
		BehindBy: compare.BehindBy,
		BaseRef:  base,
		HeadRef:  head,
	}

	for _, c := range compare.Commits {
		sha := c.SHA
		shortSHA := sha
		if len(sha) > 7 {
			shortSHA = sha[:7]
		}
		tickets := linearTicketRe.FindAllString(c.Commit.Message, -1)

		ci := models.CommitInfo{
			SHA:       sha,
			ShortSHA:  shortSHA,
			Message:   c.Commit.Message,
			Author:    c.Commit.Author.Name,
			Date:      c.Commit.Author.Date,
			URL:       c.HTMLURL,
			LinearIDs: tickets,
		}
		result.Commits = append(result.Commits, ci)
	}
	return result
}

func computeDriftWarnings(stages map[string]models.StageStatus) []models.DriftWarning {
	var warnings []models.DriftWarning
	for _, ss := range stages {
		if ss.CommitsAhead > 5 {
			warnings = append(warnings, models.DriftWarning{
				Base:  ss.TargetBranch,
				Head:  ss.SourceBranch,
				Ahead: ss.CommitsAhead,
			})
		}
	}
	return warnings
}

func firstLine(s string) string {
	idx := strings.IndexByte(s, '\n')
	if idx < 0 {
		return s
	}
	return s[:idx]
}

func writeError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(models.ErrorResponse{Error: msg})
}
