package auth

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rs/zerolog"
)

// Handler handles authentication routes
type Handler struct {
	logger      zerolog.Logger
	sessions    *SessionManager
	oidcClients map[string]*OIDCClient // keyed by domain
	graphClient *GraphClient
	siteConfigs map[string]*SiteAuthConfig // keyed by domain
}

// NewHandler creates a new auth handler
func NewHandler(
	logger zerolog.Logger,
	sessions *SessionManager,
	graphClient *GraphClient,
) *Handler {
	return &Handler{
		logger:      logger,
		sessions:    sessions,
		oidcClients: make(map[string]*OIDCClient),
		graphClient: graphClient,
		siteConfigs: make(map[string]*SiteAuthConfig),
	}
}

// RegisterSite registers an OIDC client for a domain
func (h *Handler) RegisterSite(domain string, client *OIDCClient, config *SiteAuthConfig) {
	h.oidcClients[domain] = client
	h.siteConfigs[domain] = config
	h.logger.Info().Str("domain", domain).Msg("registered OIDC client")
}

// GetOIDCClient returns the OIDC client for a domain
func (h *Handler) GetOIDCClient(domain string) *OIDCClient {
	return h.oidcClients[domain]
}

// HandleLogin starts OIDC flow
func (h *Handler) HandleLogin(w http.ResponseWriter, r *http.Request) {
	host := stripPort(r.Host)

	client := h.oidcClients[host]
	if client == nil {
		h.logger.Error().Str("host", host).Msg("no OIDC client for host")
		http.Error(w, "Authentication not configured for this site", http.StatusInternalServerError)
		return
	}

	// Generate state for CSRF protection
	state := generateState()

	// Store return URL in cookie
	returnURL := r.URL.Query().Get("return")
	if returnURL == "" {
		returnURL = "/"
	}

	// Set temporary cookies for callback
	http.SetCookie(w, &http.Cookie{
		Name:     "auth_return",
		Value:    url.QueryEscape(returnURL),
		Path:     "/",
		MaxAge:   300, // 5 minutes
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     "auth_state",
		Value:    state,
		Path:     "/",
		MaxAge:   300,
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})

	// Redirect to OpenCloud login
	authURL := client.AuthURL(state)
	h.logger.Debug().Str("url", authURL).Msg("redirecting to OIDC provider")
	http.Redirect(w, r, authURL, http.StatusFound)
}

