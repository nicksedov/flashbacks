// Package di provides Wire provider sets for dependency injection.
package di

import (
	"context"
	"log"
	"time"

	"github.com/flashbacks/core/internal/application/agent"
	"github.com/flashbacks/core/internal/application/auth"
	recognition "github.com/flashbacks/core/internal/application/faces"
	"github.com/flashbacks/core/internal/application/geo"
	"github.com/flashbacks/core/internal/application/imaging"
	catalog "github.com/flashbacks/core/internal/application/llm"
	"github.com/flashbacks/core/internal/application/people"
	"github.com/flashbacks/core/internal/application/thumbnail"
	"github.com/flashbacks/core/internal/domain"
	"github.com/flashbacks/core/internal/domain/repository"
	"github.com/flashbacks/core/internal/infrastructure/cache"
	"github.com/flashbacks/core/internal/infrastructure/config"
	"github.com/flashbacks/core/internal/infrastructure/database"
	"github.com/flashbacks/core/internal/infrastructure/exifclient"
	facesclient "github.com/flashbacks/core/internal/infrastructure/faces"
	"github.com/flashbacks/core/internal/infrastructure/geocoder"
	"github.com/flashbacks/core/internal/infrastructure/mcpserver"
	"github.com/flashbacks/core/internal/infrastructure/ocr"
	"github.com/flashbacks/core/internal/infrastructure/registrybootstrap"
	"github.com/flashbacks/core/internal/interfaces/handler"
	"github.com/flashbacks/core/internal/interfaces/handler/helpers"
	"github.com/flashbacks/core/internal/interfaces/i18n"
	"github.com/flashbacks/core/internal/interfaces/middleware"

	"github.com/google/wire"
	"gorm.io/gorm"
)

// ──────────────────────────────────────────────────────────────────────────────
// Core providers (infrastructure, configuration, database, i18n)
// ──────────────────────────────────────────────────────────────────────────────

// CoreSet groups fundamental infrastructure providers.
var CoreSet = wire.NewSet(
	ProvideRegistryBootstrap,
	ProvideConfig,
	ProvideDB,
	ProvideI18nService,
	ProvideSessionCache,
	ProvideAppSettingsCache,
	ProvideUserSettingsCache,
	ProvideExifClient,
	ProvideFacesClient,
	ProvideNominatimClient,
	ProvideGeolocationService,
	ProvideOcrClient,
	ProvideThumbnailConfig,
	ProvideThumbnailProvider,
	ProvideFaceThumbnailService,
	ProvideLLMFactory,
	ProvideMaxMegapixels,
	ProvideImageFileRepo,
	ProvideGalleryFolderRepo,
	ProvideLlmRepo,
	ProvideLlmCatalogRepo,
	ProvideMetadataRepo,
	ProvideOcrRepo,
	ProvideImageTagRepo,
	ProvideAppSettingsRepo,
	ProvideUserSettingsRepo,
	ProvideSyncHistoryRepo,
	ProvideScheduleRepo,
	ProvidePersonRepo,
	ProvidePersonReferenceRepo,
	ProvideFaceRepo,
)

// ProvideRegistryBootstrap creates the optional registry client for core.
func ProvideRegistryBootstrap() *registrybootstrap.Bootstrap {
	return registrybootstrap.FromEnv("core")
}

// ProvideConfig loads configuration, overlaying registry values and secrets.
func ProvideConfig(bootstrap *registrybootstrap.Bootstrap) *config.AppConfig {
	cfg := config.LoadConfig()
	if bootstrap.Enabled() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cfg.ApplyRegistry(bootstrap.ResolveConfig(ctx, "core", cfg.RegistryDefaults()))
		if secret, ok := bootstrap.Secret(ctx, "core", "db_password"); ok {
			cfg.DBPassword = secret
		}
	}
	return cfg
}

// ProvideDB initializes the database connection and runs auto-migration.
func ProvideDB(cfg *config.AppConfig) (*gorm.DB, error) {
	return database.InitDatabase(cfg)
}

