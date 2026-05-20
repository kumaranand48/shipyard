package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/kumaranand48/shipyard/internal/config"
	ghclient "github.com/kumaranand48/shipyard/internal/github"
	"github.com/kumaranand48/shipyard/internal/models"
)

const activityCacheTTL = 5 * time.Minute

type ActivityHandler struct {
	github      *ghclient.Client
	repos       []config.RepoConfig
	stages      []config.StageConfig
	cacheMu     sync.RWMutex
	cache       []models.ActivityEvent
	cacheExpiry time.Time
}

func NewActivityHandler(gh *ghclient.Client, repos []config.RepoConfig, stages []config.StageConfig) *ActivityHandler {
	return &ActivityHandler{
		github: gh,
		repos:  repos,
		stages: stages,
	}
}

func (h *ActivityHandler) HandleActivity(w http.ResponseWriter, r *http.Request) {
	events := h.getEvents()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(events)
}

func (h *ActivityHandler) getEvents() []models.ActivityEvent {
	h.cacheMu.RLock()
	if time.Now().Before(h.cacheExpiry) && h.cache != nil {
		events := h.cache
		h.cacheMu.RUnlock()
		return events
	}
	h.cacheMu.RUnlock()

	events := h.fetchEvents()

	h.cacheMu.Lock()
	h.cache = events
	h.cacheExpiry = time.Now().Add(activityCacheTTL)
	h.cacheMu.Unlock()

	return events
}

// releaseBranches returns the unique set of branches from configured stages.
func (h *ActivityHandler) releaseBranches() []string {
	seen := make(map[string]bool)
	var branches []string
	for _, s := range h.stages {
		if !seen[s.Source] {
			seen[s.Source] = true
			branches = append(branches, s.Source)
		}
		if !seen[s.Target] {
			seen[s.Target] = true
			branches = append(branches, s.Target)
		}
	}
	return branches
}

func (h *ActivityHandler) fetchEvents() []models.ActivityEvent {
	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		events []models.ActivityEvent
	)

	for _, repo := range h.repos {
		wg.Add(1)
		go func(rc config.RepoConfig) {
			defer wg.Done()
			repoEvents := h.fetchRepoEvents(rc)
			mu.Lock()
			events = append(events, repoEvents...)
			mu.Unlock()
		}(repo)
	}

	wg.Wait()

	sort.Slice(events, func(i, j int) bool {
		return events[i].Timestamp.After(events[j].Timestamp)
	})

	if len(events) > 50 {
		events = events[:50]
	}

	return events
}

func (h *ActivityHandler) fetchRepoEvents(rc config.RepoConfig) []models.ActivityEvent {
	var events []models.ActivityEvent
	branches := h.releaseBranches()

	runs, err := h.github.ListRecentWorkflowRuns(rc.Owner(), rc.Repo(), rc.MonitorWorkflow, branches, 5)
	if err == nil {
		for _, run := range runs {
			eventType := ""
			switch {
			case run.Conclusion == "success":
				eventType = "workflow_success"
			case run.Conclusion == "failure" || run.Conclusion == "cancelled":
				eventType = "workflow_failure"
			case run.Status == "in_progress":
				eventType = "workflow_in_progress"
			default:
				continue
			}

			events = append(events, models.ActivityEvent{
				Type:      eventType,
				Repo:      rc.Name,
				RepoLabel: rc.Label,
				Branch:    run.HeadBranch,
				Actor:     run.Actor.Login,
				Message:   fmt.Sprintf("%s on %s — %s", run.Name, run.HeadBranch, conclusionLabel(run.Conclusion)),
				URL:       run.HTMLURL,
				Timestamp: run.UpdatedAt,
			})
		}
	}

	for _, branch := range branches {
		prs, err := h.github.GetPRs(rc.Owner(), rc.Repo(), branch, "")
		if err == nil {
			for _, pr := range prs {
				events = append(events, models.ActivityEvent{
					Type:      "pr_created",
					Repo:      rc.Name,
					RepoLabel: rc.Label,
					Branch:    branch,
					Actor:     pr.User.Login,
					Message:   fmt.Sprintf("PR #%d: %s", pr.Number, pr.Title),
					URL:       pr.HTMLURL,
					Timestamp: pr.CreatedAt,
				})
			}
		}

		merged, err := h.github.GetMergedPRs(rc.Owner(), rc.Repo(), branch, 5)
		if err == nil {
			for _, pr := range merged {
				if pr.MergedAt == nil {
					continue
				}
				events = append(events, models.ActivityEvent{
					Type:      "pr_merged",
					Repo:      rc.Name,
					RepoLabel: rc.Label,
					Branch:    branch,
					Actor:     pr.User.Login,
					Message:   fmt.Sprintf("PR #%d merged: %s", pr.Number, pr.Title),
					URL:       pr.HTMLURL,
					Timestamp: *pr.MergedAt,
				})
			}
		}
	}

	return events
}

func conclusionLabel(conclusion string) string {
	switch conclusion {
	case "success":
		return "passed"
	case "failure":
		return "failed"
	case "cancelled":
		return "cancelled"
	case "skipped":
		return "skipped"
	default:
		return conclusion
	}
}
