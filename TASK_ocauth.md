# TASK: OpenCloud Authentifizierung für httpd

## Ziel

Der httpd Präsentationslayer soll wahlweise:
- **Public** (keine Authentifizierung)
- **Login-abhängig** (alle authentifizierten Nutzer)
- **Gruppenbasiert** (nur bestimmte Gruppen, z.B. "Intranet")

sein. Konfiguration pro Site in `sites.yaml`.

---

## Architektur: Klassisches OIDC-Pattern

```
┌─────────────────────────────────────────────────────────────┐
│                    OpenCloud (IDP)                           │
│                    Session: 30 Tage                          │
│                                                              │
│   ┌─────────────────────────────────────────────────────┐   │
│   │  LibreGraph Connect (OIDC Provider)                 │   │
│   │  - /.well-known/openid-configuration                │   │
│   │  - /oauth2/authorize                                │   │
│   │  - /oauth2/token                                    │   │
│   │  - /graph/v1.0/me/memberOf                          │   │
│   └─────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────┘
                              │
        ┌─────────────────────┼─────────────────────┐
        │                     │                     │
        ▼                     ▼                     ▼
┌───────────────┐     ┌───────────────┐     ┌───────────────┐
│ intranet.     │     │ docs.         │     │ wiki.         │
│ brandis.eu    │     │ brandis.eu    │     │ brandis.eu    │
│               │     │               │     │               │
│ httpd         │     │ httpd         │     │ httpd         │
│ EIGENE Session│     │ EIGENE Session│     │ EIGENE Session│
│ (24h-7 Tage)  │     │ (24h-7 Tage)  │     │ (24h-7 Tage)  │
└───────────────┘     └───────────────┘     └───────────────┘

Jede Site macht selbst OIDC mit OpenCloud.
Eigene Sessions, aber SSO über OpenCloud IDP-Session.
```

---

## SSO-Funktionsweise

```
1. User → intranet.brandis.eu (keine Session)
   httpd: "Kenne dich nicht" → Redirect zu OpenCloud

2. User → OpenCloud (keine Session)
   OpenCloud: "Login bitte"
   User: [credentials]
   OpenCloud: IDP-Session erstellt (30 Tage) ✓
   → Redirect zu intranet mit Code

3. User → intranet mit Code
   httpd: Token holen → EIGENE Session erstellen (7 Tage) ✓
   → Seite anzeigen

--- httpd-Session läuft ab (nach 7 Tagen) ---

4. User → intranet.brandis.eu (Session abgelaufen)
   httpd: "Session weg" → Redirect zu OpenCloud

5. User → OpenCloud (IDP-Session noch da!)
   OpenCloud: "Kenne dich noch!"
   → SOFORT Redirect zurück mit Code (KEIN LOGIN!)

6. User → intranet mit Code
   httpd: Neue Session erstellen ✓
   → User merkt nur kurzes Flackern

--- User geht zu anderer Site ---

7. User → docs.brandis.eu (keine Session dort)
   httpd: → Redirect zu OpenCloud
   OpenCloud: IDP-Session da → Sofort Code zurück
   httpd: Session erstellen ✓
   → KEIN LOGIN!
```

**Login nur erforderlich wenn:**
- Erste Nutzung überhaupt
- OpenCloud IDP-Session abgelaufen (~30 Tage Inaktivität)
- Explizit bei OpenCloud ausgeloggt

---

## Was muss angefasst werden?

### Übersicht

| Komponente | Änderung | Aufwand |
|------------|----------|---------|
| **httpd Go-Code** | OIDC Client + Session Management | Mittel |
| **pkg/config** | Auth-Config Structs | Klein |
| **sites.yaml** | Auth-Optionen pro Site | Klein |
| **OpenCloud** | OIDC Client registrieren | Klein |
| **Traefik** | KEINE Änderung! | - |
| **Neue Container** | KEINE! | - |

### 1. Neue Dateien

