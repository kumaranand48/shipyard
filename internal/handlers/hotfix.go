package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"

	"github.com/dotErth/release-orchestrator/internal/auth"
	"github.com/dotErth/release-orchestrator/internal/config"
	ghclient "github.com/dotErth/release-orchestrator/internal/github"
	"github.com/dotErth/release-orchestrator/internal/models"
)

// safeBranchName only allows characters that are valid in a git branch name.
// Rejects anything that could be used for injection or path traversal.
var safeBranchName = regexp.MustCompile(`^[a-zA-Z0-9_\-./]+$`)

// HotfixHandler handles hotfix PR creation.
type HotfixHandler struct {
	github *ghclient.Client
	org    string
}

// NewHotfixHandler creates a new HotfixHandler.
func NewHotfixHandler(gh *ghclient.Client, org string) *HotfixHandler {
	return &HotfixHandler{github: gh, org: org}
}

// HandleHotfix creates a hotfix PR from a source branch to a release target.
func (h *HotfixHandler) HandleHotfix(w http.ResponseWriter, r *http.Request) {
	repoName := chi.URLParam(r, "repo")
	rc, ok := config.GetRepoByName(repoName)
	if !ok {
		writeError(w, http.StatusNotFound, "repository not found")
		return
	}

	var req models.HotfixRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.SourceBranch == "" {
		writeError(w, http.StatusBadRequest, "source_branch is required")
		return
	}

	// Validate branch name format before touching GitHub API
	if !safeBranchName.MatchString(req.SourceBranch) || len(req.SourceBranch) > 255 {
		writeError(w, http.StatusBadRequest, "source_branch contains invalid characters")
		return
	}

	// Target must be a known release branch (not development — hotfixes go forward)
	validTargets := map[string]bool{
		"staging": true,
		"main":    true,
		"lts":     true,
	}
	if !validTargets[req.TargetBranch] {
		writeError(w, http.StatusBadRequest, "target_branch must be staging, main, or lts")
		return
	}

	// Verify source branch actually exists on GitHub
	if !h.github.BranchExists(h.org, rc.Name, req.SourceBranch) {
		writeError(w, http.StatusBadRequest, "source branch does not exist")
		return
	}

	// Verify target branch exists (lts may not be present on all repos)
	if !h.github.BranchExists(h.org, rc.Name, req.TargetBranch) {
		writeError(w, http.StatusBadRequest, "target branch does not exist")
		return
	}

	compare, compareErr := h.github.CompareBranches(h.org, rc.Name, req.TargetBranch, req.SourceBranch)
	prBody := buildPRBody(rc.Label, req.SourceBranch, req.TargetBranch, compare, compareErr)
	prBody = "⚠️ **Hotfix PR** — created by Release Orchestrator.\n\n" + prBody

	title := fmt.Sprintf("[Hotfix] %s — %s → %s", rc.Label, req.SourceBranch, req.TargetBranch)
	created, err := h.github.CreatePR(h.org, rc.Name, title, prBody, req.SourceBranch, req.TargetBranch)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create hotfix PR")
		return
	}

	userEmail := "unknown"
	if u := auth.GetUser(r); u != nil {
		userEmail = u.Email
	}
	log.Printf("audit: hotfix repo=%s source=%s target=%s pr=%d user=%s",
		rc.Name, req.SourceBranch, req.TargetBranch, created.Number, userEmail)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(models.PromoteResponse{
		PRURL:    created.HTMLURL,
		PRNumber: created.Number,
		Message:  fmt.Sprintf("Hotfix PR #%d created", created.Number),
	})
}
