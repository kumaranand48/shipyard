package store

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/dotErth/release-orchestrator/internal/config"
	ghclient "github.com/dotErth/release-orchestrator/internal/github"
	"github.com/dotErth/release-orchestrator/internal/models"
)

// Store is a disk-persisted, in-memory historical data store.
type Store struct {
	mu      sync.RWMutex
	dataDir string
	enabled bool // false if dataDir could not be created (local dev fallback)

	// history[repo/stage] = list of release entries (merged PRs), newest first
	history map[string][]models.ReleaseEntry

	// releases[repo] = list of GitHub releases, newest first
	releases map[string][]models.RepoRelease

	// sync tracking
	lastPRNum map[string]int   // "repo/stage" -> highest PR number seen
	lastRelID map[string]int64 // "repo" -> highest release ID seen
}

// New creates and initializes a Store. dataDir is the root cache directory.
// If dataDir is empty or cannot be created, the store runs in memory-only mode.
func New(dataDir string) *Store {
	s := &Store{
		history:   make(map[string][]models.ReleaseEntry),
		releases:  make(map[string][]models.RepoRelease),
		lastPRNum: make(map[string]int),
		lastRelID: make(map[string]int64),
		dataDir:   dataDir,
	}

	if dataDir == "" {
		log.Println("store: no data dir configured — running in memory-only mode")
		return s
	}

	for _, sub := range []string{"releases", "github-releases"} {
		if err := os.MkdirAll(filepath.Join(dataDir, sub), 0755); err != nil {
			log.Printf("store: cannot create %s/%s — running in memory-only mode: %v", dataDir, sub, err)
			return s
		}
	}

	// Also create per-repo subdirs for releases
	s.enabled = true
	return s
}

// Load reads all cached data from disk into memory. Call once at startup.
func (s *Store) Load(repos []config.RepoConfig) {
	if !s.enabled {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	stages := []string{"dev-to-staging", "staging-to-main", "main-to-lts"}

	for _, rc := range repos {
		// Load merged PR history per stage
		for _, stage := range stages {
			key := rc.Name + "/" + stage
			path := filepath.Join(s.dataDir, "releases", rc.Name, stage+".json")
			var entries []models.ReleaseEntry
			if data, err := os.ReadFile(path); err == nil {
				if err := json.Unmarshal(data, &entries); err == nil {
					s.history[key] = entries
					// Track highest PR number
					for _, e := range entries {
						if e.PRNumber > s.lastPRNum[key] {
							s.lastPRNum[key] = e.PRNumber
						}
					}
					log.Printf("store: loaded %d entries for %s", len(entries), key)
				}
			}
		}

		// Load GitHub releases
		path := filepath.Join(s.dataDir, "github-releases", rc.Name+".json")
		var rels []models.RepoRelease
		if data, err := os.ReadFile(path); err == nil {
			if err := json.Unmarshal(data, &rels); err == nil {
				s.releases[rc.Name] = rels
				log.Printf("store: loaded %d GitHub releases for %s", len(rels), rc.Name)
			}
		}
	}
}

// GetHistory returns cached release entries for a repo/stage key.
func (s *Store) GetHistory(repoStageKey string) []models.ReleaseEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entries := s.history[repoStageKey]
	result := make([]models.ReleaseEntry, len(entries))
	copy(result, entries)
	return result
}

// GetReleases returns cached GitHub releases for a repo.
func (s *Store) GetReleases(repoName string) []models.RepoRelease {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rels := s.releases[repoName]
	result := make([]models.RepoRelease, len(rels))
	copy(result, rels)
	return result
}

