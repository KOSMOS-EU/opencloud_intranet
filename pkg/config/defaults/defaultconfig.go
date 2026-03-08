package defaults

import (
	"github.com/nuTechnologies/opencloud_httpd/pkg/config"
)

// DefaultConfig returns a Config with sensible defaults
func DefaultConfig() *config.Config {
	return &config.Config{
		Service: config.Service{
			Name:    "portal",
			Version: "0.0.0",
		},
		Log: config.Log{
			Level:  "info",
			Pretty: true,
		},
		Debug: config.Debug{
			Addr:   "0.0.0.0:9180",
			Pprof:  false,
			Zpages: false,
		},
		HTTP: config.HTTP{
			Addr: "0.0.0.0",
			Port: 8080,
		},
		OpenCloud: config.OpenCloud{
			BaseURL: "https://cloud.brandis.eu",
		},
		Cache: config.Cache{
			TreeTTL:      60,
			RefreshToken: "",
		},
		Security: config.Security{
			AllowedIPs: "",
		},
		Auth: config.AuthConfig{
			SessionSecret:  "", // Must be set via env if auth is used
			SessionMaxAge:  86400, // 24 hours
			SessionSliding: true,
			CookieSecure:   true,
		},
		SitesConfig: "./sites.yaml",
	}
}