// ProvideSessionCache creates the process-local cache of authenticated
// sessions, keyed by token hash. Write paths evict it explicitly.
func ProvideSessionCache(cfg *config.AppConfig) *cache.TTLCache[string, *domain.Session] {
	return cache.NewTTLCache[string, *domain.Session](cfg.SessionCacheTTL, nil)
}

// ProvideAppSettingsCache creates the cache of the app_settings singleton.
func ProvideAppSettingsCache(cfg *config.AppConfig) *cache.TTLCache[int, *domain.AppSettings] {
	return cache.NewTTLCache[int, *domain.AppSettings](cfg.SettingsCacheTTL, nil)
}

// ProvideUserSettingsCache creates the per-user settings cache.
func ProvideUserSettingsCache(cfg *config.AppConfig) *cache.TTLCache[uint, *domain.UserSettings] {
	return cache.NewTTLCache[uint, *domain.UserSettings](cfg.SettingsCacheTTL, nil)
}

// ProvideI18nService creates the i18n translation service.
func ProvideI18nService() (*i18n.Service, error) {
	return i18n.NewService()
}

// ProvideExifClient creates the EXIF service HTTP client with discovery.
func ProvideExifClient(cfg *config.AppConfig, bootstrap *registrybootstrap.Bootstrap) imaging.ExifClient {
	resolver := bootstrap.NewResolver("exif", cfg.ExifServiceURL)
	return exifclient.NewHTTPExifClientWithProvider(resolver.URL)
}

// ProvideFacesClient creates the faces service HTTP client with discovery.
func ProvideFacesClient(cfg *config.AppConfig, bootstrap *registrybootstrap.Bootstrap) facesclient.Client {
	resolver := bootstrap.NewResolver("faces", cfg.FacesServiceURL)
	return facesclient.NewClientWithProvider(resolver.URL)
}

// ProvideNominatimClient creates the Nominatim geocoding client.
func ProvideNominatimClient() *geocoder.NominatimClient {
	return geocoder.NewNominatimClient(nil, "")
}

// ProvideGeolocationService creates the geolocation service backed by Nominatim.
func ProvideGeolocationService(db *gorm.DB, nominatim *geocoder.NominatimClient) *geocoder.GeolocationService {
	return geocoder.NewGeolocationService(db, nominatim)
}

// ProvideOcrClient creates the OCR classifier client (nil if OCR is disabled).
func ProvideOcrClient(cfg *config.AppConfig, bootstrap *registrybootstrap.Bootstrap) ocr.Client {
	if cfg.OCREnabled {
		resolver := bootstrap.NewResolver("ocr", cfg.OCRServiceURL)
		return ocr.NewClientWithProvider(resolver.URL)
	}
	return nil
}

// ProvideMaxMegapixels extracts the LLM max image megapixels from config.
func ProvideMaxMegapixels(cfg *config.AppConfig) float64 {
	return cfg.LlmMaxImageMegapixels
}

// ProvideThumbnailConfig builds the thumbnail service configuration.
func ProvideThumbnailConfig(db *gorm.DB, cfg *config.AppConfig) *thumbnail.Config {
	cachePath := cfg.ThumbnailCachePath
	if cachePath == "" {
		var appSettings domain.AppSettings
		if result := db.First(&appSettings, 1); result.Error == nil && appSettings.ThumbnailCachePath != "" {
			cachePath = appSettings.ThumbnailCachePath
		}
	}
	return &thumbnail.Config{
		CacheDir:      cachePath,
		MaxSize:       cfg.ThumbnailCacheMaxSize,
		Quality:       cfg.ThumbnailCacheQuality,
		Enabled:       cfg.ThumbnailCacheEnabled,
		Format:        "webp",
		PreloadOnScan: cfg.ThumbnailCachePreloadOnScan,
	}
}

// ProvideThumbnailProvider creates the thumbnail service as a ThumbnailProvider.
func ProvideThumbnailProvider(tcConfig *thumbnail.Config) thumbnail.ThumbnailProvider {
	svc, err := thumbnail.NewService(tcConfig)
	if err != nil {
		log.Printf("Failed to initialize thumbnail cache: %v", err)
		return nil
	}
	return svc
}