// Sync fetches incremental data from GitHub and updates the store.
// On cold start (empty store), fetches up to 30 items. Subsequently, fetches only new items.
func (s *Store) Sync(gh *ghclient.Client, org string, repos []config.RepoConfig) {
	type stageMap struct {
		name, source, target string
	}
	stages := []stageMap{
		{"dev-to-staging", "development", "staging"},
		{"staging-to-main", "staging", "main"},
		{"main-to-lts", "main", "lts"},
	}

	var wg sync.WaitGroup
	for _, rc := range repos {
		wg.Add(1)
		go func(rc config.RepoConfig) {
			defer wg.Done()

			// Sync merged PRs per stage
			for _, st := range stages {
				s.syncMergedPRs(gh, org, rc, st.name, st.source, st.target)
			}

			// Sync GitHub releases
			s.syncGitHubReleases(gh, org, rc)
		}(rc)
	}
	wg.Wait()
}

func (s *Store) syncMergedPRs(gh *ghclient.Client, org string, rc config.RepoConfig, stageName, source, target string) {
	key := rc.Name + "/" + stageName

	s.mu.RLock()
	lastPR := s.lastPRNum[key]
	isCold := len(s.history[key]) == 0
	s.mu.RUnlock()

	perPage := 5
	if isCold {
		perPage = 30
	}

	prs, err := gh.GetMergedPRs(org, rc.Name, target, perPage)
	if err != nil {
		log.Printf("store: sync merged PRs %s: %v", key, err)
		return
	}

	var newEntries []models.ReleaseEntry
	for _, pr := range prs {
		if pr.Head.Ref != source {
			continue
		}
		if pr.MergedAt == nil {
			continue
		}
		if pr.Number <= lastPR && !isCold {
			break // already have this and everything older
		}

		entry := models.ReleaseEntry{
			PRNumber: pr.Number,
			PRURL:    pr.HTMLURL,
			Title:    pr.Title,
			MergedAt: *pr.MergedAt,
			MergedBy: pr.User.Login,
			MergeSHA: pr.Head.SHA,
		}

		// Fetch latest workflow run on target as proxy for deploy status
		if run, werr := gh.GetLatestWorkflowRun(org, rc.Name, rc.MonitorWorkflow, target); werr == nil && run != nil {
			entry.WorkflowStatus = run.Conclusion
			if run.Status == "in_progress" || run.Status == "queued" {
				entry.WorkflowStatus = "in_progress"
			}
			entry.WorkflowURL = run.HTMLURL
			if run.Status == "completed" {
				t := run.UpdatedAt
				entry.DeployedAt = &t
			}
		}

		newEntries = append(newEntries, entry)
	}

	if len(newEntries) == 0 {
		return
	}

	s.mu.Lock()
	existing := s.history[key]
	// Prepend new entries (they are newest first from the API)
	merged := append(newEntries, existing...)
	// Deduplicate by PR number
	seen := make(map[int]bool)
	var deduped []models.ReleaseEntry
	for _, e := range merged {
		if !seen[e.PRNumber] {
			seen[e.PRNumber] = true
			deduped = append(deduped, e)
			if e.PRNumber > s.lastPRNum[key] {
				s.lastPRNum[key] = e.PRNumber
			}
		}
	}
	s.history[key] = deduped
	s.mu.Unlock()

	s.flushHistory(rc.Name, stageName, deduped)
	log.Printf("store: synced %d new PR entries for %s", len(newEntries), key)
}

func (s *Store) syncGitHubReleases(gh *ghclient.Client, org string, rc config.RepoConfig) {
	s.mu.RLock()
	isCold := len(s.releases[rc.Name]) == 0
	var lastID int64
	if !isCold && len(s.releases[rc.Name]) > 0 {
		lastID = s.releases[rc.Name][0].ReleaseID
	}
	s.mu.RUnlock()

	perPage := 5
	if isCold {
		perPage = 30
	}

	ghRels, err := gh.GetReleases(org, rc.Name, perPage)
	if err != nil {
		log.Printf("store: sync releases %s: %v", rc.Name, err)
		return
	}

	var newRels []models.RepoRelease
	for _, r := range ghRels {
		if r.Draft || r.Prerelease {
			continue
		}
		if r.ID <= lastID && !isCold {
			break
		}
		newRels = append(newRels, models.RepoRelease{
			ReleaseID:   r.ID,
			TagName:     r.TagName,
			Name:        r.Name,
			Body:        r.Body,
			HTMLURL:     r.HTMLURL,
			PublishedAt: r.PublishedAt,
		})
	}

	if len(newRels) == 0 {
		return
	}

	s.mu.Lock()
	existing := s.releases[rc.Name]
	merged := append(newRels, existing...)
	seen := make(map[int64]bool)
	var deduped []models.RepoRelease
	for _, r := range merged {
		if !seen[r.ReleaseID] {
			seen[r.ReleaseID] = true
			deduped = append(deduped, r)
			if r.ReleaseID > s.lastRelID[rc.Name] {
				s.lastRelID[rc.Name] = r.ReleaseID
			}
		}
	}
	s.releases[rc.Name] = deduped
	s.mu.Unlock()

	s.flushReleases(rc.Name, deduped)
	log.Printf("store: synced %d new releases for %s", len(newRels), rc.Name)
}

