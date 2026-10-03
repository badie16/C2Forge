package main

import (
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/badie16/c2forge/internal/agent"
	"github.com/badie16/c2forge/pkg/config"
	"github.com/badie16/c2forge/pkg/logging"
)

func main() {
	configPath := flag.String("config", "config.yaml", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	log := logging.New(cfg.Logging.Level, cfg.Logging.Format, cfg.Logging.Output)
	a := agent.New(cfg, log)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigCh
		log.Info("shutting down agent")
		a.Stop()
	}()

	log.Info("starting agent", "id", a.ID(), "server", cfg.Agent.ServerAddr)
	if err := a.Run(); err != nil {
		log.Error("agent exited", "error", err)
		os.Exit(1)
	}
}