// ProvideFaceThumbnailService creates the face thumbnail service. A failure to
// initialize the face cache is logged and tolerated (returning a nil service)
// rather than aborting startup: the photo thumbnail provider behaves the same,
// and a face-thumbnail cache problem must never crash the whole core service.
// Callers must nil-check the returned service before use.
func ProvideFaceThumbnailService(tcConfig *thumbnail.Config) *thumbnail.FaceThumbnailService {
	faceCfg := &thumbnail.FaceThumbnailConfig{
		CacheDir: tcConfig.CacheDir,
		MaxSize:  tcConfig.MaxSize,
		Quality:  tcConfig.Quality,
		Enabled:  tcConfig.Enabled,
		Format:   tcConfig.Format,
	}
	svc, err := thumbnail.NewFaceThumbnailService(faceCfg)
	if err != nil {
		log.Printf("Failed to initialize face thumbnail cache: %v", err)
		return nil
	}
	if err := svc.Start(); err != nil {
		log.Printf("Failed to start face thumbnail cache: %v", err)
		return nil
	}
	return svc
}

// ProvideLLMFactory creates the LLM client factory.
func ProvideLLMFactory(db *gorm.DB, maxMegapixels float64) *helpers.LLMFactory {
	return helpers.NewLLMFactory(db, maxMegapixels)
}

// ──────────────────────────────────────────────────────────────────────────────
// Repository providers (data access layer)
// ──────────────────────────────────────────────────────────────────────────────

// ProvideImageFileRepo creates the image file repository.
func ProvideImageFileRepo(db *gorm.DB) repository.ImageFileRepository {
	return repository.NewImageFileRepository(db)
}

// ProvideGalleryFolderRepo creates the gallery folder repository.
func ProvideGalleryFolderRepo(db *gorm.DB) repository.GalleryFolderRepository {
	return repository.NewGalleryFolderRepository(db)
}

// ProvideLlmRepo creates the LLM repository.
func ProvideLlmRepo(db *gorm.DB) repository.LlmRepository {
	return repository.NewLlmRepository(db)
}

// ProvideLlmCatalogRepo creates the LLM model catalog repository.
func ProvideLlmCatalogRepo(db *gorm.DB) repository.LlmCatalogRepository {
	return repository.NewLlmCatalogRepository(db)
}

// ProvideMetadataRepo creates the image metadata repository.
func ProvideMetadataRepo(db *gorm.DB) repository.MetadataRepository {
	return repository.NewMetadataRepository(db)
}

// ProvideOcrRepo creates the OCR data repository.
func ProvideOcrRepo(db *gorm.DB) repository.OcrRepository {
	return repository.NewOcrRepository(db)
}

// ProvideImageTagRepo creates the image tag repository.
func ProvideImageTagRepo(db *gorm.DB) repository.ImageTagRepository {
	return repository.NewImageTagRepository(db)
}

// ProvideAppSettingsRepo creates the app settings repository.
func ProvideAppSettingsRepo(db *gorm.DB, settings *cache.TTLCache[int, *domain.AppSettings]) repository.AppSettingsRepository {
	return repository.NewAppSettingsRepository(db, settings)
}

// ProvideScheduleRepo creates the unified job schedule repository.
func ProvideScheduleRepo(db *gorm.DB) repository.ScheduleRepository {
	return repository.NewScheduleRepository(db)
}

// ProvidePersonRepo creates the person repository.
func ProvidePersonRepo(db *gorm.DB) repository.PersonRepository {
	return repository.NewPersonRepository(db)
}

// ProvidePersonReferenceRepo creates the person exemplar repository.
func ProvidePersonReferenceRepo(db *gorm.DB) repository.PersonReferenceRepository {
	return repository.NewPersonReferenceRepository(db)
}

// ProvideFaceRepo creates the face repository.
func ProvideFaceRepo(db *gorm.DB) repository.FaceRepository {
	return repository.NewFaceRepository(db)
}

