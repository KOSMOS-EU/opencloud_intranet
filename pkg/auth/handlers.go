package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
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
	stateKey    []byte                     // for encrypting state
}

// stateData holds the data we encrypt into the OIDC state parameter
type stateData struct {
	Nonce     string `json:"n"`
	ReturnURL string `json:"r"`
	Timestamp int64  `json:"t"`
}

// NewHandler creates a new auth handler
func NewHandler(
	logger zerolog.Logger,
	sessions *SessionManager,
	graphClient *GraphClient,
	sessionSecret string,
) *Handler {
	// Derive state encryption key from session secret
	hash := sha256.Sum256([]byte(sessionSecret + "-state-key"))

	return &Handler{
		logger:      logger,
		sessions:    sessions,
		oidcClients: make(map[string]*OIDCClient),
		graphClient: graphClient,
		siteConfigs: make(map[string]*SiteAuthConfig),
		stateKey:    hash[:],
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

	// Get return URL
	returnURL := r.URL.Query().Get("return")
	if returnURL == "" {
		returnURL = "/"
	}

	// Create encrypted state containing nonce and return URL
	// This avoids relying on cookies which may be blocked
	state, err := h.encryptState(&stateData{
		Nonce:     generateNonce(),
		ReturnURL: returnURL,
		Timestamp: time.Now().Unix(),
	})
	if err != nil {
		h.logger.Error().Err(err).Msg("failed to encrypt state")
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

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

	// Decrypt and verify state (contains nonce + return URL)
	urlState := r.URL.Query().Get("state")
	stateInfo, err := h.decryptState(urlState)
	if err != nil {
		h.logger.Warn().Err(err).Msg("failed to decrypt OIDC state")
		http.Error(w, "Invalid state - please try again", http.StatusBadRequest)
		return
	}

	// Check state is not too old (5 minutes)
	if time.Now().Unix()-stateInfo.Timestamp > 300 {
		h.logger.Warn().Int64("timestamp", stateInfo.Timestamp).Msg("OIDC state expired")
		http.Error(w, "Login expired - please try again", http.StatusBadRequest)
		return
	}

	// Exchange code for tokens
	code := r.URL.Query().Get("code")
	if code == "" {
		noCacheHeaders(w)
		http.Error(w, "Missing authorization code", http.StatusBadRequest)
		return
	}

	token, err := client.Exchange(r.Context(), code)
	if err != nil {
		h.logger.Error().Err(err).Msg("token exchange failed")
		noCacheHeaders(w)
		// Show user-friendly error page for token exchange failures
		// (usually happens when reloading the callback URL)
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`<!DOCTYPE html>
<html lang="de">
<head>
    <meta charset="UTF-8">
    <title>Anmeldung fehlgeschlagen</title>
    <style>
        body { font-family: system-ui, sans-serif; max-width: 600px; margin: 100px auto; padding: 20px; }
        h1 { color: #c00; }
        .info { background: #f5f5f5; padding: 15px; border-radius: 5px; margin: 20px 0; }
        a { color: #0066cc; }
    </style>
</head>
<body>
    <h1>Anmeldung fehlgeschlagen</h1>
    <div class="info">
        <p>Die Anmeldung konnte nicht abgeschlossen werden.</p>
        <p>Dies passiert häufig, wenn die Seite neu geladen wird.</p>
    </div>
    <p><a href="/_auth/login">Erneut anmelden</a> | <a href="/">Zur Startseite</a></p>
</body>
</html>`))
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

	h.logger.Debug().
		Str("email", claims.Email).
		Str("name", claims.Name).
		Str("preferred_username", claims.PreferredUsername).
		Msg("parsed ID token claims")

	// Get user info (name, email, groups) from Graph API
	// OpenCloud ID tokens don't include these claims
	var userInfo *GraphUserInfo
	if h.graphClient != nil {
		tokenSource := client.TokenSource(r.Context(), token)
		info, err := h.graphClient.GetUserInfo(r.Context(), tokenSource)
		if err != nil {
			h.logger.Warn().Err(err).Msg("failed to fetch user info from Graph API")
		} else {
			userInfo = info
		}
	}

	// Use Graph API data, fallback to ID token claims
	displayName := ""
	email := claims.Email
	var groups []string

	if userInfo != nil {
		displayName = userInfo.DisplayName
		if userInfo.Email != "" {
			email = userInfo.Email
		}
		groups = userInfo.Groups
	}

	// Fallbacks for display name
	if displayName == "" {
		displayName = claims.Name
	}
	if displayName == "" {
		displayName = claims.PreferredUsername
	}
	if displayName == "" {
		displayName = email
	}

	// Check group membership BEFORE creating session
	if siteConfig != nil && len(siteConfig.RequiredGroups) > 0 {
		mode := siteConfig.GroupMode
		if mode == "" {
			mode = "any"
		}

		if !CheckMembership(groups, siteConfig.RequiredGroups, mode) {
			h.logger.Info().
				Str("user", email).
				Strs("userGroups", groups).
				Strs("requiredGroups", siteConfig.RequiredGroups).
				Msg("authorization denied - not in required group")

			noCacheHeaders(w)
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
    <p>Ihr Konto <strong>` + email + `</strong> hat nicht die erforderlichen Berechtigungen.</p>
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

	sessionData := &SessionData{
		UserID:       idToken.Subject,
		Email:        email,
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

	// Get return URL from decrypted state
	returnURL := stateInfo.ReturnURL
	if returnURL == "" {
		returnURL = "/"
	}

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

func generateNonce() string {
	b := make([]byte, 16)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)
}

func stripPort(host string) string {
	if i := strings.Index(host, ":"); i != -1 {
		return host[:i]
	}
	return host
}

// encryptState encrypts state data into a URL-safe string
func (h *Handler) encryptState(data *stateData) (string, error) {
	plaintext, err := json.Marshal(data)
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(h.stateKey)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	ciphertext := gcm.Seal(nonce, nonce, plaintext, nil)
	return base64.URLEncoding.EncodeToString(ciphertext), nil
}

// decryptState decrypts a state string back to state data
func (h *Handler) decryptState(encrypted string) (*stateData, error) {
	ciphertext, err := base64.URLEncoding.DecodeString(encrypted)
	if err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(h.stateKey)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	if len(ciphertext) < gcm.NonceSize() {
		return nil, err
	}

	nonce, ciphertext := ciphertext[:gcm.NonceSize()], ciphertext[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, err
	}

	var data stateData
	if err := json.Unmarshal(plaintext, &data); err != nil {
		return nil, err
	}

	return &data, nil
}

// noCacheHeaders sets headers to prevent caching of error pages
func noCacheHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
}
