package config

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// StageConfig defines a single promotion stage.
type StageConfig struct {
	Name   string `json:"name" yaml:"name"`     // e.g. "dev-to-staging"
	Source string `json:"source" yaml:"source"` // e.g. "development"
	Target string `json:"target" yaml:"target"` // e.g. "staging"
}

// RepoConfig holds configuration for a single repository.
type RepoConfig struct {
	Name            string            `json:"name" yaml:"name"`
	Label           string            `json:"label" yaml:"label"`
	GitHubPath      string            `json:"github_path" yaml:"github_path"` // "owner/repo"
	MonitorWorkflow string            `json:"monitor_workflow" yaml:"monitor_workflow"`
	Namespaces      map[string]string `json:"namespaces,omitempty" yaml:"namespaces,omitempty"`
	EnvironmentURLs map[string]string `json:"environment_urls,omitempty" yaml:"environment_urls,omitempty"`
}

// Owner returns the GitHub owner from the GitHubPath (e.g. "kumaranand48" from "kumaranand48/my-repo").
func (r RepoConfig) Owner() string {
	parts := strings.SplitN(r.GitHubPath, "/", 2)
	if len(parts) < 2 {
		return ""
	}
	return parts[0]
}

// Repo returns the GitHub repo name from the GitHubPath (e.g. "my-repo" from "kumaranand48/my-repo").
func (r RepoConfig) Repo() string {
	parts := strings.SplitN(r.GitHubPath, "/", 2)
	if len(parts) < 2 {
		return r.GitHubPath
	}
	return parts[1]
}

// TicketConfig holds configuration for ticket extraction from commit messages.
type TicketConfig struct {
	Pattern     string `json:"pattern" yaml:"pattern"`
	URLTemplate string `json:"url_template" yaml:"url_template"`
}

// AppConfig holds global application configuration.
type AppConfig struct {
	GoogleClientID     string
	GoogleClientSecret string
	AllowedUsers       []string
	AllowedDomain      string
	SessionSecret      string
	GitHubToken        string
	Repos              []RepoConfig
	Stages             []StageConfig
	Ticket             TicketConfig
}

// reposFile is the structure of the repos configuration file.
type reposFile struct {
	Repos  []RepoConfig  `json:"repos" yaml:"repos"`
	Stages []StageConfig `json:"stages,omitempty" yaml:"stages,omitempty"`
	Ticket *TicketConfig `json:"ticket,omitempty" yaml:"ticket,omitempty"`
}

// DefaultStages returns the default promotion stages if none are configured.
func DefaultStages() []StageConfig {
	return []StageConfig{
		{Name: "dev-to-staging", Source: "development", Target: "staging"},
		{Name: "staging-to-main", Source: "staging", Target: "main"},
		{Name: "main-to-lts", Source: "main", Target: "lts"},
	}
}

// LoadReposFromFile loads repository configurations from a JSON or YAML file.
func LoadReposFromFile(path string) ([]RepoConfig, []StageConfig, *TicketConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("reading repos config %s: %w", path, err)
	}

	var rf reposFile

	if strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".yml") {
		if err := yaml.Unmarshal(data, &rf); err != nil {
			return nil, nil, nil, fmt.Errorf("parsing YAML config %s: %w", path, err)
		}
	} else {
		if err := json.Unmarshal(data, &rf); err != nil {
			return nil, nil, nil, fmt.Errorf("parsing JSON config %s: %w", path, err)
		}
	}

	if len(rf.Repos) == 0 {
		return nil, nil, nil, fmt.Errorf("no repos defined in %s", path)
	}

	stages := rf.Stages
	if len(stages) == 0 {
		stages = DefaultStages()
	}

	return rf.Repos, stages, rf.Ticket, nil
}

// GetRepoByName returns a RepoConfig by its short name from the given list.
func GetRepoByName(repos []RepoConfig, name string) (*RepoConfig, bool) {
	for _, r := range repos {
		if r.Name == name {
			return &r, true
		}
	}
	return nil, false
}

// LoadAppConfig loads the application config from environment variables.
func LoadAppConfig() *AppConfig {
	allowedUsers := splitCSV(os.Getenv("ALLOWED_USERS"))

	cfg := &AppConfig{
		GoogleClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
		AllowedUsers:       allowedUsers,
		AllowedDomain:      os.Getenv("ALLOWED_DOMAIN"),
		SessionSecret:      os.Getenv("SESSION_SECRET"),
		GitHubToken:        os.Getenv("GITHUB_TOKEN"),
	}

	// Load repos from config file
	reposPath := os.Getenv("REPOS_CONFIG")
	if reposPath == "" {
		reposPath = "/etc/shipyard/repos.yaml"
	}
	repos, stages, ticket, err := LoadReposFromFile(reposPath)
	if err != nil {
		log.Fatalf("FATAL: failed to load repos config: %v", err)
	}
	cfg.Repos = repos
	cfg.Stages = stages
	if ticket != nil {
		cfg.Ticket = *ticket
	}

	return cfg
}

func splitCSV(s string) []string {
	if s == "" {
		return []string{}
	}
	var result []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ',' {
			val := trimSpace(s[start:i])
			if val != "" {
				result = append(result, val)
			}
			start = i + 1
		}
	}
	val := trimSpace(s[start:])
	if val != "" {
		result = append(result, val)
	}
	return result
}

func trimSpace(s string) string {
	start := 0
	end := len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	return s[start:end]
}
