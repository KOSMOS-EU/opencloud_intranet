package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/nuTechnologies/opencloud_httpd/pkg/command"
	"github.com/nuTechnologies/opencloud_httpd/pkg/config/defaults"
)

// Build info - set via ldflags
var (
	BuildVersion = "dev"
	BuildTime    = "unknown"
)

func init() {
	command.BuildVersion = BuildVersion
	command.BuildTime = BuildTime
}

func main() {
	cfg := defaults.DefaultConfig()
	cfg.Context, _ = signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGQUIT, syscall.SIGHUP)
	if err := command.Execute(cfg); err != nil {
		os.Exit(1)
	}
}
