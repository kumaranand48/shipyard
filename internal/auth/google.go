package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const stateCookieName = "oauth_state"

// GoogleOAuth handles Google OAuth 2.0 server-side flow.
type GoogleOAuth struct {
	config        *oauth2.Config
	allowedUsers  map[string]bool
	allowedDomain string
	sessionSecret string
	httpClient    *http.Client
}

// NewGoogleOAuth creates a new GoogleOAuth handler.
func NewGoogleOAuth(clientID, clientSecret, redirectURL string, allowedUsers []string, allowedDomain string, sessionSecret string) *GoogleOAuth {
	allowed := make(map[string]bool, len(allowedUsers))
	for _, u := range allowedUsers {
		allowed[strings.ToLower(strings.TrimSpace(u))] = true
	}

	cfg := &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RedirectURL:  redirectURL,
		Scopes: []string{
			"openid",
			"https://www.googleapis.com/auth/userinfo.email",
			"https://www.googleapis.com/auth/userinfo.profile",
		},
		Endpoint: google.Endpoint,
	}

	return &GoogleOAuth{
		config:        cfg,
		allowedUsers:  allowed,
		allowedDomain: strings.ToLower(strings.TrimSpace(allowedDomain)),
		sessionSecret: sessionSecret,
		httpClient:    &http.Client{Timeout: 10 * time.Second},
	}
}

// HandleLogin redirects the user to Google's OAuth consent screen.
func (g *GoogleOAuth) HandleLogin(w http.ResponseWriter, r *http.Request) {
	state, err := generateState()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     stateCookieName,
		Value:    state,
		Path:     "/auth/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode, // must be Lax: callback is a redirect from Google (cross-site GET)
		MaxAge:   300,                  // 5 minutes — enough to complete the OAuth flow
	})

	opts := []oauth2.AuthCodeOption{oauth2.AccessTypeOnline}
	if g.allowedDomain != "" {
		opts = append(opts, oauth2.SetAuthURLParam("hd", g.allowedDomain))
	}
	url := g.config.AuthCodeURL(state, opts...)
	http.Redirect(w, r, url, http.StatusTemporaryRedirect)
}

// HandleCallback handles the OAuth callback from Google.
func (g *GoogleOAuth) HandleCallback(w http.ResponseWriter, r *http.Request) {
	// Validate state matches what we set in the cookie
	stateCookie, err := r.Cookie(stateCookieName)
	if err != nil || stateCookie.Value == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if r.URL.Query().Get("state") != stateCookie.Value {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	// Consume the state cookie immediately
	http.SetCookie(w, &http.Cookie{
		Name:   stateCookieName,
		Value:  "",
		MaxAge: -1,
		Path:   "/auth/",
	})

	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	token, err := g.config.Exchange(ctx, code)
	if err != nil {
		log.Printf("oauth token exchange failed: %v", err)
		http.Error(w, "authentication failed", http.StatusInternalServerError)
		return
	}

	userInfo, err := g.getUserInfo(token.AccessToken)
	if err != nil {
		log.Printf("oauth userinfo fetch failed: %v", err)
		http.Error(w, "authentication failed", http.StatusInternalServerError)
		return
	}

	email := strings.ToLower(userInfo.Email)
	// Gate 1: domain check
	if g.allowedDomain != "" && !strings.HasSuffix(email, "@"+g.allowedDomain) {
		log.Printf("auth: access denied for %s — domain not allowed", userInfo.Email)
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	// Gate 2: user allowlist (only enforced when list is non-empty)
	if len(g.allowedUsers) > 0 && !g.allowedUsers[email] {
		log.Printf("auth: access denied for %s — not in allowed users list", userInfo.Email)
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}

	if err := CreateSession(w, userInfo.Email, userInfo.Name, g.sessionSecret); err != nil {
		log.Printf("session creation failed for %s: %v", userInfo.Email, err)
		http.Error(w, "authentication failed", http.StatusInternalServerError)
		return
	}

	log.Printf("auth: login successful for %s", userInfo.Email)
	http.Redirect(w, r, "/", http.StatusTemporaryRedirect)
}

type googleUserInfo struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}

func (g *GoogleOAuth) getUserInfo(accessToken string) (*googleUserInfo, error) {
	req, err := http.NewRequest("GET", "https://www.googleapis.com/oauth2/v2/userinfo", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := g.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return nil, err
	}

	var info googleUserInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func generateState() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.URLEncoding.EncodeToString(b), nil
}
