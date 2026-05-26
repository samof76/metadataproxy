package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/samof76/metadataproxy/internal/config"
	"github.com/samof76/metadataproxy/internal/handler"
	"github.com/samof76/metadataproxy/internal/roles"
)

func main() {
	cfg := config.Load()

	if cfg.Debug {
		slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug})))
	}

	roleSvc, err := roles.NewService(cfg)
	if err != nil {
		slog.Error("initializing roles service", "error", err)
		os.Exit(1)
	}

	router := handler.NewRouter(cfg, roleSvc)

	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	slog.Info("starting metadataproxy", "addr", addr, "mock", cfg.MockAPI)

	if err := http.ListenAndServe(addr, router); err != nil {
		slog.Error("server error", "error", err)
		os.Exit(1)
	}
}
