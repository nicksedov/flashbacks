// Command server runs the Flashbacks AI Assistant microservice.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"assistant/internal/application/agent"
	"assistant/internal/infrastructure/config"
	"assistant/internal/infrastructure/coreclient"
	"assistant/internal/infrastructure/database"
	"assistant/internal/infrastructure/mcpclient"
	"assistant/internal/infrastructure/registrybootstrap"
	"assistant/internal/interfaces/handler"
)

func main() {
	cfg := config.Load()

	bootstrap := registrybootstrap.FromEnv("assistant")
	defer bootstrap.Close()

	// Registry configuration: env override > registry value > built-in default.
	regCtx, cancelReg := context.WithTimeout(context.Background(), 10*time.Second)
	cfg.ApplyRegistry(bootstrap.ResolveConfig(regCtx, "assistant", cfg.RegistryDefaults()))
	if password, ok := bootstrap.Secret(regCtx, "assistant", "db_password"); ok {
		cfg.DBPassword = password
	}
	if token, ok := bootstrap.Secret(regCtx, "assistant", "service_token"); ok {
		cfg.ServiceToken = token
	}
	cancelReg()

	db, err := database.Open(cfg)
	if err != nil {
		slog.Error("assistant database initialization failed", "error", err)
		os.Exit(1)
	}

	// Advertise this instance before serving so peers discover it without a
	// static URL.
	bootstrap.Register(context.Background(), "assistant", registrybootstrap.AdvertiseHost(),
		registrybootstrap.PortInt(cfg.ServerPort, 5179), "/api", "/health", registrybootstrap.Version())
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), registrybootstrap.ShutdownTimeout)
		defer cancel()
		bootstrap.Deregister(ctx)
	}()

	coreURL := bootstrap.NewResolver("core", cfg.CoreServiceURL)
	exifURL := bootstrap.NewResolver("exif", cfg.ExifServiceURL)
	websearchURL := bootstrap.NewResolver("websearch", cfg.WebSearchServiceURL)

	toolProvider := mcpclient.NewToolProvider([]mcpclient.Peer{
		{Name: "core", Endpoint: coreURL.URL, Path: "/internal/v1/mcp", Token: cfg.ServiceToken},
		{Name: "exif", Endpoint: exifURL.URL, Path: "/exif/mcp"},
		{Name: "websearch", Endpoint: websearchURL.URL, Path: "/mcp"},
	})
	refreshCtx, stopRefresh := context.WithCancel(context.Background())
	defer stopRefresh()
	toolProvider.StartRefreshing(refreshCtx)

	chatConfig := coreclient.NewChatConfigClient(coreURL.URL, cfg.ServiceToken)

	convService := agent.NewConversationService(db)
	agentConfig := agent.AgentConfig{
		MaxTokens:             cfg.AgentMaxTokens,
		MaxToolRounds:         cfg.AgentMaxToolRounds,
		MaxConversationTokens: cfg.AgentMaxConversationTokens,
	}
	ag := agent.NewAgent(convService, toolProvider, agentConfig)

	srv := handler.NewServer(handler.Deps{
		DB:                  db,
		ConversationService: convService,
		Agent:               ag,
		AgentConfig:         agentConfig,
		ChatConfig:          chatConfig,
		ServiceToken:        cfg.ServiceToken,
		DBReady:             func() error { return database.Ready(db) },
	})

	httpSrv := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		slog.Info("assistant listening", "addr", httpSrv.Addr)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("assistant server stopped", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	slog.Info("assistant shutting down", "signal", sig.String())

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(ctx); err != nil {
		slog.Error("assistant forced shutdown", "error", err)
	}
}