```
pkg/
├── auth/                      # NEU
│   ├── oidc.go               # OIDC Client (go-oidc)
│   ├── session.go            # Session Management (gorilla/sessions)
│   ├── middleware.go         # Auth Middleware
│   ├── handlers.go           # /login, /callback, /logout
│   └── groups.go             # Gruppen-Check (Graph API)
```

### 2. Modifizierte Dateien

```
pkg/config/config.go          # + AuthConfig, SiteAuth Structs
pkg/service/service.go        # + Auth Middleware Integration
sites.yaml                    # + auth: Sektion pro Site
go.mod                        # + OIDC Dependencies
```

### 3. OpenCloud Konfiguration

```
OIDC Client "portal" registrieren mit Redirect URIs
```

---

## Detaillierte Änderungen

### 1. go.mod - Neue Dependencies

```go
require (
    // Existing...

    // NEU: Authentication
    github.com/coreos/go-oidc/v3 v3.10.0
    github.com/gorilla/securecookie v1.1.2
    github.com/gorilla/sessions v1.2.2
    golang.org/x/oauth2 v0.21.0
)
```

### 2. pkg/config/config.go - Erweitern

```go
// Config - erweitern um Auth
type Config struct {
    // ... existing fields ...

    // NEU: Global auth settings
    Auth AuthConfig `yaml:"auth"`
}

// AuthConfig holds global authentication settings
type AuthConfig struct {
    // Session encryption key (REQUIRED wenn Auth aktiv)
    SessionSecret string `yaml:"session_secret" env:"SESSION_SECRET"`

    // Session settings
    SessionMaxAge  int  `yaml:"session_max_age" env:"SESSION_MAX_AGE"`   // Default: 86400 (24h)
    SessionSliding bool `yaml:"session_sliding" env:"SESSION_SLIDING"`   // Default: true
    CookieSecure   bool `yaml:"cookie_secure" env:"COOKIE_SECURE"`       // Default: true

    // OIDC defaults (kann pro Site überschrieben werden)
    OIDCIssuer       string `yaml:"oidc_issuer" env:"OIDC_ISSUER"`
    OIDCClientID     string `yaml:"oidc_client_id" env:"OIDC_CLIENT_ID"`
    OIDCClientSecret string `yaml:"oidc_client_secret" env:"OIDC_CLIENT_SECRET"`
}

// Site - erweitern um Auth
type Site struct {
    // ... existing fields ...

    // NEU: Per-site auth settings
    Auth SiteAuth `yaml:"auth"`
}

// SiteAuth holds site-specific authentication
type SiteAuth struct {
    // Auth required for this site?
    Required bool `yaml:"required"`

    // Required groups (empty = any authenticated user)
    RequiredGroups []string `yaml:"required_groups"`

    // Group check mode: "any" (OR) or "all" (AND)
    GroupMode string `yaml:"group_mode"`  // Default: "any"

    // Paths that are always public (glob patterns)
    PublicPaths []string `yaml:"public_paths"`

    // Override global OIDC settings (optional)
    OIDCIssuer       string `yaml:"oidc_issuer"`
    OIDCClientID     string `yaml:"oidc_client_id"`
    OIDCClientSecret string `yaml:"oidc_client_secret"`
}
```

### 3. sites.yaml - Beispiel

```yaml
sites:
  # Komplett PUBLIC - keine Authentifizierung
  - domain: "wiki.example.com"
    public_link: "abcDEF123"
    site_name: "Public Wiki"
    auth:
      required: false

  # LOGIN erforderlich - alle authentifizierten User
  - domain: "docs.brandis.eu"
    public_link: "ghiJKL456"
    site_name: "Brandis Docs"
    auth:
      required: true
      # Keine required_groups = jeder eingeloggte User

  # GRUPPENBASIERT - nur bestimmte Gruppen
  - domain: "intranet.brandis.eu"
    site_id: "brandis_eu"
    public_link: "rpcUFRYJlvSDTgE"
    site_name: "Brandis Intranet"
    auth:
      required: true
      required_groups:
        - "Intranet"
        - "Mitarbeiter"
      group_mode: "any"  # User muss in EINER der Gruppen sein

  # GEMISCHT - teils public, teils geschützt
  - domain: "portal.brandis.eu"
    public_link: "mnoQRS789"
    site_name: "Brandis Portal"
    auth:
      required: true
      required_groups: ["Portal-Users"]
      public_paths:
        - "/"
        - "/public/*"
        - "/impressum"
        - "/datenschutz"
```

