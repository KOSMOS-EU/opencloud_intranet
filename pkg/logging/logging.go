package logging

import (
	"os"
	"time"

	"github.com/rs/zerolog"

	"github.com/nuTechnologies/opencloud_httpd/pkg/config"
)

// Configure sets up zerolog with the given configuration
func Configure(serviceName string, cfg *config.Log) zerolog.Logger {
	// Set log level
	level, err := zerolog.ParseLevel(cfg.Level)
	if err != nil {
		level = zerolog.InfoLevel
	}
	zerolog.SetGlobalLevel(level)

	// Configure output
	var logger zerolog.Logger
	if cfg.Pretty {
		logger = zerolog.New(zerolog.ConsoleWriter{
			Out:        os.Stderr,
			TimeFormat: time.RFC3339,
		})
	} else {
		logger = zerolog.New(os.Stderr)
	}

	// Add standard fields
	logger = logger.With().
		Timestamp().
		Str("service", serviceName).
		Logger()

	return logger
}
