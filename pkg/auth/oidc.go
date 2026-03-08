package auth

import (
	"context"
	"fmt"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// OIDCClient wraps OIDC provider interactions
type OIDCClient struct {
	provider     *oidc.Provider
	oauth2Config *oauth2.Config
	verifier     *oidc.IDTokenVerifier
	issuer       string
}

// NewOIDCClient creates OIDC client for a site
func NewOIDCClient(ctx context.Context, issuer, clientID, clientSecret, redirectURL string) (*OIDCClient, error) {
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, fmt.Errorf("failed to create OIDC provider for %s: %w", issuer, err)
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
		issuer:       issuer,
	}, nil
}

// AuthURL generates login redirect URL with state parameter
func (c *OIDCClient) AuthURL(state string) string {
	return c.oauth2Config.AuthCodeURL(state)
}

// Exchange trades auth code for tokens
func (c *OIDCClient) Exchange(ctx context.Context, code string) (*oauth2.Token, error) {
	return c.oauth2Config.Exchange(ctx, code)
}

// VerifyIDToken validates the ID token and returns claims
func (c *OIDCClient) VerifyIDToken(ctx context.Context, rawToken string) (*oidc.IDToken, error) {
	return c.verifier.Verify(ctx, rawToken)
}

// TokenSource creates a token source for API calls (e.g., Graph API)
func (c *OIDCClient) TokenSource(ctx context.Context, token *oauth2.Token) oauth2.TokenSource {
	return c.oauth2Config.TokenSource(ctx, token)
}

// Issuer returns the OIDC issuer URL
func (c *OIDCClient) Issuer() string {
	return c.issuer
}

// IDTokenClaims represents standard OIDC claims
type IDTokenClaims struct {
	Subject           string   `json:"sub"`
	Email             string   `json:"email"`
	EmailVerified     bool     `json:"email_verified"`
	Name              string   `json:"name"`
	PreferredUsername string   `json:"preferred_username"`
	Groups            []string `json:"groups"`
}

// ParseClaims extracts claims from an ID token
func ParseClaims(idToken *oidc.IDToken) (*IDTokenClaims, error) {
	var claims IDTokenClaims
	if err := idToken.Claims(&claims); err != nil {
		return nil, fmt.Errorf("failed to parse ID token claims: %w", err)
	}
	return &claims, nil
}