### 4. pkg/auth/session.go

```go
package auth

import (
    "net/http"
    "time"

    "github.com/gorilla/securecookie"
    "github.com/gorilla/sessions"
)

// SessionData represents authenticated user data
type SessionData struct {
    UserID       string    `json:"user_id"`
    Email        string    `json:"email"`
    DisplayName  string    `json:"display_name"`
    Groups       []string  `json:"groups"`
    AccessToken  string    `json:"access_token"`
    RefreshToken string    `json:"refresh_token"`
    TokenExpiry  time.Time `json:"token_expiry"`
    CreatedAt    time.Time `json:"created_at"`
}

// SessionManager handles secure cookie sessions
type SessionManager struct {
    store   *sessions.CookieStore
    name    string
    maxAge  int
    sliding bool
}

// NewSessionManager creates a session manager
func NewSessionManager(secret string, maxAge int, secure bool, sliding bool) *SessionManager {
    store := sessions.NewCookieStore([]byte(secret))
    store.Options = &sessions.Options{
        Path:     "/",
        MaxAge:   maxAge,
        HttpOnly: true,
        Secure:   secure,
        SameSite: http.SameSiteLaxMode,
    }

    return &SessionManager{
        store:   store,
        name:    "portal_session",
        maxAge:  maxAge,
        sliding: sliding,
    }
}

// Get retrieves session data from request
func (sm *SessionManager) Get(r *http.Request) (*SessionData, error) {
    session, err := sm.store.Get(r, sm.name)
    if err != nil {
        return nil, err
    }

    data, ok := session.Values["user"].(*SessionData)
    if !ok {
        return nil, nil
    }

    return data, nil
}

// Set stores session data
func (sm *SessionManager) Set(w http.ResponseWriter, r *http.Request, data *SessionData) error {
    session, _ := sm.store.Get(r, sm.name)
    session.Values["user"] = data

    // Sliding session: refresh expiry on each request
    if sm.sliding {
        session.Options.MaxAge = sm.maxAge
    }

    return session.Save(r, w)
}

// Clear removes session
func (sm *SessionManager) Clear(w http.ResponseWriter, r *http.Request) error {
    session, _ := sm.store.Get(r, sm.name)
    session.Options.MaxAge = -1
    return session.Save(r, w)
}
```

### 5. pkg/auth/oidc.go

```go
package auth

import (
    "context"

    "github.com/coreos/go-oidc/v3/oidc"
    "golang.org/x/oauth2"
)

// OIDCClient wraps OIDC provider interactions
type OIDCClient struct {
    provider     *oidc.Provider
    oauth2Config *oauth2.Config
    verifier     *oidc.IDTokenVerifier
}

// NewOIDCClient creates OIDC client for a site
func NewOIDCClient(ctx context.Context, issuer, clientID, clientSecret, redirectURL string) (*OIDCClient, error) {
    provider, err := oidc.NewProvider(ctx, issuer)
    if err != nil {
        return nil, err
    }

    oauth2Config := &oauth2.Config{
        ClientID:     clientID,
        ClientSecret: clientSecret,
        RedirectURL:  redirectURL,
        Endpoint:     provider.Endpoint(),
        Scopes:       []string{oidc.ScopeOpenID, "profile", "email", "groups"},
    }

    verifier := provider.Verifier(&oidc.Config{ClientID: clientID})

    return &OIDCClient{
        provider:     provider,
        oauth2Config: oauth2Config,
        verifier:     verifier,
    }, nil
}

// AuthURL generates login redirect URL
func (c *OIDCClient) AuthURL(state string) string {
    return c.oauth2Config.AuthCodeURL(state)
}

// Exchange trades auth code for tokens
func (c *OIDCClient) Exchange(ctx context.Context, code string) (*oauth2.Token, error) {
    return c.oauth2Config.Exchange(ctx, code)
}

// VerifyIDToken validates the ID token
func (c *OIDCClient) VerifyIDToken(ctx context.Context, rawToken string) (*oidc.IDToken, error) {
    return c.verifier.Verify(ctx, rawToken)
}

// TokenSource creates a token source for API calls
func (c *OIDCClient) TokenSource(ctx context.Context, token *oauth2.Token) oauth2.TokenSource {
    return c.oauth2Config.TokenSource(ctx, token)
}
```

