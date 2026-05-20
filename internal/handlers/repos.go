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

	"github.com/kumaranand48/shipyard/internal/auth"
	"github.com/kumaranand48/shipyard/internal/config"
	ghclient "github.com/kumaranand48/shipyard/internal/github"
	"github.com/kumaranand48/shipyard/internal/k8s"
	"github.com/kumaranand48/shipyard/internal/models"
	"github.com/kumaranand48/shipyard/internal/store"
)

// RepoHandler handles repository-related API routes.
type RepoHandler struct {
	github    *ghclient.Client
	k8s       *k8s.Client
	repos     []config.RepoConfig
	stages    []config.StageConfig
	store     *store.Store
	ticketRe  *regexp.Regexp
	ticketURL string // template with {ticket} placeholder
}

// NewRepoHandler creates a new RepoHandler.
func NewRepoHandler(gh *ghclient.Client, k8sClient *k8s.Client, repos []config.RepoConfig, stages []config.StageConfig, st *store.Store, ticket config.TicketConfig) *RepoHandler {
	h := &RepoHandler{
		github:    gh,
		k8s:       k8sClient,
		repos:     repos,
		stages:    stages,
		store:     st,
		ticketURL: ticket.URLTemplate,
	}
	if ticket.Pattern != "" {
		re, err := regexp.Compile(ticket.Pattern)
		if err != nil {
			log.Printf("WARNING: invalid ticket pattern %q — ticket extraction disabled: %v", ticket.Pattern, err)
		} else {
			h.ticketRe = re
		}
	}
	return h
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
	rc, ok := config.GetRepoByName(h.repos, repoName)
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
	rc, ok := config.GetRepoByName(h.repos, repoName)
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
	for _, s := range h.stages {
		if s.Name == req.Stage {
			stageSource = s.Source
			stageTarget = s.Target
			break
		}
	}
	if stageSource == "" {
		writeError(w, http.StatusBadRequest, "invalid stage")
		return
	}

	// Verify target branch exists
	if !h.github.BranchExists(rc.Owner(), rc.Repo(), stageTarget) {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("%s branch does not exist in this repository", stageTarget))
		return
	}

	// Check if promotion is blocked
	blocked, reason := h.isPromotionBlocked(*rc, req.Stage)
	if blocked {
		writeError(w, http.StatusConflict, fmt.Sprintf("promotion blocked: %s", reason))
		return
	}

	// Build PR body with commit list
	compare, err := h.github.CompareBranches(rc.Owner(), rc.Repo(), stageTarget, stageSource)
	prBody := h.buildPRBody(rc.Label, stageSource, stageTarget, compare, err)

	// Create the PR
	title := fmt.Sprintf("[Promote] %s — %s → %s", rc.Label, stageSource, stageTarget)
	created, err := h.github.CreatePR(rc.Owner(), rc.Repo(), title, prBody, stageSource, stageTarget)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create PR")
		return
	}

	h.github.InvalidatePRListCache(rc.Owner(), rc.Repo(), stageTarget, stageSource)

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

// HandleCompare returns the commit diff between two branches.
func (h *RepoHandler) HandleCompare(w http.ResponseWriter, r *http.Request) {
	repoName := chi.URLParam(r, "repo")
	base := chi.URLParam(r, "base")
	head := chi.URLParam(r, "head")

	rc, ok := config.GetRepoByName(h.repos, repoName)
	if !ok {
		writeError(w, http.StatusNotFound, "repository not found")
		return
	}

	// Validate against configured branches
	allowedBranches := h.allowedBranchSet()
	if !allowedBranches[base] || !allowedBranches[head] {
		writeError(w, http.StatusBadRequest, "base and head must be configured release branches")
		return
	}

	compare, err := h.github.CompareBranches(rc.Owner(), rc.Repo(), base, head)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "comparison failed")
		return
	}

	result := h.buildCompareResult(compare, base, head)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

