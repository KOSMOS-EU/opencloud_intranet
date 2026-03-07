package command

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/rs/zerolog"
	"github.com/urfave/cli/v2"
	"gopkg.in/yaml.v3"

	"github.com/nuTechnologies/opencloud_httpd/pkg/config"
	"github.com/nuTechnologies/opencloud_httpd/pkg/config/parser"
	"github.com/nuTechnologies/opencloud_httpd/pkg/logging"
	debugserver "github.com/nuTechnologies/opencloud_httpd/pkg/server/debug"
	httpserver "github.com/nuTechnologies/opencloud_httpd/pkg/server/http"
	"github.com/nuTechnologies/opencloud_httpd/pkg/service"
)

// Server returns the server command
func Server(cfg *config.Config) *cli.Command {
	return &cli.Command{
		Name:  "server",
		Usage: "Start the portal server",
		Action: func(c *cli.Context) error {
			return runServer(cfg)
		},
	}
}

func runServer(cfg *config.Config) error {
	// Parse environment variables
	parser.ParseConfig(cfg)

	// Setup logging
	logger := logging.Configure(cfg.Service.Name, &cfg.Log)
	logger.Info().
		Str("version", BuildVersion).
		Str("build_time", BuildTime).
		Msg("starting portal")

	// Load sites configuration
	sites, err := loadSitesConfig(cfg.SitesConfig, logger)
	if err != nil {
		logger.Error().Err(err).Msg("failed to load sites config")
		return err
	}
	logger.Info().Int("sites", len(sites.Sites)).Msg("loaded sites configuration")

	// Create service
	svc, err := service.New(
		service.WithLogger(logger),
		service.WithConfig(cfg),
		service.WithSites(sites),
	)
	if err != nil {
		logger.Error().Err(err).Msg("failed to create service")
		return err
	}

	// Error channel
	errChan := make(chan error, 2)

	// Start debug server
	debugSrv := debugserver.New(
		debugserver.WithAddr(cfg.Debug.Addr),
		debugserver.WithLogger(logger),
	)
	go func() {
		logger.Info().Str("addr", cfg.Debug.Addr).Msg("starting debug server")
		if err := debugSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errChan <- err
		}
	}()

	// Start HTTP server
	httpAddr := fmt.Sprintf("%s:%d", cfg.HTTP.Addr, cfg.HTTP.Port)
	httpSrv := httpserver.New(
		httpserver.WithAddr(httpAddr),
		httpserver.WithHandler(svc),
		httpserver.WithLogger(logger),
	)
	go func() {
		logger.Info().Str("addr", httpAddr).Msg("starting HTTP server")
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errChan <- err
		}
	}()

	// Wait for shutdown signal or error
	select {
	case err := <-errChan:
		logger.Error().Err(err).Msg("server error")
		return err
	case <-cfg.Context.Done():
		logger.Info().Msg("shutdown signal received")
	}

	// Graceful shutdown
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		logger.Error().Err(err).Msg("HTTP server shutdown error")
	}
	if err := debugSrv.Shutdown(shutdownCtx); err != nil {
		logger.Error().Err(err).Msg("debug server shutdown error")
	}

	logger.Info().Msg("server stopped")
	return nil
}

func loadSitesConfig(path string, logger zerolog.Logger) (*config.SitesConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		// Return empty config if file doesn't exist
		if os.IsNotExist(err) {
			logger.Warn().Str("path", path).Msg("sites config not found, using empty config")
			return &config.SitesConfig{Sites: []config.Site{}}, nil
		}
		return nil, err
	}

	var sites config.SitesConfig
	if err := parseYAML(data, &sites); err != nil {
		return nil, err
	}

	return &sites, nil
}

func parseYAML(data []byte, v interface{}) error {
	return yaml.Unmarshal(data, v)
}