### 6. pkg/auth/groups.go

```go
package auth

import (
    "context"
    "encoding/json"
    "net/http"

    "golang.org/x/oauth2"
)

// GraphClient fetches user groups from OpenCloud Graph API
type GraphClient struct {
    baseURL string
}

// NewGraphClient creates a Graph API client
func NewGraphClient(baseURL string) *GraphClient {
    return &GraphClient{baseURL: baseURL}
}

// GetUserGroups fetches groups via /graph/v1.0/me/memberOf
func (gc *GraphClient) GetUserGroups(ctx context.Context, tokenSource oauth2.TokenSource) ([]string, error) {
    token, err := tokenSource.Token()
    if err != nil {
        return nil, err
    }

    req, _ := http.NewRequestWithContext(ctx, "GET", gc.baseURL+"/graph/v1.0/me/memberOf", nil)
    req.Header.Set("Authorization", "Bearer "+token.AccessToken)

    resp, err := http.DefaultClient.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()

    var result struct {
        Value []struct {
            DisplayName string `json:"displayName"`
        } `json:"value"`
    }

    if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
        return nil, err
    }

    groups := make([]string, len(result.Value))
    for i, g := range result.Value {
        groups[i] = g.DisplayName
    }

    return groups, nil
}

// CheckMembership checks if user is in required groups
func CheckMembership(userGroups, requiredGroups []string, mode string) bool {
    if len(requiredGroups) == 0 {
        return true // No restriction
    }

    groupSet := make(map[string]bool)
    for _, g := range userGroups {
        groupSet[g] = true
    }

    switch mode {
    case "all":
        for _, req := range requiredGroups {
            if !groupSet[req] {
                return false
            }
        }
        return true
    default: // "any"
        for _, req := range requiredGroups {
            if groupSet[req] {
                return true
            }
        }
        return false
    }
}
```

### 7. pkg/auth/middleware.go

```go
package auth

import (
    "context"
    "net/http"
    "path/filepath"
    "strings"

    "github.com/nuTechnologies/opencloud_httpd/pkg/config"
)

type contextKey string
const UserContextKey contextKey = "auth_user"

// Middleware provides auth middleware for sites
type Middleware struct {
    sessions    *SessionManager
    oidcClients map[string]*OIDCClient  // per domain
}

// RequireAuth returns middleware that enforces authentication
func (m *Middleware) RequireAuth(site *config.Site) func(http.Handler) http.Handler {
    return func(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
            // Site needs no auth
            if !site.Auth.Required {
                next.ServeHTTP(w, r)
                return
            }

            // Path is public
            if isPublicPath(r.URL.Path, site.Auth.PublicPaths) {
                next.ServeHTTP(w, r)
                return
            }

            // Check session
            session, _ := m.sessions.Get(r)
            if session == nil {
                // No session → redirect to login
                returnURL := r.URL.String()
                http.Redirect(w, r, "/_auth/login?return="+returnURL, http.StatusFound)
                return
            }

            // Check group membership
            if len(site.Auth.RequiredGroups) > 0 {
                if !CheckMembership(session.Groups, site.Auth.RequiredGroups, site.Auth.GroupMode) {
                    http.Error(w, "Forbidden - nicht in erforderlicher Gruppe", http.StatusForbidden)
                    return
                }
            }

            // Add user to context
            ctx := context.WithValue(r.Context(), UserContextKey, session)
            next.ServeHTTP(w, r.WithContext(ctx))
        })
    }
}

func isPublicPath(path string, patterns []string) bool {
    for _, pattern := range patterns {
        if matched, _ := filepath.Match(pattern, path); matched {
            return true
        }
        // Handle /path/* patterns
        if strings.HasSuffix(pattern, "/*") {
            prefix := strings.TrimSuffix(pattern, "/*")
            if strings.HasPrefix(path, prefix+"/") || path == prefix {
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
```