// HandleCallback processes OIDC callback
func (h *Handler) HandleCallback(w http.ResponseWriter, r *http.Request) {
	host := stripPort(r.Host)

	client := h.oidcClients[host]
	if client == nil {
		http.Error(w, "Authentication not configured", http.StatusInternalServerError)
		return
	}

	siteConfig := h.siteConfigs[host]

	// Check for error from OIDC provider
	if errParam := r.URL.Query().Get("error"); errParam != "" {
		errDesc := r.URL.Query().Get("error_description")
		h.logger.Error().Str("error", errParam).Str("description", errDesc).Msg("OIDC error")
		http.Error(w, "Authentication failed: "+errParam, http.StatusUnauthorized)
		return
	}

	// Verify state
	stateCookie, err := r.Cookie("auth_state")
	if err != nil || stateCookie.Value != r.URL.Query().Get("state") {
		h.logger.Warn().Msg("OIDC state mismatch")
		http.Error(w, "Invalid state - please try again", http.StatusBadRequest)
		return
	}

	// Exchange code for tokens
	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "Missing authorization code", http.StatusBadRequest)
		return
	}

	token, err := client.Exchange(r.Context(), code)
	if err != nil {
		h.logger.Error().Err(err).Msg("token exchange failed")
		http.Error(w, "Authentication failed", http.StatusUnauthorized)
		return
	}

	// Verify ID token
	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok {
		h.logger.Error().Msg("no ID token in response")
		http.Error(w, "Invalid token response", http.StatusInternalServerError)
		return
	}

	idToken, err := client.VerifyIDToken(r.Context(), rawIDToken)
	if err != nil {
		h.logger.Error().Err(err).Msg("ID token verification failed")
		http.Error(w, "Token verification failed", http.StatusUnauthorized)
		return
	}

	// Parse claims
	claims, err := ParseClaims(idToken)
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to parse claims")
		http.Error(w, "Failed to parse user info", http.StatusInternalServerError)
		return
	}

	// Get groups - first try from claims, then from Graph API
	groups := claims.Groups
	if len(groups) == 0 && siteConfig != nil && len(siteConfig.RequiredGroups) > 0 {
		// Fetch groups from Graph API
		if h.graphClient != nil {
			tokenSource := client.TokenSource(r.Context(), token)
			apiGroups, err := h.graphClient.GetUserGroups(r.Context(), tokenSource)
			if err != nil {
				h.logger.Warn().Err(err).Msg("failed to fetch groups from Graph API")
			} else {
				groups = apiGroups
			}
		}
	}

	// Check group membership BEFORE creating session
	if siteConfig != nil && len(siteConfig.RequiredGroups) > 0 {
		mode := siteConfig.GroupMode
		if mode == "" {
			mode = "any"
		}

		if !CheckMembership(groups, siteConfig.RequiredGroups, mode) {
			h.logger.Info().
				Str("user", claims.Email).
				Strs("userGroups", groups).
				Strs("requiredGroups", siteConfig.RequiredGroups).
				Msg("login denied - not in required group")

			// Clear temp cookies
			clearTempCookies(w)

			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`<!DOCTYPE html>
<html lang="de">
<head>
    <meta charset="UTF-8">
    <title>Zugriff verweigert</title>
    <style>
        body { font-family: system-ui, sans-serif; max-width: 600px; margin: 100px auto; padding: 20px; }
        h1 { color: #c00; }
        .info { background: #f5f5f5; padding: 15px; border-radius: 5px; }
    </style>
</head>
<body>
    <h1>Zugriff verweigert</h1>
    <p>Ihr Konto <strong>` + claims.Email + `</strong> hat nicht die erforderlichen Berechtigungen.</p>
    <div class="info">
        <p><strong>Erforderliche Gruppen:</strong> ` + strings.Join(siteConfig.RequiredGroups, ", ") + `</p>
        <p><strong>Ihre Gruppen:</strong> ` + strings.Join(groups, ", ") + `</p>
    </div>
    <p><a href="/">Zur Startseite</a></p>
</body>
</html>`))
			return
		}
	}

	// Create session
	displayName := claims.Name
	if displayName == "" {
		displayName = claims.PreferredUsername
	}
	if displayName == "" {
		displayName = claims.Email
	}

	sessionData := &SessionData{
		UserID:       idToken.Subject,
		Email:        claims.Email,
		DisplayName:  displayName,
		Groups:       groups,
		AccessToken:  token.AccessToken,
		RefreshToken: token.RefreshToken,
		TokenExpiry:  token.Expiry,
		CreatedAt:    time.Now(),
	}

	if err := h.sessions.Set(w, r, sessionData); err != nil {
		h.logger.Error().Err(err).Msg("failed to create session")
		http.Error(w, "Session error", http.StatusInternalServerError)
		return
	}

	h.logger.Info().
		Str("user", claims.Email).
		Strs("groups", groups).
		Str("host", host).
		Msg("user logged in")

	// Get return URL
	returnURL := "/"
	if cookie, err := r.Cookie("auth_return"); err == nil {
		if decoded, err := url.QueryUnescape(cookie.Value); err == nil && decoded != "" {
			returnURL = decoded
		}
	}

	// Clear temp cookies
	clearTempCookies(w)

	// Redirect to original URL
	http.Redirect(w, r, returnURL, http.StatusFound)
}

// HandleLogout clears session and redirects to home
func (h *Handler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	// Get user for logging before clearing session
	user, _ := h.sessions.Get(r)
	if user != nil {
		h.logger.Info().Str("user", user.Email).Msg("user logged out")
	}

	// Clear session
	h.sessions.Clear(w, r)

	// Redirect to home
	http.Redirect(w, r, "/", http.StatusFound)
}

// HandleUserInfo returns current user info (for debugging/API)
func (h *Handler) HandleUserInfo(w http.ResponseWriter, r *http.Request) {
	user, err := h.sessions.Get(r)
	if err != nil || user == nil {
		http.Error(w, `{"error": "not authenticated"}`, http.StatusUnauthorized)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{
  "user_id": "` + user.UserID + `",
  "email": "` + user.Email + `",
  "display_name": "` + user.DisplayName + `",
  "groups": ["` + strings.Join(user.Groups, `", "`) + `"],
  "created_at": "` + user.CreatedAt.Format(time.RFC3339) + `"
}`))
}

// Helper functions

func generateState() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)
}

func stripPort(host string) string {
	if i := strings.Index(host, ":"); i != -1 {
		return host[:i]
	}
	return host
}

func clearTempCookies(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:   "auth_return",
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})
	http.SetCookie(w, &http.Cookie{
		Name:   "auth_state",
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})
}
