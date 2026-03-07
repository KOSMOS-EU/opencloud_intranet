package service

import (
	"github.com/rs/zerolog"

	"github.com/nuTechnologies/opencloud_httpd/pkg/config"
)

// Options holds all dependencies for the service
type Options struct {
	Logger zerolog.Logger
	Config *config.Config
	Sites  *config.SitesConfig
}

// Option configures the service
type Option func(*Options)

// WithLogger sets the logger
func WithLogger(logger zerolog.Logger) Option {
	return func(o *Options) {
		o.Logger = logger
	}
}

// WithConfig sets the configuration
func WithConfig(cfg *config.Config) Option {
	return func(o *Options) {
		o.Config = cfg
	}
}

// WithSites sets the sites configuration
func WithSites(sites *config.SitesConfig) Option {
	return func(o *Options) {
		o.Sites = sites
	}
}

func newOptions(opts ...Option) *Options {
	o := &Options{
		Logger: zerolog.Nop(),
	}
	for _, opt := range opts {
		opt(o)
	}
	return o
}