func (s *Store) flushHistory(repoName, stageName string, entries []models.ReleaseEntry) {
	if !s.enabled {
		return
	}
	dir := filepath.Join(s.dataDir, "releases", repoName)
	if err := os.MkdirAll(dir, 0755); err != nil {
		log.Printf("store: mkdir %s: %v", dir, err)
		return
	}
	path := filepath.Join(dir, stageName+".json")
	s.writeJSON(path, entries)
}

func (s *Store) flushReleases(repoName string, rels []models.RepoRelease) {
	if !s.enabled {
		return
	}
	path := filepath.Join(s.dataDir, "github-releases", repoName+".json")
	s.writeJSON(path, rels)
}

func (s *Store) writeJSON(path string, v interface{}) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		log.Printf("store: marshal %s: %v", path, err)
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		log.Printf("store: write %s: %v", tmp, err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		log.Printf("store: rename %s: %v", path, err)
	}
}

// StartBackgroundSync runs the sync loop. Call in a goroutine.
func (s *Store) StartBackgroundSync(gh *ghclient.Client, org string, repos []config.RepoConfig) {
	// Initial sync immediately
	log.Println("store: running initial sync...")
	s.Sync(gh, org, repos)
	log.Println("store: initial sync complete")

	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		s.Sync(gh, org, repos)
	}
}

// GetLatestReleasesByBranch returns the latest GitHub release per branch for a repo.
// Uses tag prefix convention: "{branch}-{version}" (e.g., "staging-1.0.16").
func (s *Store) GetLatestReleasesByBranch(repoName string, branches []string) map[string]*models.RepoRelease {
	s.mu.RLock()
	rels := s.releases[repoName]
	s.mu.RUnlock()

	result := make(map[string]*models.RepoRelease)
	for _, branch := range branches {
		prefix := branch + "-"
		for i := range rels {
			r := &rels[i]
			if len(r.TagName) > len(prefix) && r.TagName[:len(prefix)] == prefix {
				result[branch] = r
				break
			}
		}
		// Fallback for lts branch: match semver tags (e.g. v0.5.x) when no lts- prefix exists
		if branch == "lts" && result[branch] == nil {
			for i := range rels {
				r := &rels[i]
				if len(r.TagName) > 0 && r.TagName[0] == 'v' {
					result[branch] = r
					break
				}
			}
		}
	}
	return result
}

// LatestReleasesForAllBranches is a helper for a single repo across standard branches.
func (s *Store) LatestReleasesForAllBranches(repoName string, hasLTS bool) map[string]*models.RepoRelease {
	branches := []string{"development", "staging", "main"}
	if hasLTS {
		branches = append(branches, "lts")
	}
	return s.GetLatestReleasesByBranch(repoName, branches)
}

// GetAllReleases returns all GitHub releases for all repos (for the unified notes view).
func (s *Store) GetAllReleases() map[string][]models.RepoRelease {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make(map[string][]models.RepoRelease, len(s.releases))
	for k, v := range s.releases {
		cp := make([]models.RepoRelease, len(v))
		copy(cp, v)
		result[k] = cp
	}
	return result
}

// fmt is used in error format strings
var _ = fmt.Sprintf
