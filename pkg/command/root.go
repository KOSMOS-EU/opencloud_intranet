package command

import (
	"os"

	"github.com/urfave/cli/v2"

	"github.com/nuTechnologies/opencloud_httpd/pkg/config"
)

// Build info - set from main via ldflags
var (
	BuildVersion = "dev"
	BuildTime    = "unknown"
)

// Execute runs the CLI application
func Execute(cfg *config.Config) error {
	app := &cli.App{
		Name:    "portal",
		Usage:   "OpenCloud Intranet Portal",
		Version: BuildVersion,
		Commands: []*cli.Command{
			Server(cfg),
			Health(cfg),
			Version(cfg),
		},
		DefaultCommand: "server",
	}

	return app.RunContext(cfg.Context, os.Args)
}
