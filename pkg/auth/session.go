package auth

import (
	"encoding/gob"
	"net/http"
	"time"

	"github.com/gorilla/sessions"
)

func init() {
	// Register SessionData for gob encoding
	gob.Register(&SessionData{})
}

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
	// Ensure secret is at least 32 bytes
	key := []byte(secret)
	if len(key) < 32 {
		// Pad with zeros if too short (not ideal, but prevents panic)
		padded := make([]byte, 32)
		copy(padded, key)
		key = padded
	}

	store := sessions.NewCookieStore(key)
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

// Touch refreshes session expiry (for sliding sessions)
func (sm *SessionManager) Touch(w http.ResponseWriter, r *http.Request) error {
	if !sm.sliding {
		return nil
	}

	session, err := sm.store.Get(r, sm.name)
	if err != nil {
		return err
	}

	// Only touch if session exists
	if _, ok := session.Values["user"].(*SessionData); ok {
		session.Options.MaxAge = sm.maxAge
		return session.Save(r, w)
	}

	return nil
}

// MaxAge returns the session max age in seconds
func (sm *SessionManager) MaxAge() int {
	return sm.maxAge
}