// HandleGetBranches returns the branches for a repository.
func (h *RepoHandler) HandleGetBranches(w http.ResponseWriter, r *http.Request) {
	repoName := chi.URLParam(r, "repo")
	rc, ok := config.GetRepoByName(h.repos, repoName)
	if !ok {
		writeError(w, http.StatusNotFound, "repository not found")
		return
	}

	branches, err := h.github.GetBranches(rc.Owner(), rc.Repo())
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

// allowedBranchSet returns a set of all branches referenced in the configured stages.
func (h *RepoHandler) allowedBranchSet() map[string]bool {
	allowed := make(map[string]bool)
	for _, s := range h.stages {
		allowed[s.Source] = true
		allowed[s.Target] = true
	}
	return allowed
}

// --- internal helpers ---

func (h *RepoHandler) buildRepoStatus(rc config.RepoConfig) models.RepoStatus {
	// Collect unique branches from stages
	branchSet := h.allowedBranchSet()
	var releaseBranches []string
	for b := range branchSet {
		if h.github.BranchExists(rc.Owner(), rc.Repo(), b) {
			releaseBranches = append(releaseBranches, b)
		}
	}

	// Gather branch HEAD SHAs in parallel
	branchSHAs := make(map[string]string)
	var shaMu sync.Mutex
	var shaWG sync.WaitGroup
	for _, branch := range releaseBranches {
		shaWG.Add(1)
		go func(b string) {
			defer shaWG.Done()
			sha, err := h.github.GetBranchHead(rc.Owner(), rc.Repo(), b)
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

	for _, s := range h.stages {
		// Skip stage if target branch doesn't exist
		if _, exists := branchSHAs[s.Target]; !exists {
			if _, sourceExists := branchSHAs[s.Source]; !sourceExists {
				continue
			}
		}

		stageWG.Add(1)
		go func(stage config.StageConfig) {
			defer stageWG.Done()
			ss := h.buildStageStatus(rc, stage.Name, stage.Source, stage.Target, branchSHAs)
			stageMu.Lock()
			stages[stage.Name] = ss
			stageMu.Unlock()
		}(s)
	}
	stageWG.Wait()

	// Fetch GitHub releases from store
	latestReleasesMap := h.store.GetLatestReleasesByBranch(rc.Name, releaseBranches)
	latestReleases := make(map[string]*models.RepoRelease)
	for k, v := range latestReleasesMap {
		cp := *v
		latestReleases[k] = &cp
	}

	driftWarnings := computeDriftWarnings(stages)

	return models.RepoStatus{
		Name:            rc.Name,
		Label:           rc.Label,
		GitHubPath:      rc.GitHubPath,
		Stages:          stages,
		BranchSHAs:      branchSHAs,
		DriftWarnings:   driftWarnings,
		EnvironmentURLs: rc.EnvironmentURLs,
		HasLTS:          branchSHAs["lts"] != "",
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
	prs, err := h.github.GetPRs(rc.Owner(), rc.Repo(), target, source)
	if err == nil && len(prs) > 0 {
		pr := prs[0]
		prInfo := &models.PRInfo{
			Number: pr.Number,
			URL:    pr.HTMLURL,
			Status: "open",
			Title:  pr.Title,
			Author: pr.User.Login,
		}
		if fc, add, del, ferr := h.github.GetPRFiles(rc.Owner(), rc.Repo(), pr.Number); ferr == nil {
			prInfo.FilesChanged = fc
			prInfo.Additions = add
			prInfo.Deletions = del
		}
		ss.PR = prInfo
	}

	// Workflow health for the TARGET branch
	if _, ok := branchSHAs[target]; ok {
		ss.WorkflowHealth = h.getWorkflowHealthForBranch(rc, target)
	} else {
		ss.WorkflowHealth = models.WorkflowHealth{Status: "unknown"}
	}

	// Workflow health for the SOURCE branch
	if _, ok := branchSHAs[source]; ok {
		ss.SourceWorkflowHealth = h.getWorkflowHealthForBranch(rc, source)
	} else {
		ss.SourceWorkflowHealth = models.WorkflowHealth{Status: "unknown"}
	}

	// K8s health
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

	// Commits ahead
	if _, hasSource := branchSHAs[source]; hasSource {
		if compare, err := h.github.CompareBranches(rc.Owner(), rc.Repo(), target, source); err == nil {
			ss.CommitsAhead = compare.AheadBy
		}
	}

	ss.Blocked, ss.BlockReason = h.isPromotionBlocked(rc, stageName)

	return ss
}

func (h *RepoHandler) isPromotionBlocked(rc config.RepoConfig, stageName string) (bool, string) {
	// Find the stage and its index
	var stageIdx int = -1
	for i, s := range h.stages {
		if s.Name == stageName {
			stageIdx = i
			break
		}
	}

	// First stage is never blocked by a prior stage
	if stageIdx <= 0 {
		return false, ""
	}

	// Check that the source branch (which is the prior stage's target) is healthy
	stage := h.stages[stageIdx]
	wh := h.getWorkflowHealthForBranch(rc, stage.Source)
	if wh.Status == "failure" {
		return true, fmt.Sprintf("%s workflow is failing", stage.Source)
	}
	return false, ""
}

func (h *RepoHandler) getWorkflowHealthForBranch(rc config.RepoConfig, branch string) models.WorkflowHealth {
	run, err := h.github.GetLatestWorkflowRun(rc.Owner(), rc.Repo(), rc.MonitorWorkflow, branch)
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

	if jobs, jerr := h.github.GetWorkflowRunJobs(rc.Owner(), rc.Repo(), run.ID); jerr == nil {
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

func (h *RepoHandler) buildPRBody(label, source, target string, compare *ghclient.CompareResult, compareErr error) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("## Promote %s: `%s` → `%s`\n\n", label, source, target))
	sb.WriteString("This PR was automatically created by Shipyard.\n\n")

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

			ticketLinks := ""
			if h.ticketRe != nil {
				tickets := h.ticketRe.FindAllString(msg, -1)
				for _, t := range tickets {
					if h.ticketURL != "" {
						ticketLinks += fmt.Sprintf(" [%s](%s)", t, strings.ReplaceAll(h.ticketURL, "{ticket}", t))
					} else {
						ticketLinks += " " + t
					}
				}
			}

			sb.WriteString(fmt.Sprintf("- `%s` %s (%s)%s\n", sha, msg, author, ticketLinks))
		}
		sb.WriteString("\n")

		if h.ticketRe != nil {
			allTickets := map[string]bool{}
			for _, commit := range compare.Commits {
				for _, t := range h.ticketRe.FindAllString(commit.Commit.Message, -1) {
					allTickets[t] = true
				}
			}
			if len(allTickets) > 0 {
				sb.WriteString("### Tickets\n\n")
				for t := range allTickets {
					if h.ticketURL != "" {
						sb.WriteString(fmt.Sprintf("- [%s](%s)\n", t, strings.ReplaceAll(h.ticketURL, "{ticket}", t)))
					} else {
						sb.WriteString(fmt.Sprintf("- %s\n", t))
					}
				}
			}
		}
	}

	return sb.String()
}

func (h *RepoHandler) buildCompareResult(compare *ghclient.CompareResult, base, head string) models.CompareResult {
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
		var tickets []string
		if h.ticketRe != nil {
			tickets = h.ticketRe.FindAllString(c.Commit.Message, -1)
		}

		ci := models.CommitInfo{
			SHA:       sha,
			ShortSHA:  shortSHA,
			Message:   c.Commit.Message,
			Author:    c.Commit.Author.Name,
			Date:      c.Commit.Author.Date,
			URL:       c.HTMLURL,
			TicketIDs: tickets,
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
