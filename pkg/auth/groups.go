package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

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

// GetUserGroups fetches groups via /graph/v1.0/me/memberOf
func (gc *GraphClient) GetUserGroups(ctx context.Context, tokenSource oauth2.TokenSource) ([]string, error) {
	token, err := tokenSource.Token()
	if err != nil {
		return nil, fmt.Errorf("failed to get token: %w", err)
	}

	url := gc.baseURL + "/graph/v1.0/me/memberOf"
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := gc.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("graph API request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("graph API returned status %d", resp.StatusCode)
	}

	var result MemberOfResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode graph response: %w", err)
	}

	groups := make([]string, len(result.Value))
	for i, g := range result.Value {
		groups[i] = g.DisplayName
	}

	return groups, nil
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
