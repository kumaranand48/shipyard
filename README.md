# Shipyard

A release management dashboard for teams that promote code through branch-based environments.

## The Problem

When you have multiple repositories following a branch promotion model, managing releases becomes tedious:

- You manually create PRs between branches and forget which repos are behind
- You can't see at a glance which environment is deployed, healthy, or stuck
- Release notes are scattered across GitHub releases with no unified view
- Ticket references in commits are lost in the PR noise
- Hotfixes bypass the normal flow and nobody tracks them

## What Shipyard Does

Shipyard gives you a single dashboard for all your repositories. Everything is config-driven — repositories, promotion stages, branches, and ticket patterns are all defined in a single YAML file.

## Screenshots

![Dashboard — promotion pipeline view](docs/dashboard.png)

![Release History — merged PRs per stage](docs/release-history.png)

![Activity Feed — recent PR and workflow events](docs/activity-feed.png)

**Key features:**
- **Config-driven** — repos, stages, branches, and ticket patterns all defined in YAML
- **One-click promotions** — creates PRs with commit diffs and ticket references
- **Pipeline visibility** — GitHub Actions workflow health per branch with job-level detail
- **Kubernetes health** — pod status per environment (when running in-cluster)
- **Hotfix PRs** — from any branch to any release branch
- **Activity feed** — recent PR and workflow events across all repos
- **Release history** — merged PRs per stage with deploy status
- **Unified release notes** — GitHub releases across all repos
- **Drift warnings** — alerts when branches fall too far behind
- **Auto-refresh** — 10s during active builds, 30s otherwise
- **Google OAuth** — with domain/email allowlisting (or open access)
- **Configurable ticket extraction** — works with JIRA, Linear, GitHub Issues, etc.

## Quick Start

### 1. Create your repos config

```yaml
# repos.yaml
stages:
  - name: dev-to-staging
    source: development
    target: staging
  - name: staging-to-main
    source: staging
    target: main

ticket:
  pattern: "PROJ-\\d+"
  url_template: "https://linear.app/myteam/issue/{ticket}"

repos:
  - name: my-frontend
    label: Frontend App
    github_path: my-org/my-frontend
    monitor_workflow: pipeline.yml
    namespaces:
      development: my-app-dev
      staging: my-app-staging
    environment_urls:
      development: https://dev.example.com
      staging: https://staging.example.com
      main: https://app.example.com

  - name: my-api
    label: API Service
    github_path: my-org/my-api
    monitor_workflow: ci.yml
```

### 2. Set up Google OAuth