// ProvideUserSettingsRepo creates the user settings repository.
func ProvideUserSettingsRepo(db *gorm.DB, settings *cache.TTLCache[uint, *domain.UserSettings]) repository.UserSettingsRepository {
	return repository.NewUserSettingsRepository(db, settings)
}

// ProvideSyncHistoryRepo creates the sync history repository.
func ProvideSyncHistoryRepo(db *gorm.DB) repository.SyncHistoryRepository {
	return repository.NewSyncHistoryRepository(db)
}

// ──────────────────────────────────────────────────────────────────────────────
// Application service providers (scanning, OCR, LLM, background, thumbnail)
// ──────────────────────────────────────────────────────────────────────────────

// AppSet groups business-logic service providers.
var AppSet = wire.NewSet(
	ProvideScanManager,
	ProvideOcrManager,
	ProvideLlmOcrService,
	ProvideLlmCatalogService,
	ProvideBackgroundSyncManager,
	ProvideGpsBatchJobService,
	ProvideTagScanManager,
	ProvideEmbeddingBackfillManager,
	ProvideFaceRecognitionManager,
	ProvideFaceNeighbours,
	ProvideFaceIndexMaintainer,
	ProvideClusterStorage,
	ProvideGalleryAccess,
	ProvideSettingsLoader,
	ProvideFileMover,
	ProvideThumbnailBatch,
)

// ProvideScanManager creates the scan manager.
func ProvideScanManager(db *gorm.DB, cfg *config.AppConfig) *imaging.ScanManager {
	return imaging.NewScanManager(db, cfg.ScanWorkers)
}

// ProvideOcrManager creates the OCR manager (nil if OCR is disabled).
func ProvideOcrManager(db *gorm.DB, ocrClient ocr.Client, cfg *config.AppConfig) *imaging.OcrManager {
	if cfg.OCREnabled && ocrClient != nil {
		ocrWorkers := cfg.OCRConcurrentRequests
		var appSettings domain.AppSettings
		if result := db.First(&appSettings, 1); result.Error == nil && appSettings.OcrConcurrentRequests > 0 {
			ocrWorkers = appSettings.OcrConcurrentRequests
		}
		return imaging.NewOcrManager(db, ocrClient, ocrWorkers)
	}
	return nil
}

// ProvideLlmOcrService creates the LLM-based OCR service.
func ProvideLlmOcrService(db *gorm.DB) *imaging.LlmOcrService {
	return imaging.NewLlmOcrService(db)
}

// ProvideLlmCatalogService creates the authoritative LLM model catalog service.
func ProvideLlmCatalogService(store repository.LlmCatalogRepository, cfg *config.AppConfig) *catalog.Service {
	lister := catalog.NewClientLister(cfg.LlmMaxImageMegapixels)
	return catalog.NewService(store, lister, catalog.Config{TTL: cfg.LlmModelsCacheTTL})
}

// ProvideBackgroundSyncManager creates the background sync manager.
func ProvideBackgroundSyncManager(
	db *gorm.DB,
	thumbnailService thumbnail.ThumbnailProvider,
	geolocationService *geocoder.GeolocationService,
	exifClient imaging.ExifClient,
) *imaging.BackgroundSyncManager {
	return imaging.NewBackgroundSyncManager(db, thumbnailService, geolocationService, exifClient)
}

// ProvideGpsBatchJobService creates the server-side batch GPS job service.
// The geolocation service resolves location names once per job; it may be nil
// (jobs then run without names).
func ProvideGpsBatchJobService(
	imageFileRepo repository.ImageFileRepository,
	metadataRepo repository.MetadataRepository,
	exifClient imaging.ExifClient,
	settingsLoader *helpers.SettingsLoader,
	geolocationService *geocoder.GeolocationService,
) *imaging.GpsBatchJobService {
	var resolver imaging.GPSJobResolver
	if geolocationService != nil {
		resolver = geolocationService
	}
	return imaging.NewGpsBatchJobService(imageFileRepo, metadataRepo, exifClient, settingsLoader, resolver)
}

