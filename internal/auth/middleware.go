package auth

import (
	"context"
	"encoding/json"
	"net/http"
)

type contextKey string

const userContextKey contextKey = "user"

// UserContext holds authenticated user info stored in request context.
type UserContext struct {
	Email string
	Name  string
}

// RequireAuth returns a middleware that validates the session JWT.
// On failure it returns 401. On success it stores user info in context.
func RequireAuth(sessionSecret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, err := ValidateSession(r, sessionSecret)
			if err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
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
