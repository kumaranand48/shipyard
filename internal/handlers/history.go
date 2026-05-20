package handlers

import (
	"encoding/json"
	"net/http"
	"sort"

	"github.com/kumaranand48/shipyard/internal/config"
	ghclient "github.com/kumaranand48/shipyard/internal/github"
	"github.com/kumaranand48/shipyard/internal/models"
	"github.com/kumaranand48/shipyard/internal/store"
)

type HistoryHandler struct {
	github *ghclient.Client
	repos  []config.RepoConfig
	stages []config.StageConfig
	store  *store.Store
}

func NewHistoryHandler(gh *ghclient.Client, repos []config.RepoConfig, stages []config.StageConfig, st *store.Store) *HistoryHandler {
	return &HistoryHandler{github: gh, repos: repos, stages: stages, store: st}
}

func (h *HistoryHandler) HandleHistory(w http.ResponseWriter, r *http.Request) {
	results := make([]models.RepoHistory, 0, len(h.repos))

	for _, rc := range h.repos {
		rh := models.RepoHistory{
			Name:  rc.Name,
			Label: rc.Label,
		}

		for _, s := range h.stages {
			key := rc.Name + "/" + s.Name
			entries := h.store.GetHistory(key)
			sort.Slice(entries, func(i, j int) bool {
				return entries[i].MergedAt.After(entries[j].MergedAt)
			})
			rh.Stages = append(rh.Stages, models.StageHistory{
				Stage:    s.Name,
				Source:   s.Source,
				Target:   s.Target,
				Releases: entries,
			})
		}

		results = append(results, rh)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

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
