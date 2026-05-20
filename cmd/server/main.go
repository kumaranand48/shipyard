package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/kumaranand48/shipyard/internal/auth"
	"github.com/kumaranand48/shipyard/internal/config"
	ghclient "github.com/kumaranand48/shipyard/internal/github"
	"github.com/kumaranand48/shipyard/internal/handlers"
	k8sclient "github.com/kumaranand48/shipyard/internal/k8s"
	"github.com/kumaranand48/shipyard/internal/store"
)

func main() {
	cfg := config.LoadAppConfig()

	if cfg.GoogleClientID == "" {
		log.Println("WARNING: GOOGLE_CLIENT_ID not set — OAuth will not work")
	}
	if cfg.GitHubToken == "" {
		log.Println("WARNING: GITHUB_TOKEN not set — GitHub API calls will fail")
	}
	if cfg.SessionSecret == "" {
		log.Fatal("FATAL: SESSION_SECRET is required")
	}

	appHost := os.Getenv("APP_HOST")
	if appHost == "" {
		appHost = "http://localhost:8080"
	}
	redirectURL := appHost + "/auth/callback"

	gh := ghclient.NewClient(cfg.GitHubToken)
	k8s := k8sclient.NewClient()

	cacheDir := os.Getenv("CACHE_DIR")
	if cacheDir == "" {
		cacheDir = "/data/cache"
	}
	st := store.New(cacheDir)
	st.Load(cfg.Repos, cfg.Stages)
	go st.StartBackgroundSync(gh, cfg.Repos, cfg.Stages)

	googleOAuth := auth.NewGoogleOAuth(
		cfg.GoogleClientID,
		cfg.GoogleClientSecret,
		redirectURL,
		cfg.AllowedUsers,
		cfg.AllowedDomain,
		cfg.SessionSecret,
	)
	authHandler := handlers.NewAuthHandler(googleOAuth)
	repoHandler := handlers.NewRepoHandler(gh, k8s, cfg.Repos, cfg.Stages, st, cfg.Ticket)
	hotfixHandler := handlers.NewHotfixHandler(gh, cfg.Repos, cfg.Ticket)
	activityHandler := handlers.NewActivityHandler(gh, cfg.Repos, cfg.Stages)
	historyHandler := handlers.NewHistoryHandler(gh, cfg.Repos, cfg.Stages, st)

	r := chi.NewRouter()

	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)
	r.Use(limitRequestBody(64 * 1024))

	// Health check — unauthenticated, for K8s probes only
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})

	// Auth routes
	r.Get("/auth/google", authHandler.HandleLogin)
	r.Get("/auth/callback", authHandler.HandleCallback)
	r.Post("/auth/logout", authHandler.HandleLogout)

	// Dev-only: bypass OAuth for local testing (only when SESSION_SECRET starts with "local")
	if strings.HasPrefix(cfg.SessionSecret, "local") {
		r.Get("/dev/login", func(w http.ResponseWriter, r *http.Request) {
			auth.CreateSession(w, "dev@localhost", "Local Dev", cfg.SessionSecret)
			http.Redirect(w, r, "/", http.StatusTemporaryRedirect)
		})
		log.Println("DEV MODE: /dev/login endpoint enabled (bypass OAuth)")
	}

	allowedUsers := make(map[string]bool, len(cfg.AllowedUsers))
	for _, u := range cfg.AllowedUsers {
		allowedUsers[strings.ToLower(strings.TrimSpace(u))] = true
	}
	requireAuth := auth.RequireAuth(cfg.SessionSecret, cfg.AllowedDomain, allowedUsers)

	r.Group(func(r chi.Router) {
		r.Use(requireAuth)
		r.Get("/auth/me", authHandler.HandleMe)
	})

	// All API routes require a valid session
	r.Group(func(r chi.Router) {
		r.Use(requireAuth)

		r.Get("/api/repos", repoHandler.HandleListRepos)
		r.Get("/api/repos/{repo}/status", repoHandler.HandleGetRepo)
		r.Post("/api/repos/{repo}/promote", repoHandler.HandlePromote)
		r.Post("/api/repos/{repo}/hotfix", hotfixHandler.HandleHotfix)
		r.Get("/api/repos/{repo}/compare/{base}...{head}", repoHandler.HandleCompare)
		r.Get("/api/repos/{repo}/branches", repoHandler.HandleGetBranches)
		r.Get("/api/activity", activityHandler.HandleActivity)
		r.Get("/api/history", historyHandler.HandleHistory)
		r.Get("/api/releases", historyHandler.HandleAllReleases)
		r.Get("/api/config/stages", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(cfg.Stages)
		})
	})

	staticDir := "./static"
	if _, err := os.Stat(staticDir); os.IsNotExist(err) {
		log.Printf("WARNING: static directory %q not found — frontend will not be served", staticDir)
		r.Get("/*", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "not found", http.StatusNotFound)
		})
	} else {
		fileServer := http.FileServer(http.Dir(staticDir))
		r.Get("/*", spaHandler(staticDir, fileServer))
	}

	addr := ":8080"
	log.Printf("Shipyard starting on %s", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

// limitRequestBody rejects POST/PUT bodies larger than maxBytes.
func limitRequestBody(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
				r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// securityHeaders sets defensive HTTP headers on every response.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Content-Security-Policy",
			"default-src 'self'; "+
				"script-src 'self' 'unsafe-inline'; "+
				"style-src 'self' 'unsafe-inline'; "+
				"img-src 'self' data:; "+
				"connect-src 'self'; "+
				"frame-ancestors 'none'",
		)
		next.ServeHTTP(w, r)
	})
}

// spaHandler serves static files and falls back to index.html for SPA routing.
func spaHandler(staticDir string, fileServer http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		if strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/auth/") {
			http.NotFound(w, r)
			return
		}

		filePath := staticDir + path
		if info, err := os.Stat(filePath); err == nil && !info.IsDir() {
			fileServer.ServeHTTP(w, r)
			return
		}

		indexPath := staticDir + "/index.html"
		if _, err := os.Stat(indexPath); err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		http.ServeFile(w, r, indexPath)
	}
}