Create OAuth credentials at [Google Cloud Console](https://console.cloud.google.com/apis/credentials):
- Application type: Web application
- Authorized redirect URI: `http://localhost:8080/auth/callback` (or your production URL)

### 3. Run locally

```bash
export GITHUB_TOKEN=ghp_your_token
export GOOGLE_CLIENT_ID=your-client-id.apps.googleusercontent.com
export GOOGLE_CLIENT_SECRET=your-secret
export SESSION_SECRET=local-dev-secret  # prefix with "local" to enable /dev/login bypass
export REPOS_CONFIG=./repos.yaml
export CACHE_DIR=./data/cache

# Build frontend
cd frontend && npm install && npm run build && cd ..
cp -r frontend/dist/* static/

# Run
go run ./cmd/server
```

Open `http://localhost:8080`. For local development without Google OAuth, visit `http://localhost:8080/dev/login` (available when `SESSION_SECRET` starts with `local`).

### 4. Deploy to Kubernetes

```bash
docker build -t your-registry/shipyard:latest .
docker push your-registry/shipyard:latest
```

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: shipyard-repos
  namespace: devops
data:
  repos.yaml: |
    stages:
      - name: dev-to-staging
        source: development
        target: staging
      - name: staging-to-main
        source: staging
        target: main
    ticket:
      pattern: "PROJ-\\d+"
      url_template: "https://linear.app/myteam/issue/{ticket}"
    repos:
      - name: my-app
        label: My App
        github_path: my-org/my-app
        monitor_workflow: pipeline.yml
        namespaces:
          development: my-app-dev
          staging: my-app-staging
        environment_urls:
          development: https://dev.example.com
          staging: https://staging.example.com
          main: https://app.example.com
---
apiVersion: v1
kind: Secret
metadata:
  name: shipyard-secrets
  namespace: devops
type: Opaque
stringData:
  GITHUB_TOKEN: ghp_your_token
  GOOGLE_CLIENT_ID: your-client-id.apps.googleusercontent.com
  GOOGLE_CLIENT_SECRET: your-secret
  SESSION_SECRET: your-random-secret
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: shipyard
  namespace: devops
spec:
  replicas: 1
  selector:
    matchLabels:
      app: shipyard
  template:
    metadata:
      labels:
        app: shipyard
    spec:
      containers:
        - name: shipyard
          image: your-registry/shipyard:latest
          ports:
            - containerPort: 8080
          env:
            - name: APP_HOST
              value: "https://shipyard.your-company.com"
            - name: REPOS_CONFIG
              value: "/etc/shipyard/repos.yaml"
            - name: ALLOWED_DOMAIN
              value: "your-company.com"
            - name: GITHUB_TOKEN
              valueFrom:
                secretKeyRef:
                  name: shipyard-secrets
                  key: GITHUB_TOKEN
            - name: GOOGLE_CLIENT_ID
              valueFrom:
                secretKeyRef:
                  name: shipyard-secrets
                  key: GOOGLE_CLIENT_ID
            - name: GOOGLE_CLIENT_SECRET
              valueFrom:
                secretKeyRef:
                  name: shipyard-secrets
                  key: GOOGLE_CLIENT_SECRET
            - name: SESSION_SECRET
              valueFrom:
                secretKeyRef:
                  name: shipyard-secrets
                  key: SESSION_SECRET
          volumeMounts:
            - name: repos-config
              mountPath: /etc/shipyard
              readOnly: true
            - name: cache
              mountPath: /data/cache
          livenessProbe:
            httpGet:
              path: /health
              port: 8080
            initialDelaySeconds: 5
          readinessProbe:
            httpGet:
              path: /health
              port: 8080
      volumes:
        - name: repos-config
          configMap:
            name: shipyard-repos
        - name: cache
          emptyDir: {}
```

## Configuration

### Environment Variables

| Variable | Description | Required |
|----------|-------------|----------|
| `GITHUB_TOKEN` | GitHub personal access token with `repo` scope | Yes |
| `GOOGLE_CLIENT_ID` | Google OAuth client ID | Yes |
| `GOOGLE_CLIENT_SECRET` | Google OAuth client secret | Yes |
| `SESSION_SECRET` | Random secret for JWT session signing (prefix with `local` for dev login bypass) | Yes |
| `ALLOWED_DOMAIN` | Google Workspace domain to restrict login (e.g. `your-company.com`) | No |
| `ALLOWED_USERS` | Comma-separated email allowlist (e.g. `alice@example.com,bob@example.com`) | No |
| `APP_HOST` | Public URL of the app (e.g. `https://shipyard.example.com`) | No (defaults to `http://localhost:8080`) |
| `REPOS_CONFIG` | Path to repos YAML config file | No (defaults to `/etc/shipyard/repos.yaml`) |
| `CACHE_DIR` | Directory for persistent release history cache | No (defaults to `/data/cache`) |

> **Note:** When both `ALLOWED_DOMAIN` and `ALLOWED_USERS` are empty, any Google-authenticated user can access the dashboard.

### Repos Config File

The `repos.yaml` file defines everything Shipyard manages.

**Stages** define your promotion pipeline:

| Field | Description |
|-------|-------------|
| `stages[].name` | Stage identifier (e.g. `dev-to-staging`) |
| `stages[].source` | Source branch name |
| `stages[].target` | Target branch name |

If no stages are configured, defaults to: `development → staging → main → lts`.

**Repositories:**

| Field | Description |
|-------|-------------|
| `repos[].name` | Short identifier used in API URLs |
| `repos[].label` | Display name in the UI |
| `repos[].github_path` | `owner/repo` on GitHub (e.g. `my-org/my-app`) |
| `repos[].monitor_workflow` | GitHub Actions workflow filename to track (e.g. `pipeline.yml`) |
| `repos[].namespaces` | Map of branch → Kubernetes namespace for pod health |
| `repos[].environment_urls` | Map of branch → environment URL for quick links |

**Ticket extraction (optional):**

| Field | Description |
|-------|-------------|
| `ticket.pattern` | Regex to extract ticket IDs from commit messages |
| `ticket.url_template` | URL template with `{ticket}` placeholder |

This works with any ticket system. Examples:
- JIRA: `pattern: "PROJ-\\d+"`, `url_template: "https://jira.example.com/browse/{ticket}"`
- Linear: `pattern: "ENG-\\d+"`, `url_template: "https://linear.app/team/issue/{ticket}"`
- GitHub Issues: `pattern: "#\\d+"`, `url_template: "https://github.com/org/repo/issues/{ticket}"`

## API Endpoints

| Method | Path | Description |
|--------|------|-------------|
| GET | `/health` | Liveness/readiness probe |
| GET | `/auth/google` | Google OAuth login |
| GET | `/auth/me` | Current user info |
| GET | `/api/repos` | List all repos with full status |
| GET | `/api/repos/{repo}/status` | Single repo status |
| POST | `/api/repos/{repo}/promote` | Create promotion PR |
| POST | `/api/repos/{repo}/hotfix` | Create hotfix PR |
| GET | `/api/repos/{repo}/compare/{base}...{head}` | Branch comparison with commit diff |
| GET | `/api/repos/{repo}/branches` | List repo branches |
| GET | `/api/activity` | Activity feed (PRs + workflows) |
| GET | `/api/history` | Release history per stage |
| GET | `/api/releases` | GitHub releases (unified view) |
| GET | `/api/config/stages` | Configured promotion stages |

## Building

```bash
# Frontend
cd frontend && npm install && npm run build && cd ..

# Backend
go build -o shipyard ./cmd/server

# Docker
docker build -t shipyard:latest .
```

## Architecture

```
cmd/server/main.go          → HTTP server, routing, middleware
internal/
  config/                   → YAML config loading, repo/stage definitions
  auth/                     → Google OAuth, JWT sessions, middleware
  github/                   → GitHub REST API client
  handlers/                 → HTTP handlers (repos, promote, hotfix, activity, history)
  k8s/                      → Kubernetes client for pod health
  store/                    → Disk-persisted release history cache
  models/                   → Shared data types
frontend/                   → React + Vite + Tailwind CSS
```

## License

Apache 2.0
