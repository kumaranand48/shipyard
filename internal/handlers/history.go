package handlers

import (
	"encoding/json"
	"net/http"
	"sort"

	"github.com/dotErth/release-orchestrator/internal/config"
	ghclient "github.com/dotErth/release-orchestrator/internal/github"
	"github.com/dotErth/release-orchestrator/internal/models"
	"github.com/dotErth/release-orchestrator/internal/store"
)

type HistoryHandler struct {
	github *ghclient.Client
	org    string
	repos  []config.RepoConfig
	store  *store.Store
}

func NewHistoryHandler(gh *ghclient.Client, org string, repos []config.RepoConfig, st *store.Store) *HistoryHandler {
	return &HistoryHandler{github: gh, org: org, repos: repos, store: st}
}

func (h *HistoryHandler) HandleHistory(w http.ResponseWriter, r *http.Request) {
	results := make([]models.RepoHistory, 0, len(h.repos))

	for _, rc := range h.repos {
		rh := models.RepoHistory{
			Name:  rc.Name,
			Label: rc.Label,
		}

		stages := []struct{ name, source, target string }{
			{"dev-to-staging", "development", "staging"},
			{"staging-to-main", "staging", "main"},
			{"main-to-lts", "main", "lts"},
		}

		for _, s := range stages {
			key := rc.Name + "/" + s.name
			entries := h.store.GetHistory(key)
			// Sort newest first
			sort.Slice(entries, func(i, j int) bool {
				return entries[i].MergedAt.After(entries[j].MergedAt)
			})
			rh.Stages = append(rh.Stages, models.StageHistory{
				Stage:    s.name,
				Source:   s.source,
				Target:   s.target,
				Releases: entries,
			})
		}

		results = append(results, rh)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

// HandleAllReleases returns all GitHub releases across all repos for the unified notes view.
func (h *HistoryHandler) HandleAllReleases(w http.ResponseWriter, r *http.Request) {
	allReleases := h.store.GetAllReleases()

	type repoReleases struct {
		Name     string               `json:"name"`
		Label    string               `json:"label"`
		Releases []models.RepoRelease `json:"releases"`
	}

	results := make([]repoReleases, 0, len(h.repos))
	for _, rc := range h.repos {
		rels := allReleases[rc.Name]
		if rels == nil {
			rels = []models.RepoRelease{}
		}
		results = append(results, repoReleases{
			Name:     rc.Name,
			Label:    rc.Label,
			Releases: rels,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}
