package command

import (
	"fmt"
	"net/http"
	"time"

	"github.com/urfave/cli/v2"

	"github.com/nuTechnologies/opencloud_httpd/pkg/config"
	"github.com/nuTechnologies/opencloud_httpd/pkg/config/parser"
)

// Health returns the health check command
func Health(cfg *config.Config) *cli.Command {
	return &cli.Command{
		Name:  "health",
		Usage: "Check server health",
		Action: func(c *cli.Context) error {
			return runHealth(cfg)
		},
	}
}

func runHealth(cfg *config.Config) error {
	parser.ParseConfig(cfg)

	url := fmt.Sprintf("http://%s:%d/_health", cfg.HTTP.Addr, cfg.HTTP.Port)
	if cfg.HTTP.Addr == "0.0.0.0" {
		url = fmt.Sprintf("http://127.0.0.1:%d/_health", cfg.HTTP.Port)
	}

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		fmt.Printf("Health check failed: %v\n", err)
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		fmt.Println("OK")
		return nil
	}

	fmt.Printf("Health check failed: status %d\n", resp.StatusCode)
	return fmt.Errorf("unhealthy: status %d", resp.StatusCode)
}
