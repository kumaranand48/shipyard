package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/dotErth/release-orchestrator/internal/config"
	ghclient "github.com/dotErth/release-orchestrator/internal/github"
	"github.com/dotErth/release-orchestrator/internal/models"
)

const activityCacheTTL = 5 * time.Minute

// ActivityHandler handles the activity feed endpoint.
type ActivityHandler struct {
	github     *ghclient.Client
	org        string
	repos      []config.RepoConfig
	cacheMu    sync.RWMutex
	cache      []models.ActivityEvent
	cacheExpiry time.Time
}

// NewActivityHandler creates a new ActivityHandler.
func NewActivityHandler(gh *ghclient.Client, org string, repos []config.RepoConfig) *ActivityHandler {
	return &ActivityHandler{
		github: gh,
		org:    org,
		repos:  repos,
	}
}

// HandleActivity returns the activity feed.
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

	// Refresh
	events := h.fetchEvents()

	h.cacheMu.Lock()
	h.cache = events
	h.cacheExpiry = time.Now().Add(activityCacheTTL)
	h.cacheMu.Unlock()

	return events
}

var releaseBranches = []string{"development", "staging", "main", "lts"}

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

	// Sort chronologically, newest first
	sort.Slice(events, func(i, j int) bool {
		return events[i].Timestamp.After(events[j].Timestamp)
	})

	// Limit to 50 events
	if len(events) > 50 {
		events = events[:50]
	}

	return events
}

func (h *ActivityHandler) fetchRepoEvents(rc config.RepoConfig) []models.ActivityEvent {
	var events []models.ActivityEvent

	// Workflow run events
	runs, err := h.github.ListRecentWorkflowRuns(h.org, rc.Name, rc.MonitorWorkflow, releaseBranches, 5)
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

	// PR events (created and merged)
	for _, branch := range releaseBranches {
		// Open PRs targeting this branch
		prs, err := h.github.GetPRs(h.org, rc.Name, branch, "")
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

		// Merged PRs
		merged, err := h.github.GetMergedPRs(h.org, rc.Name, branch, 5)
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
