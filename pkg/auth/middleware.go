package auth

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/rs/zerolog"
)

type contextKey string

// UserContextKey is the context key for authenticated user data
const UserContextKey contextKey = "auth_user"

// SiteAuthConfig holds per-site authentication configuration
type SiteAuthConfig struct {
	// Is authentication required for this site?
	Required bool

	// Required groups (empty = any authenticated user)
	RequiredGroups []string

	// Group check mode: "any" (OR) or "all" (AND)
	GroupMode string

	// Paths that are always public (glob patterns)
	PublicPaths []string
}

// Middleware provides auth middleware
type Middleware struct {
	logger   zerolog.Logger
	sessions *SessionManager
}

// NewMiddleware creates a new auth middleware
func NewMiddleware(logger zerolog.Logger, sessions *SessionManager) *Middleware {
	return &Middleware{
		logger:   logger,
		sessions: sessions,
	}
}

// RequireAuth returns middleware that enforces authentication based on site config
func (m *Middleware) RequireAuth(config *SiteAuthConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Site needs no auth
			if config == nil || !config.Required {
				next.ServeHTTP(w, r)
				return
			}

			// Path is public
			if isPublicPath(r.URL.Path, config.PublicPaths) {
				next.ServeHTTP(w, r)
				return
			}

			// Check session
			session, err := m.sessions.Get(r)
			if err != nil {
				m.logger.Debug().Err(err).Msg("session error")
			}

			if session == nil {
				// No session -> redirect to login
				returnURL := r.URL.RequestURI()
				http.Redirect(w, r, "/_auth/login?return="+returnURL, http.StatusFound)
				return
			}

			// Check group membership
			if len(config.RequiredGroups) > 0 {
				mode := config.GroupMode
				if mode == "" {
					mode = "any"
				}

				if !CheckMembership(session.Groups, config.RequiredGroups, mode) {
					m.logger.Info().
						Str("user", session.Email).
						Strs("userGroups", session.Groups).
						Strs("requiredGroups", config.RequiredGroups).
						Str("mode", mode).
						Msg("access denied - not in required group")

					m.handleForbidden(w, r, session, config)
					return
				}
			}

			// Refresh sliding session
			m.sessions.Touch(w, r)

			// Add user to context
			ctx := context.WithValue(r.Context(), UserContextKey, session)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// handleForbidden renders the forbidden page
func (m *Middleware) handleForbidden(w http.ResponseWriter, r *http.Request, user *SessionData, config *SiteAuthConfig) {
	w.WriteHeader(http.StatusForbidden)

	groupList := strings.Join(config.RequiredGroups, ", ")
	modeText := "einer der Gruppen"
	if config.GroupMode == "all" {
		modeText = "allen Gruppen"
	}

	w.Write([]byte(`<!DOCTYPE html>
<html lang="de">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Zugriff verweigert</title>
    <style>
        body { font-family: system-ui, sans-serif; max-width: 600px; margin: 100px auto; padding: 20px; }
        h1 { color: #c00; }
        .info { background: #f5f5f5; padding: 15px; border-radius: 5px; margin: 20px 0; }
        a { color: #0066cc; }
    </style>
</head>
<body>
    <h1>Zugriff verweigert</h1>
    <p>Sie sind angemeldet als <strong>` + user.Email + `</strong>, haben aber nicht die erforderlichen Berechtigungen.</p>
    <div class="info">
        <p><strong>Erforderlich:</strong> Mitgliedschaft in ` + modeText + `: ` + groupList + `</p>
        <p><strong>Ihre Gruppen:</strong> ` + strings.Join(user.Groups, ", ") + `</p>
    </div>
    <p>
        <a href="/_auth/logout">Mit anderem Konto anmelden</a> |
        <a href="/">Zur Startseite</a>
    </p>
</body>
</html>`))
}

// isPublicPath checks if the path matches any public path pattern
func isPublicPath(path string, patterns []string) bool {
	for _, pattern := range patterns {
		// Exact match
		if pattern == path {
			return true
		}

		// Glob match
		if matched, _ := filepath.Match(pattern, path); matched {
			return true
		}

		// Handle /path/* patterns for prefix matching
		if strings.HasSuffix(pattern, "/*") {
			prefix := strings.TrimSuffix(pattern, "/*")
			if path == prefix || strings.HasPrefix(path, prefix+"/") {
				return true
			}
		}
	}
	return false
}

// GetUser extracts user from request context
func GetUser(r *http.Request) *SessionData {
	user, _ := r.Context().Value(UserContextKey).(*SessionData)
	return user
}

// GetUserFromContext extracts user from context
func GetUserFromContext(ctx context.Context) *SessionData {
	user, _ := ctx.Value(UserContextKey).(*SessionData)
	return user
}