// ProvideTagScanManager creates the tag scan manager.
func ProvideTagScanManager(
	db *gorm.DB,
	llmOcrService *imaging.LlmOcrService,
	maxMegapixels float64,
) *imaging.TagScanManager {
	return imaging.NewTagScanManager(db, llmOcrService, maxMegapixels)
}

// ProvideEmbeddingBackfillManager creates the embedding backfill manager.
func ProvideEmbeddingBackfillManager(db *gorm.DB) *imaging.EmbeddingBackfillManager {
	return imaging.NewEmbeddingBackfillManager(db)
}

// ProvideFaceRecognitionManager creates the face recognition manager with the
// configured batching and clustering options.
func ProvideFaceRecognitionManager(
	db *gorm.DB,
	client facesclient.Client,
	neighbours recognition.NeighbourSource,
	indexes recognition.IndexMaintainer,
	personRefs repository.PersonReferenceRepository,
	cfg *config.AppConfig,
) *recognition.Manager {
	return recognition.NewManagerWithDependencies(db, client, recognition.Dependencies{
		Neighbours:       neighbours,
		Indexes:          indexes,
		PersonReferences: personRefs,
	}, recognition.Options{
		BatchSize:         cfg.FacesBatchSize,
		BatchConcurrency:  cfg.FacesBatchConcurrency,
		AnalyzeTimeout:    cfg.FacesAnalyzeTimeout,
		ClusterMode:       cfg.FacesClusterMode,
		ClusterNeighbours: cfg.FacesClusterNeighbours,
		ClusterTimeout:    cfg.FacesClusterTimeout,
		ReclusterAll:      cfg.FacesReclusterAll,
	})
}

// ProvideFaceNeighbours creates the pgvector-backed face neighbour source.
func ProvideFaceNeighbours(db *gorm.DB) recognition.NeighbourSource {
	return database.NewFaceNeighbours(db)
}

// ProvideFaceIndexMaintainer creates the maintainer of the face neighbour index.
func ProvideFaceIndexMaintainer(db *gorm.DB) recognition.IndexMaintainer {
	return database.NewFaceNeighbours(db)
}

// ProvideClusterStorage creates the geo-cluster storage.
func ProvideClusterStorage() *geo.ClusterStorage {
	return geo.NewClusterStorage()
}

// ProvideGalleryAccess creates the gallery path validator.
func ProvideGalleryAccess(db *gorm.DB) *helpers.GalleryAccess {
	return helpers.NewGalleryAccess(db)
}

// ProvideSettingsLoader creates the settings loader.
func ProvideSettingsLoader(db *gorm.DB) *helpers.SettingsLoader {
	return helpers.NewSettingsLoader(db)
}

// ProvideFileMover creates the file mover helper.
func ProvideFileMover(db *gorm.DB) *helpers.FileMover {
	return helpers.NewFileMover(db)
}

// ProvideThumbnailBatch creates the thumbnail batch generator.
func ProvideThumbnailBatch(provider thumbnail.ThumbnailProvider) *helpers.ThumbnailBatch {
	return helpers.NewThumbnailBatch(provider)
}

// ──────────────────────────────────────────────────────────────────────────────
// Authentication providers (session, bootstrap, rate limiting, middleware)
// ──────────────────────────────────────────────────────────────────────────────

// AuthSet groups authentication-related providers.
var AuthSet = wire.NewSet(
	ProvideSessionConfig,
	ProvideSessionRepository,
	ProvideBootstrapService,
	ProvideLoginRateLimiter,
	ProvideRegisterRateLimiter,
	ProvideAuthService,
	ProvideUserService,
	ProvideAuthMiddleware,
	ProvideCSRFProtection,
	ProvideAuthHandlers,
	ProvideSessionCleanupJob,
)

// ProvideSessionConfig creates the session configuration from app config.
func ProvideSessionConfig(cfg *config.AppConfig) *auth.SessionConfig {
	return &auth.SessionConfig{
		IdleTimeout:     time.Duration(cfg.SessionIdleHours) * time.Hour,
		AbsoluteTimeout: time.Duration(cfg.SessionAbsoluteDays) * 24 * time.Hour,
		CookieMaxAge:    cfg.SessionIdleHours * 60 * 60,
		TokenLength:     64,
	}
}

