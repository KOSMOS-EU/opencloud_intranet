package config

import "context"

// Config holds all configuration for the portal service
type Config struct {
	Service Service `yaml:"-"`
	Log     Log     `yaml:"log"`
	Debug   Debug   `yaml:"debug"`
	HTTP    HTTP    `yaml:"http"`

	// OpenCloud connection
	OpenCloud OpenCloud `yaml:"opencloud"`

	// Cache settings
	Cache Cache `yaml:"cache"`

	// Security
	Security Security `yaml:"security"`

	// Sites configuration file path
	SitesConfig string `yaml:"sites_config"`

	Context context.Context `yaml:"-"`
}

// Service holds service metadata
type Service struct {
	Name    string
	Version string
}

// Log holds logging configuration
type Log struct {
	Level  string `yaml:"level" env:"LOG_LEVEL"`
	Pretty bool   `yaml:"pretty" env:"LOG_PRETTY"`
}

// Debug holds debug server configuration
type Debug struct {
	Addr   string `yaml:"addr" env:"DEBUG_ADDR"`
	Pprof  bool   `yaml:"pprof" env:"DEBUG_PPROF"`
	Zpages bool   `yaml:"zpages" env:"DEBUG_ZPAGES"`
}

// HTTP holds main HTTP server configuration
type HTTP struct {
	Addr string `yaml:"addr" env:"HTTP_ADDR"`
	Port int    `yaml:"port" env:"PORT"`
}

// OpenCloud holds OpenCloud connection settings
type OpenCloud struct {
	BaseURL string `yaml:"base_url" env:"OC_BASE_URL"`
}

// Cache holds cache settings
type Cache struct {
	TreeTTL      int    `yaml:"tree_ttl" env:"CACHE_TTL_SEC"`
	RefreshToken string `yaml:"refresh_token" env:"REFRESH_TOKEN"`
}

// Security holds security settings
type Security struct {
	AllowedIPs string `yaml:"allowed_ips" env:"ALLOWED_IPS"`
}

// Site represents a single site configuration (from sites.yaml)
type Site struct {
	Domain       string `yaml:"domain"`
	SiteID       string `yaml:"site_id"`       // Site identifier for templates/static (e.g., "brandis_eu")
	PublicLink   string `yaml:"public_link"`   // Public link token (e.g., "rpcUFRYJlvSDTgE")
	BasePath     string `yaml:"base_path"`     // Optional subdirectory in the share
	SiteName     string `yaml:"site_name"`
	SiteSubtitle string `yaml:"site_subtitle"`
	LogoURL      string `yaml:"logo_url"`
	FooterHTML   string `yaml:"footer_html"`
	CustomCSS    string `yaml:"custom_css"`
}

// SitesConfig holds the sites.yaml structure
type SitesConfig struct {
	Sites []Site `yaml:"sites"`
}
