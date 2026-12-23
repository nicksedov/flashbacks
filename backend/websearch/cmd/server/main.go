package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"websearch/internal/application"
	"websearch/internal/infrastructure/config"
	"websearch/internal/infrastructure/registrybootstrap"
	websearchmcp "websearch/mcp"
)

func main() {
	cfg := config.Load()

	bootstrap := registrybootstrap.FromEnv("websearch")
	bootstrap.Register(context.Background(), "websearch", registrybootstrap.AdvertiseHost(),
		registrybootstrap.PortInt(cfg.ServerPort, 5178), "", "/health", registrybootstrap.Version())
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), registrybootstrap.ShutdownTimeout)
		defer cancel()
		bootstrap.Deregister(ctx)
	}()

	client := application.NewSearxngClient(cfg.SearxngURL, cfg.Timeout)

	mux := http.NewServeMux()
	mux.HandleFunc("/health", handleHealth)
	mux.Handle("/mcp", websearchmcp.NewHTTPHandler(client, cfg.DefaultLimit))

	srv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		slog.Info("websearch listening", "addr", srv.Addr, "searxng", cfg.SearxngURL)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server stopped", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	slog.Info("shutting down", "signal", sig.String())

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("forced shutdown", "error", err)
	}
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "ok"}); err != nil {
		slog.Warn("health response write failed", "error", err)
	}
}
