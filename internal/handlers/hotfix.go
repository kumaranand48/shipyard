package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"

	"github.com/kumaranand48/shipyard/internal/auth"
	"github.com/kumaranand48/shipyard/internal/config"
	ghclient "github.com/kumaranand48/shipyard/internal/github"
	"github.com/kumaranand48/shipyard/internal/models"
)

var safeBranchName = regexp.MustCompile(`^[a-zA-Z0-9_\-./]+$`)

type HotfixHandler struct {
	github    *ghclient.Client
	repos     []config.RepoConfig
	ticketRe  *regexp.Regexp
	ticketURL string
}

func NewHotfixHandler(gh *ghclient.Client, repos []config.RepoConfig, ticket config.TicketConfig) *HotfixHandler {
	h := &HotfixHandler{github: gh, repos: repos, ticketURL: ticket.URLTemplate}
	if ticket.Pattern != "" {
		re, err := regexp.Compile(ticket.Pattern)
		if err != nil {
			log.Printf("WARNING: invalid ticket pattern %q in hotfix handler: %v", ticket.Pattern, err)
		} else {
			h.ticketRe = re
		}
	}
	return h
}

func (h *HotfixHandler) HandleHotfix(w http.ResponseWriter, r *http.Request) {
	repoName := chi.URLParam(r, "repo")
	rc, ok := config.GetRepoByName(h.repos, repoName)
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

	if !safeBranchName.MatchString(req.SourceBranch) || len(req.SourceBranch) > 255 {
		writeError(w, http.StatusBadRequest, "source_branch contains invalid characters")
		return
	}

	if req.TargetBranch == "" {
		writeError(w, http.StatusBadRequest, "target_branch is required")
		return
	}

	if !h.github.BranchExists(rc.Owner(), rc.Repo(), req.SourceBranch) {
		writeError(w, http.StatusBadRequest, "source branch does not exist")
		return
	}
	if !h.github.BranchExists(rc.Owner(), rc.Repo(), req.TargetBranch) {
		writeError(w, http.StatusBadRequest, "target branch does not exist")
		return
	}

	compare, compareErr := h.github.CompareBranches(rc.Owner(), rc.Repo(), req.TargetBranch, req.SourceBranch)

	rh := &RepoHandler{ticketRe: h.ticketRe, ticketURL: h.ticketURL}
	prBody := rh.buildPRBody(rc.Label, req.SourceBranch, req.TargetBranch, compare, compareErr)
	prBody = "**Hotfix PR** — created by Shipyard.\n\n" + prBody

	title := fmt.Sprintf("[Hotfix] %s — %s → %s", rc.Label, req.SourceBranch, req.TargetBranch)
	created, err := h.github.CreatePR(rc.Owner(), rc.Repo(), title, prBody, req.SourceBranch, req.TargetBranch)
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