### 8. pkg/auth/handlers.go

```go
package auth

import (
    "crypto/rand"
    "encoding/base64"
    "net/http"
    "net/url"

    "github.com/rs/zerolog"
    "golang.org/x/oauth2"
)

// Handler handles auth routes
type Handler struct {
    logger      zerolog.Logger
    sessions    *SessionManager
    oidcClients map[string]*OIDCClient
    graphClient *GraphClient
    sites       map[string]*config.Site
}

// HandleLogin starts OIDC flow
func (h *Handler) HandleLogin(w http.ResponseWriter, r *http.Request) {
    host := stripPort(r.Host)
    client := h.oidcClients[host]
    if client == nil {
        http.Error(w, "Auth not configured", http.StatusInternalServerError)
        return
    }

    // Generate state for CSRF protection
    state := generateState()

    // Store return URL in cookie
    returnURL := r.URL.Query().Get("return")
    if returnURL == "" {
        returnURL = "/"
    }
    http.SetCookie(w, &http.Cookie{
        Name:     "auth_return",
        Value:    url.QueryEscape(returnURL),
        Path:     "/",
        MaxAge:   300,
        HttpOnly: true,
        Secure:   true,
    })
    http.SetCookie(w, &http.Cookie{
        Name:     "auth_state",
        Value:    state,
        Path:     "/",
        MaxAge:   300,
        HttpOnly: true,
        Secure:   true,
    })

    // Redirect to OpenCloud login
    http.Redirect(w, r, client.AuthURL(state), http.StatusFound)
}

// HandleCallback processes OIDC callback
func (h *Handler) HandleCallback(w http.ResponseWriter, r *http.Request) {
    host := stripPort(r.Host)
    client := h.oidcClients[host]
    site := h.sites[host]

    // Verify state
    stateCookie, _ := r.Cookie("auth_state")
    if stateCookie == nil || stateCookie.Value != r.URL.Query().Get("state") {
        http.Error(w, "Invalid state", http.StatusBadRequest)
        return
    }

    // Exchange code for token
    code := r.URL.Query().Get("code")
    token, err := client.Exchange(r.Context(), code)
    if err != nil {
        h.logger.Error().Err(err).Msg("token exchange failed")
        http.Error(w, "Authentication failed", http.StatusUnauthorized)
        return
    }

    // Verify ID token
    rawIDToken, _ := token.Extra("id_token").(string)
    idToken, err := client.VerifyIDToken(r.Context(), rawIDToken)
    if err != nil {
        http.Error(w, "Token verification failed", http.StatusUnauthorized)
        return
    }

    // Extract claims
    var claims struct {
        Email  string   `json:"email"`
        Name   string   `json:"name"`
        Groups []string `json:"groups"`
    }
    idToken.Claims(&claims)

    // Fetch groups from Graph API if needed
    groups := claims.Groups
    if len(groups) == 0 && len(site.Auth.RequiredGroups) > 0 {
        tokenSource := client.TokenSource(r.Context(), token)
        groups, _ = h.graphClient.GetUserGroups(r.Context(), tokenSource)
    }

    // Check group membership BEFORE creating session
    if len(site.Auth.RequiredGroups) > 0 {
        if !CheckMembership(groups, site.Auth.RequiredGroups, site.Auth.GroupMode) {
            http.Error(w, "Zugriff verweigert - Sie sind nicht Mitglied der erforderlichen Gruppe", http.StatusForbidden)
            return
        }
    }

    // Create session
    sessionData := &SessionData{
        UserID:       idToken.Subject,
        Email:        claims.Email,
        DisplayName:  claims.Name,
        Groups:       groups,
        AccessToken:  token.AccessToken,
        RefreshToken: token.RefreshToken,
        TokenExpiry:  token.Expiry,
    }
    h.sessions.Set(w, r, sessionData)

    h.logger.Info().Str("user", claims.Email).Strs("groups", groups).Msg("user logged in")

    // Redirect to original URL
    returnURL := "/"
    if cookie, _ := r.Cookie("auth_return"); cookie != nil {
        returnURL, _ = url.QueryUnescape(cookie.Value)
    }

    // Clear temp cookies
    http.SetCookie(w, &http.Cookie{Name: "auth_return", MaxAge: -1, Path: "/"})
    http.SetCookie(w, &http.Cookie{Name: "auth_state", MaxAge: -1, Path: "/"})

    http.Redirect(w, r, returnURL, http.StatusFound)
}

// HandleLogout clears session
func (h *Handler) HandleLogout(w http.ResponseWriter, r *http.Request) {
    h.sessions.Clear(w, r)
    http.Redirect(w, r, "/", http.StatusFound)
}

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
```

