package config

import "os"

// RepoConfig holds configuration for a single repository.
type RepoConfig struct {
	Name            string
	Label           string
	GitHubPath      string
	MonitorWorkflow string
	Namespaces      map[string]string
	EnvironmentURLs map[string]string
}

// AppConfig holds global application configuration.
type AppConfig struct {
	GoogleClientID     string
	GoogleClientSecret string
	AllowedUsers       []string
	AllowedDomain      string
	SessionSecret      string
	GitHubToken        string
	GitHubOrg          string
	Repos              []RepoConfig
}

// Repos returns the list of all repository configurations.
func Repos() []RepoConfig {
	return []RepoConfig{
		{
			Name:            "ai-3d-sandbox",
			Label:           "Stem Studio",
			GitHubPath:      "dotErth/ai-3d-sandbox",
			MonitorWorkflow: "pipeline.yml",
			// Only develop-cluster namespaces — no K8s access to main/lts (different cluster)
			Namespaces: map[string]string{
				"development": "dotearth-shadoweditor",
				"staging":     "dotearth-shadoweditor-qa",
			},
			EnvironmentURLs: map[string]string{
				"development": "https://develop.erth.ai",
				"staging":     "https://staging.erth.ai",
				"main":        "https://next.erth.ai",
				"lts":         "https://erth.ai",
			},
		},
		{
			Name:            "ai-3d-sandbox-mp-server",
			Label:           "Multiplayer",
			GitHubPath:      "dotErth/ai-3d-sandbox-mp-server",
			MonitorWorkflow: "pipeline.yml",
			Namespaces: map[string]string{
				"development": "dotearth-shadoweditor",
				"staging":     "dotearth-shadoweditor-qa",
			},
			EnvironmentURLs: map[string]string{
				"development": "https://multiplayer.develop.erth.ai",
				"staging":     "https://multiplayer.staging.erth.ai",
				"main":        "https://multiplayer.next.erth.ai",
				"lts":         "https://multiplayer.erth.ai",
			},
		},
		{
			Name:            "ai-3d-sandbox-copilot",
			Label:           "Copilot",
			GitHubPath:      "dotErth/ai-3d-sandbox-copilot",
			MonitorWorkflow: "deploy.yml",
			Namespaces: map[string]string{
				"development": "dotearth-shadoweditor",
				"staging":     "dotearth-shadoweditor-qa",
			},
			EnvironmentURLs: map[string]string{
				"development": "https://copilot.api.develop.erth.ai",
				"staging":     "https://copilot.api.staging.erth.ai",
				"main":        "https://copilot.api.next.erth.ai",
				"lts":         "https://copilot.api.erth.ai",
			},
		},
		{
			Name:            "stemstudio-growafarm",
			Label:           "Garden Party",
			GitHubPath:      "dotErth/stemstudio-growafarm",
			MonitorWorkflow: "pipeline.yml",
			Namespaces: map[string]string{
				"development": "dotearth-shadoweditor",
				"staging":     "dotearth-shadoweditor-qa",
			},
			EnvironmentURLs: map[string]string{
				"development": "https://gardenparty.api.develop.erth.ai",
				"staging":     "https://gardenparty.api.staging.erth.ai",
				"main":        "https://gardenparty.api.next.erth.ai",
				"lts":         "https://gardenparty.api.erth.ai",
			},
		},
	}
}

// GetRepoByName returns a RepoConfig by its short name.
func GetRepoByName(name string) (*RepoConfig, bool) {
	for _, r := range Repos() {
		if r.Name == name {
			return &r, true
		}
	}
	return nil, false
}

// LoadAppConfig loads the application config from environment variables.
func LoadAppConfig() *AppConfig {
	allowedUsers := splitCSV(os.Getenv("ALLOWED_USERS"))
	return &AppConfig{
		GoogleClientID:     os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
		AllowedUsers:       allowedUsers,
		AllowedDomain:      getEnvOrDefault("ALLOWED_DOMAIN", "dotearth.io"),
		SessionSecret:      os.Getenv("SESSION_SECRET"),
		GitHubToken:        os.Getenv("GITHUB_TOKEN"),
		GitHubOrg:          getEnvOrDefault("GITHUB_ORG", "dotErth"),
		Repos:              Repos(),
	}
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

func getEnvOrDefault(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}
