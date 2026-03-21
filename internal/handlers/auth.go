package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/dotErth/release-orchestrator/internal/auth"
	"github.com/dotErth/release-orchestrator/internal/models"
)

// AuthHandler handles all authentication-related routes.
type AuthHandler struct {
	google *auth.GoogleOAuth
}

// NewAuthHandler creates a new AuthHandler.
func NewAuthHandler(google *auth.GoogleOAuth) *AuthHandler {
	return &AuthHandler{google: google}
}

// HandleLogin redirects to Google's OAuth consent screen.
func (h *AuthHandler) HandleLogin(w http.ResponseWriter, r *http.Request) {
	h.google.HandleLogin(w, r)
}

// HandleCallback processes the Google OAuth callback.
func (h *AuthHandler) HandleCallback(w http.ResponseWriter, r *http.Request) {
	h.google.HandleCallback(w, r)
}

// HandleMe returns the current user's info.
func (h *AuthHandler) HandleMe(w http.ResponseWriter, r *http.Request) {
	user := auth.GetUser(r)
	if user == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(models.ErrorResponse{Error: "not authenticated"})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(models.UserInfo{
		Email: user.Email,
		Name:  user.Name,
	})
}

// HandleLogout clears the session cookie.
func (h *AuthHandler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	auth.ClearSession(w)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "logged out"})
}