### 9. pkg/service/service.go - Integration

```go
// In setupRoutes() hinzufügen:

func (s *Service) setupRoutes() {
    // Auth routes (VOR anderen Routes!)
    if s.authHandler != nil {
        s.mux.Get("/_auth/login", s.authHandler.HandleLogin)
        s.mux.Get("/_auth/callback", s.authHandler.HandleCallback)
        s.mux.Get("/_auth/logout", s.authHandler.HandleLogout)
    }

    // Static & health - immer public
    s.mux.Get("/static/*", s.handleStatic)
    s.mux.Get("/_health", s.handleHealth)

    // Protected routes
    s.mux.Group(func(r chi.Router) {
        r.Use(s.authMiddleware)  // Auth check per site
        r.Get("/_sitemap.xml", s.handleSitemap)
        r.Post("/_refresh", s.handleRefresh)
        r.Get("/_media/*", s.handleMedia)
        r.Get("/*", s.handlePage)
    })
}

// authMiddleware applies site-specific auth
func (s *Service) authMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        siteCtx := s.getSiteContext(r.Host)
        if siteCtx == nil || s.authMw == nil {
            next.ServeHTTP(w, r)
            return
        }

        // Apply site's auth requirements
        s.authMw.RequireAuth(siteCtx.site)(next).ServeHTTP(w, r)
    })
}
```

---

## OpenCloud Konfiguration

### OIDC Client registrieren

**WICHTIG:** Alle Standard-Clients (web, desktop, mobile) müssen mit aufgelistet werden!
Wenn nur der Portal-Client konfiguriert wird, werden die anderen deaktiviert.

In `/data/opencloud_full/config/opencloud.yaml`:

