package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

type contextKey string

const userContextKey contextKey = "user"

// UserContext holds authenticated user info stored in request context.
type UserContext struct {
	Email string
	Name  string
}

// RequireAuth returns a middleware that validates the session JWT and enforces
// domain/user allowlist on every request — not just at login time.
func RequireAuth(sessionSecret, allowedDomain string, allowedUsers map[string]bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, err := ValidateSession(r, sessionSecret)
			if err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
				return
			}

			email := strings.ToLower(claims.Email)
			// Gate 1: domain check
			if allowedDomain != "" && !strings.HasSuffix(email, "@"+allowedDomain) {
				ClearSession(w)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{"error": "forbidden"})
				return
			}
			// Gate 2: user allowlist (only enforced when list is non-empty)
			if len(allowedUsers) > 0 && !allowedUsers[email] {
				ClearSession(w)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{"error": "forbidden"})
				return
			}

			ctx := context.WithValue(r.Context(), userContextKey, &UserContext{
				Email: claims.Email,
				Name:  claims.Name,
			})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// GetUser retrieves the UserContext from the request context.
// Returns nil if not present.
func GetUser(r *http.Request) *UserContext {
	user, _ := r.Context().Value(userContextKey).(*UserContext)
	return user
}