// ProvideSessionRepository creates the session repository.
func ProvideSessionRepository(
	db *gorm.DB,
	sessionConfig *auth.SessionConfig,
	sessions *cache.TTLCache[string, *domain.Session],
) *auth.SessionRepository {
	return auth.NewSessionRepository(db, sessionConfig, sessions)
}

// ProvideBootstrapService creates the bootstrap service.
func ProvideBootstrapService(db *gorm.DB, cfg *config.AppConfig) *auth.BootstrapService {
	return auth.NewBootstrapService(db, cfg.BootstrapLogin, cfg.BootstrapPassword)
}

// LoginLimiter and RegisterLimiter are distinct Wire types for the two rate
// limiters that share the *auth.LoginRateLimiter implementation.
type LoginLimiter struct {
	*auth.LoginRateLimiter
}

type RegisterLimiter struct {
	*auth.LoginRateLimiter
}

// ProvideLoginRateLimiter creates the login rate limiter.
func ProvideLoginRateLimiter() LoginLimiter {
	return LoginLimiter{auth.NewLoginRateLimiter(10, 15*time.Minute, 30*time.Minute)}
}

// ProvideRegisterRateLimiter creates the registration rate limiter (per IP).
func ProvideRegisterRateLimiter() RegisterLimiter {
	return RegisterLimiter{auth.NewLoginRateLimiter(10, 15*time.Minute, 30*time.Minute)}
}

// ProvideAuthService creates the authentication service.
func ProvideAuthService(
	db *gorm.DB,
	bootstrap *auth.BootstrapService,
	sessionRepo *auth.SessionRepository,
	loginLimiter LoginLimiter,
	registerLimiter RegisterLimiter,
	cfg *config.AppConfig,
) *auth.AuthService {
	return auth.NewAuthService(db, bootstrap, sessionRepo, loginLimiter.LoginRateLimiter, registerLimiter.LoginRateLimiter, cfg.AccountCreationMode)
}

// ProvideUserService creates the user service.
func ProvideUserService(db *gorm.DB, sessionRepo *auth.SessionRepository) *auth.UserService {
	return auth.NewUserService(db, sessionRepo)
}

// ProvideAuthMiddleware creates the authentication middleware.
func ProvideAuthMiddleware(
	sessionRepo *auth.SessionRepository,
	authService *auth.AuthService,
	i18nSvc *i18n.Service,
) *middleware.AuthMiddleware {
	return middleware.NewAuthMiddleware(sessionRepo, authService, i18nSvc)
}

// ProvideCSRFProtection creates the CSRF protection middleware.
func ProvideCSRFProtection(i18nSvc *i18n.Service) *middleware.CSRFProtection {
	return middleware.NewCSRFProtection(i18nSvc)
}

// ProvideAuthHandlers creates the auth HTTP handlers.
func ProvideAuthHandlers(
	authService *auth.AuthService,
	bootstrap *auth.BootstrapService,
	userService *auth.UserService,
	sessionRepo *auth.SessionRepository,
	db *gorm.DB,
	i18nSvc *i18n.Service,
) *handler.AuthHandlers {
	return handler.NewAuthHandlers(authService, bootstrap, userService, sessionRepo, db, i18nSvc)
}

// ProvideSessionCleanupJob creates the session cleanup background job.
func ProvideSessionCleanupJob(sessionRepo *auth.SessionRepository) *auth.SessionCleanupJob {
	return auth.NewSessionCleanupJob(sessionRepo, 1*time.Hour)
}

// ──────────────────────────────────────────────────────────────────────────────
// Agent providers (EXIF agent, WebSearch agent, MCP server, conversation, AI agent)
// ──────────────────────────────────────────────────────────────────────────────

// AgentSet groups AI agent-related providers.
var AgentSet = wire.NewSet(
	ProvideExifBackupDir,
	ProvideExifAgent,
	ProvideWebSearchAgent,
	ProvideMCPServer,
	ProvideConversationService,
	ProvideAgentConfig,
	ProvideAgent,
)