```yaml
idp:
  clients:
    # Standard-Clients (MÜSSEN alle aufgelistet werden!)
    - id: web
      name: OpenCloud Web App
      trusted: true
      secret: ""
      redirect_uris:
        - https://cloud.brandis.eu/
        - https://cloud.brandis.eu/oidc-callback.html
        - https://cloud.brandis.eu/oidc-silent-redirect.html
      origins:
        - https://cloud.brandis.eu

    - id: OpenCloudDesktop
      name: OpenCloud Desktop Client
      trusted: false
      secret: ""
      redirect_uris:
        - http://127.0.0.1
        - http://localhost
      application_type: native

    - id: OpenCloudAndroid
      name: OpenCloud Android App
      trusted: false
      secret: ""
      redirect_uris:
        - oc://android.opencloud.eu
      application_type: native

    - id: OpenCloudIOS
      name: OpenCloud iOS App
      trusted: false
      secret: ""
      redirect_uris:
        - oc://ios.opencloud.eu
      application_type: native

    # NEU: Portal Client
    - id: portal
      name: Intranet Portal
      trusted: true
      secret: "HIER_SECRET_EINTRAGEN"  # openssl rand -hex 32
      redirect_uris:
        - https://intranet.brandis.eu/_auth/callback
        - https://docs.brandis.eu/_auth/callback
      post_logout_redirect_uris:
        - https://intranet.brandis.eu/
        - https://docs.brandis.eu/
      origins:
        - https://intranet.brandis.eu
        - https://docs.brandis.eu
```

Nach Änderung OpenCloud neustarten:
```bash
cd /data/opencloud_full && docker compose restart opencloud
```

---

## Environment Variables

```bash
# .env oder portal.yml

# Session (REQUIRED wenn auth aktiv)
SESSION_SECRET=<openssl rand -hex 32>
SESSION_MAX_AGE=604800        # 7 Tage
SESSION_SLIDING=true

# OIDC (OpenCloud)
OIDC_ISSUER=https://cloud.brandis.eu
OIDC_CLIENT_ID=portal
OIDC_CLIENT_SECRET=<aus OpenCloud>

# Cookie
COOKIE_SECURE=true            # false nur für localhost dev
```

---

## Deployment

### Schritt 1: OpenCloud OIDC Client

```bash
# Secret generieren und in OpenCloud registrieren
# Redirect URIs für alle Sites hinzufügen
```

### Schritt 2: Dependencies installieren

```bash
cd /data/source/gitapps/opencloud_httpd
go get github.com/coreos/go-oidc/v3
go get github.com/gorilla/sessions
go get golang.org/x/oauth2
```

### Schritt 3: Code implementieren

```bash
# pkg/auth/* Dateien erstellen
# pkg/config/config.go erweitern
# pkg/service/service.go erweitern
```

### Schritt 4: Konfiguration

```bash
# sites.yaml: auth Sektion pro Site
# .env: Session + OIDC Credentials
```

### Schritt 5: Deploy

```bash
./deploy.sh sync build restart
```

---

## Test

```bash
# 1. Public Site
curl -I https://wiki.example.com/
# → 200 OK (kein Auth)

# 2. Protected Site ohne Session
curl -I https://intranet.brandis.eu/
# → 302 Redirect zu /_auth/login

# 3. Nach Login
# Browser: https://intranet.brandis.eu/
# → Redirect zu OpenCloud
# → Login
# → Redirect zurück
# → Seite anzeigen

# 4. SSO Test
# Browser: https://docs.brandis.eu/
# → Kurzer Redirect zu OpenCloud
# → OpenCloud kennt User noch
# → Sofort zurück (KEIN Login!)
```

---

## Zusammenfassung

**Was wird geändert:**

| Datei | Änderung |
|-------|----------|
| `go.mod` | +4 Dependencies |
| `pkg/auth/*.go` | NEU: 5 Dateien (~400 LOC) |
| `pkg/config/config.go` | +AuthConfig, +SiteAuth Structs |
| `pkg/service/service.go` | +Auth Middleware Integration |
| `sites.yaml` | +auth Sektion pro Site |
| `.env` / `portal.yml` | +Session/OIDC Env Vars |
| **OpenCloud** | OIDC Client registrieren |

**Was NICHT geändert wird:**

- Traefik Konfiguration
- Keine neuen Container
- Keine externe Auth-Infrastruktur

**Aufwand:** ~1 Tag Implementierung + Test
