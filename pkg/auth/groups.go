package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/rs/zerolog/log"
	"golang.org/x/oauth2"
)

// GraphClient fetches user groups from OpenCloud Graph API
type GraphClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewGraphClient creates a Graph API client
func NewGraphClient(baseURL string) *GraphClient {
	return &GraphClient{
		baseURL:    baseURL,
		httpClient: &http.Client{},
	}
}

// GraphGroup represents a group from the Graph API
type GraphGroup struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
}

// MemberOfResponse is the Graph API response for /me/memberOf
type MemberOfResponse struct {
	Value []GraphGroup `json:"value"`
}

// GraphMeResponse is the /graph/v1.0/me response
type GraphMeResponse struct {
	ID                string       `json:"id"`
	DisplayName       string       `json:"displayName"`
	Mail              string       `json:"mail"`
	MemberOf          []GraphGroup `json:"memberOf"`
	GroupMemberships  []GraphGroup `json:"groupMemberships"`
}

// GraphUserInfo contains user info from Graph API
type GraphUserInfo struct {
	DisplayName string
	Email       string
	Groups      []string
}

// GetUserInfo fetches user info and groups via Graph API /me endpoint
func (gc *GraphClient) GetUserInfo(ctx context.Context, tokenSource oauth2.TokenSource) (*GraphUserInfo, error) {
	token, err := tokenSource.Token()
	if err != nil {
		return nil, fmt.Errorf("failed to get token: %w", err)
	}

	// Use Graph API /me endpoint with $expand to get memberOf
	url := gc.baseURL + "/graph/v1.0/me?$expand=memberOf"
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := gc.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("graph request failed: %w", err)
	}
	defer resp.Body.Close()

	// Read body for debugging
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read graph response: %w", err)
	}

	log.Debug().Str("graph_me_response", string(body)).Int("status", resp.StatusCode).Msg("graph /me raw response")

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("graph returned status %d", resp.StatusCode)
	}

	var result GraphMeResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to decode graph response: %w", err)
	}

	// Collect groups from both fields
	groups := make([]string, 0)
	for _, g := range result.MemberOf {
		groups = append(groups, g.DisplayName)
	}
	for _, g := range result.GroupMemberships {
		groups = append(groups, g.DisplayName)
	}

	log.Debug().
		Str("displayName", result.DisplayName).
		Str("mail", result.Mail).
		Strs("groups", groups).
		Msg("parsed user info from graph /me")

	return &GraphUserInfo{
		DisplayName: result.DisplayName,
		Email:       result.Mail,
		Groups:      groups,
	}, nil
}

// CheckMembership checks if user is in required groups
// mode: "any" = user must be in at least ONE group (OR)
// mode: "all" = user must be in ALL groups (AND)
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
		// User must be member of ALL required groups
		for _, req := range requiredGroups {
			if !groupSet[req] {
				return false
			}
		}
		return true
	default: // "any"
		// User must be member of at least ONE required group
		for _, req := range requiredGroups {
			if groupSet[req] {
				return true
			}
		}
		return false
	}
}

// HasGroup checks if a group list contains a specific group
func HasGroup(groups []string, group string) bool {
	for _, g := range groups {
		if g == group {
			return true
		}
	}
	return false
}