// ProvideExifBackupDir reads the EXIF backup directory from AppSettings.
func ProvideExifBackupDir(db *gorm.DB) string {
	var appSettings domain.AppSettings
	if result := db.First(&appSettings, 1); result.Error == nil && appSettings.ExifBackupDir != "" {
		return appSettings.ExifBackupDir
	}
	return ""
}

// ProvideExifAgent creates the EXIF sub-agent with discovery-resolved URL.
func ProvideExifAgent(cfg *config.AppConfig, backupDir string, bootstrap *registrybootstrap.Bootstrap) *agent.ExifAgent {
	resolver := bootstrap.NewResolver("exif", cfg.ExifServiceURL)
	return agent.NewExifAgent(resolver.URL(), backupDir)
}

// ProvideWebSearchAgent creates the WebSearch sub-agent with discovery-resolved URL.
func ProvideWebSearchAgent(cfg *config.AppConfig, bootstrap *registrybootstrap.Bootstrap) *agent.WebSearchAgent {
	resolver := bootstrap.NewResolver("websearch", cfg.WebSearchServiceURL)
	return agent.NewWebSearchAgent(resolver.URL())
}

// ProvideMCPServer creates the MCP server with all registered tools.
func ProvideMCPServer(
	db *gorm.DB,
	llmFactory *helpers.LLMFactory,
	llmOcrService *imaging.LlmOcrService,
	maxMegapixels float64,
	embeddingBackfill *imaging.EmbeddingBackfillManager,
	exifAgent *agent.ExifAgent,
	webSearchAgent *agent.WebSearchAgent,
) *mcpserver.FlashbacksMCPServer {
	return mcpserver.NewFlashbacksMCPServer(db, llmFactory, llmOcrService, maxMegapixels, embeddingBackfill, exifAgent, webSearchAgent)
}

// ProvideConversationService creates the conversation persistence service.
func ProvideConversationService(db *gorm.DB) *agent.ConversationService {
	return agent.NewConversationService(db)
}

// ProvideAgentConfig creates the agent configuration.
func ProvideAgentConfig(cfg *config.AppConfig) agent.AgentConfig {
	agCfg := agent.DefaultAgentConfig()
	agCfg.MaxConversationTokens = cfg.AgentMaxConversationTokens
	return agCfg
}

// ProvideAgent creates the AI agent.
func ProvideAgent(
	convService *agent.ConversationService,
	mcpSrv *mcpserver.FlashbacksMCPServer,
	agCfg agent.AgentConfig,
) *agent.Agent {
	return agent.NewAgent(convService, mcpSrv, agCfg)
}

// ──────────────────────────────────────────────────────────────────────────────
// Handler provider (Server and its dependencies)
// ──────────────────────────────────────────────────────────────────────────────

// HandlerSet groups HTTP handler providers.
var HandlerSet = wire.NewSet(
	ProvidePeopleCatalog,
	wire.Struct(new(handler.ServerDeps), "*"),
	ProvideServer,
)

// ProvidePeopleCatalog creates the catalog service behind the people/faces
// mutation endpoints.
func ProvidePeopleCatalog(
	db *gorm.DB,
	persons repository.PersonRepository,
	faces repository.FaceRepository,
	references repository.PersonReferenceRepository,
	images repository.ImageFileRepository,
) *people.Catalog {
	return people.NewCatalog(db, persons, faces, references, images)
}

// ProvideServer creates the HTTP server from its dependency struct.
func ProvideServer(deps handler.ServerDeps) *handler.Server {
	return handler.NewServer(deps)
}

// ──────────────────────────────────────────────────────────────────────────────
// Application aggregate (combines all sets for the injector)
// ──────────────────────────────────────────────────────────────────────────────

// ApplicationSet is the top-level provider set combining all sub-sets.
var ApplicationSet = wire.NewSet(
	CoreSet,
	AppSet,
	AuthSet,
	AgentSet,
	HandlerSet,
)
