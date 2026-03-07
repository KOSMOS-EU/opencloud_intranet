package command

import (
	"fmt"

	"github.com/urfave/cli/v2"

	"github.com/nuTechnologies/opencloud_httpd/pkg/config"
)

// Version returns the version command
func Version(cfg *config.Config) *cli.Command {
	return &cli.Command{
		Name:  "version",
		Usage: "Print version information",
		Action: func(c *cli.Context) error {
			fmt.Printf("Version: %s\n", BuildVersion)
			fmt.Printf("Build Time: %s\n", BuildTime)
			return nil
		},
	}
}
