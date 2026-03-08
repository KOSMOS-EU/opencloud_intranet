package parser

import (
	"os"
	"strconv"

	"github.com/nuTechnologies/opencloud_httpd/pkg/config"
)

// ParseConfig parses environment variables into the config
func ParseConfig(cfg *config.Config) {
	// Log
	if v := os.Getenv("LOG_LEVEL"); v != "" {
		cfg.Log.Level = v
	}
	if v := os.Getenv("LOG_PRETTY"); v != "" {
		cfg.Log.Pretty = v == "true" || v == "1"
	}

	// Debug
	if v := os.Getenv("DEBUG_ADDR"); v != "" {
		cfg.Debug.Addr = v
	}

	// HTTP
	if v := os.Getenv("HTTP_ADDR"); v != "" {
		cfg.HTTP.Addr = v
	}
	if v := os.Getenv("PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			cfg.HTTP.Port = port
		}
	}

	// OpenCloud
	if v := os.Getenv("OC_BASE_URL"); v != "" {
		cfg.OpenCloud.BaseURL = v
	}

	// Cache
	if v := os.Getenv("CACHE_TTL_SEC"); v != "" {
		if ttl, err := strconv.Atoi(v); err == nil {
			cfg.Cache.TreeTTL = ttl
		}
	}
	if v := os.Getenv("REFRESH_TOKEN"); v != "" {
		cfg.Cache.RefreshToken = v
	}

	// Security
	if v := os.Getenv("ALLOWED_IPS"); v != "" {
		cfg.Security.AllowedIPs = v
	}

	// Sites config path
	if v := os.Getenv("SITES_CONFIG"); v != "" {
		cfg.SitesConfig = v
	}

	// Authentication
	if v := os.Getenv("SESSION_SECRET"); v != "" {
		cfg.Auth.SessionSecret = v
	}
	if v := os.Getenv("SESSION_MAX_AGE"); v != "" {
		if maxAge, err := strconv.Atoi(v); err == nil {
			cfg.Auth.SessionMaxAge = maxAge
		}
	}
	if v := os.Getenv("SESSION_SLIDING"); v != "" {
		cfg.Auth.SessionSliding = v == "true" || v == "1"
	}
	if v := os.Getenv("COOKIE_SECURE"); v != "" {
		cfg.Auth.CookieSecure = v == "true" || v == "1"
	}
	if v := os.Getenv("OIDC_ISSUER"); v != "" {
		cfg.Auth.OIDCIssuer = v
	}
	if v := os.Getenv("OIDC_CLIENT_ID"); v != "" {
		cfg.Auth.OIDCClientID = v
	}
	if v := os.Getenv("OIDC_CLIENT_SECRET"); v != "" {
		cfg.Auth.OIDCClientSecret = v
	}
}
