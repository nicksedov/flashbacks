package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"exif/internal/application"
	"exif/internal/infrastructure/config"
	"exif/internal/infrastructure/database"
	"exif/internal/infrastructure/registrybootstrap"
	"exif/internal/interfaces/handler"
	exifmcp "exif/mcp"
)

func main() {
	cfg := config.Load()

	bootstrap := registrybootstrap.FromEnv("exif")
	resolveCtx, cancelResolve := context.WithTimeout(context.Background(), 5*time.Second)
	cfg.ApplyRegistry(bootstrap.ResolveConfig(resolveCtx, "exif", cfg.RegistryDefaults()))
	if secret, ok := bootstrap.Secret(resolveCtx, "exif", "db_password"); ok {
		cfg.DBPassword = secret
	}
	cancelResolve()

	fmt.Println("EXIF Microservice")
	fmt.Println("==================")

	// Initialize database
	fmt.Println("Connecting to PostgreSQL database...")
	db, err := database.Init(cfg)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	sqlDB, _ := db.DB()
	// A close error during process shutdown is unactionable.
	defer func() { _ = sqlDB.Close() }()
	fmt.Println("Database connected successfully!")

	bootstrap.Register(context.Background(), "exif", registrybootstrap.AdvertiseHost(),
		registrybootstrap.PortInt(cfg.ServerPort, 5172), "/exif", "/exif/health", registrybootstrap.Version())
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), registrybootstrap.ShutdownTimeout)
		defer cancel()
		bootstrap.Deregister(ctx)
	}()

	// Initialize MetadataRepo
	metadataRepo := application.NewMetadataRepo(db)

	// Initialize Nominatim client
	nominatimClient := application.NewNominatimClient(nil, "")

	// Initialize exiftool pool
	poolSize := cfg.ExiftoolPoolSize
	if poolSize <= 0 {
		poolSize = application.DefaultPoolSize()
	}
	fmt.Printf("Initializing exiftool pool with %d instances...\n", poolSize)
	pool, err := application.NewExiftoolPool(poolSize)
	if err != nil {
		log.Fatalf("Failed to initialize exiftool pool: %v", err)
	}
	defer pool.Close()
	fmt.Println("exiftool pool initialized!")

	// Initialize ExifService with all dependencies
	exifSvc := application.NewExifService(pool, metadataRepo, nominatimClient)

	// Initialize GPS writer
	gpsWriter := application.NewGPSWriter()

	// Initialize MCP server
	mcpHTTPHandler := exifmcp.NewHTTPHandler(exifSvc, gpsWriter)
	fmt.Println("MCP server initialized with EXIF tools")

	// Set up Gin router with all routes
	router := handler.SetupRouter(db, exifSvc, gpsWriter)

	// Mount MCP endpoint
	router.Any("/exif/mcp", gin.WrapH(mcpHTTPHandler))

	fmt.Printf("\nStarting EXIF service on http://%s:%s\n", cfg.ServerHost, cfg.ServerPort)
	fmt.Println("REST API: /exif/*")
	fmt.Println("MCP endpoint: /exif/mcp")
	fmt.Println("Press Ctrl+C to stop")

	addr := fmt.Sprintf("%s:%s", cfg.ServerHost, cfg.ServerPort)
	srv := &http.Server{
		Addr:    addr,
		Handler: router,
	}

	// Start server in a goroutine
	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Wait for interrupt signal (SIGINT / SIGTERM)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	fmt.Printf("\nReceived signal %s, shutting down gracefully...\n", sig)

	// Graceful shutdown with a 10-second timeout
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("Server forced to shutdown: %v", err)
	}

	fmt.Println("Server stopped.")
}
