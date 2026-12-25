package config

import (
	"log"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/flashbacks/core/internal/domain"
)

// AppConfig holds all application configuration
type AppConfig struct {
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string

	ServerHost  string
	ServerPort  string
	CORSOrigins []string

	ScanWorkers int

	// OCR classifier configuration
	OCREnabled            bool
	OCRServiceURL         string
	OCRCheckInterval      int
	OCRConcurrentRequests int // Max concurrent OCR requests (default: 4)

	// Auth configuration
	BootstrapLogin      string
	BootstrapPassword   string
	SessionIdleHours    int
	SessionAbsoluteDays int
	AccountCreationMode string // "self_service" | "self_service_with_approval" | "admin_only"
	// SessionCacheTTL bounds how long an authenticated session may be served
	// from the in-memory cache before the database is consulted again
	// (default: 1m). Write paths evict the entry, so the TTL only bounds staleness
	// from out-of-band database changes.
	SessionCacheTTL time.Duration
	// SettingsCacheTTL bounds how long app/user settings may be served from the
	// in-memory cache before the database is consulted again (default: 5m).
	// Settings writes evict their entry.
	SettingsCacheTTL time.Duration

	// Thumbnail cache configuration
	ThumbnailCacheEnabled       bool
	ThumbnailCachePath          string
	ThumbnailCacheMaxSize       int
	ThumbnailCacheQuality       int
	ThumbnailCachePreloadOnScan bool

	// Background sync configuration
	BackgroundSyncEnabled bool

	// VL LLM configuration
	LlmMaxImageMegapixels float64
	// LlmModelsCacheTTL is how long a stored provider model catalog stays valid
	// before it is re-collected (default: 24h).
	LlmModelsCacheTTL time.Duration

	// Assistant service configuration (bootstrap address; discovery wins)
	AssistantServiceURL string

	// EXIF service configuration
	ExifServiceURL string

	// WebSearch service configuration
	WebSearchServiceURL string

	// Faces service configuration
	FacesServiceURL string
	// FacesClusterMode selects the clustering strategy: "auto" uses the vector
	// store when it can answer kNN queries, "store" forces it, "memory" forces
	// the all-pairs path.
	FacesClusterMode string
	// FacesClusterNeighbours caps the candidates per face in the store path.
	FacesClusterNeighbours int
	// FacesClusterTimeout bounds one clustering decision and the neighbour
	// index build (default: 10m; a large gallery needs minutes, not seconds).
	FacesClusterTimeout time.Duration
	// FacesReclusterAll discards the generated people before the next pass
	// clusters again, so a changed clustering algorithm reaches a gallery that
	// is already fully analysed. People the user named are kept (default: false).
	FacesReclusterAll bool
	// FacesBatchSize is how many images one faces-service analysis request
	// carries (default: 8). One batching degenerates to one request per photo.
	FacesBatchSize int
	// FacesBatchConcurrency is how many analysis requests may be in flight at
	// once, i.e. how many model sessions (GPUs) the job keeps busy (default: 2).
	FacesBatchConcurrency int
	// FacesAnalyzeTimeout bounds a single batch analysis request (default: 300s).
	FacesAnalyzeTimeout time.Duration
}

// LoadConfig reads configuration from environment variables
func LoadConfig() *AppConfig {
	originsStr := getEnv("CORS_ORIGINS", "http://localhost:5180")
	origins := strings.Split(originsStr, ",")
	for i := range origins {
		origins[i] = strings.TrimSpace(origins[i])
	}

	scanWorkers := runtime.NumCPU()
	if v := getEnv("SCAN_WORKERS", ""); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			scanWorkers = n
		}
	}

	facesClusterMode := getEnv("FACES_CLUSTER_MODE", "")
	if facesClusterMode == "" {
		facesClusterMode = domain.FacesClusterModeAuto
	}
	switch facesClusterMode {
	case domain.FacesClusterModeAuto, domain.FacesClusterModeStore, domain.FacesClusterModeMemory:
	default:
		log.Fatalf("invalid FACES_CLUSTER_MODE %q: must be one of %q, %q, %q",
			facesClusterMode,
			domain.FacesClusterModeAuto,
			domain.FacesClusterModeStore,
			domain.FacesClusterModeMemory)
	}

	accountCreationMode := getEnv("ACCOUNT_CREATION_MODE", domain.AccountCreationModeAdminOnly)
	switch accountCreationMode {
	case domain.AccountCreationModeSelfService, domain.AccountCreationModeSelfServiceWithApproval, domain.AccountCreationModeAdminOnly:
	default:
		log.Fatalf("invalid ACCOUNT_CREATION_MODE %q: must be one of %q, %q, %q",
			accountCreationMode,
			domain.AccountCreationModeSelfService,
			domain.AccountCreationModeSelfServiceWithApproval,
			domain.AccountCreationModeAdminOnly)
	}

	return &AppConfig{
		DBHost:                      getEnv("DB_HOST", "localhost"),
		DBPort:                      getEnv("DB_PORT", "5432"),
		DBUser:                      getEnv("DB_USER", "flashbacks"),
		DBPassword:                  getEnv("DB_PASSWORD", "postgres"),
		DBName:                      getEnv("DB_NAME", "flashbacks"),
		ServerHost:                  getEnv("SERVER_HOST", "0.0.0.0"),
		ServerPort:                  getEnv("SERVER_PORT", "5170"),
		CORSOrigins:                 origins,
		ScanWorkers:                 scanWorkers,
		OCREnabled:                  getEnv("OCR_ENABLED", "true") == "true",
		OCRServiceURL:               getEnv("OCR_SERVICE_URL", "http://localhost:5174"),
		OCRCheckInterval:            getEnvInt("OCR_CHECK_INTERVAL", 10),
		OCRConcurrentRequests:       getEnvInt("OCR_CONCURRENT_REQUESTS", 4),
		BootstrapLogin:              getEnv("BOOTSTRAP_LOGIN", "admin"),
		BootstrapPassword:           getEnv("BOOTSTRAP_PASSWORD", "admin"),
		SessionIdleHours:            getEnvInt("SESSION_IDLE_HOURS", 720),   // 30 days
		SessionAbsoluteDays:         getEnvInt("SESSION_ABSOLUTE_DAYS", 90), // 90 days
		AccountCreationMode:         accountCreationMode,
		SessionCacheTTL:             getEnvDuration("SESSION_CACHE_TTL", time.Minute),
		SettingsCacheTTL:            getEnvDuration("SETTINGS_CACHE_TTL", 5*time.Minute),
		ThumbnailCacheEnabled:       getEnv("THUMBNAIL_CACHE_ENABLED", "true") == "true",
		ThumbnailCachePath:          getEnv("THUMBNAIL_CACHE_PATH", ""),
		ThumbnailCacheMaxSize:       getEnvInt("THUMBNAIL_CACHE_MAX_SIZE", 320),
		ThumbnailCacheQuality:       getEnvInt("THUMBNAIL_CACHE_QUALITY", 80),
		ThumbnailCachePreloadOnScan: getEnv("THUMBNAIL_CACHE_PRELOAD_ON_SCAN", "true") == "true",
		BackgroundSyncEnabled:       getEnv("BACKGROUND_SYNC_ENABLED", "true") == "true",
		LlmMaxImageMegapixels:       getEnvFloat("LLM_MAX_IMAGE_MEGAPIXELS", 2.4),
		LlmModelsCacheTTL:           getEnvDuration("LLM_MODELS_CACHE_TTL", 24*time.Hour),
		AssistantServiceURL:         getEnv("ASSISTANT_SERVICE_URL", "http://localhost:5179"),
		ExifServiceURL:              getEnv("EXIF_SERVICE_URL", "http://localhost:5172"),
		WebSearchServiceURL:         getEnv("WEBSEARCH_SERVICE_URL", "http://localhost:5178"),
		FacesServiceURL:             getEnv("FACES_SERVICE_URL", "http://localhost:5173"),
		FacesBatchSize:              getEnvInt("FACES_BATCH_SIZE", 8),
		FacesBatchConcurrency:       getEnvInt("FACES_BATCH_CONCURRENCY", 2),
		FacesAnalyzeTimeout:         getEnvDuration("FACES_ANALYZE_TIMEOUT", 300*time.Second),
		FacesClusterMode:            facesClusterMode,
		FacesClusterNeighbours:      getEnvInt("FACES_CLUSTER_NEIGHBOURS", 16),
		FacesClusterTimeout:         getEnvDuration("FACES_CLUSTER_TIMEOUT", 10*time.Minute),
		FacesReclusterAll:           getEnvBool("FACES_RECLUSTER_ALL", false),
	}
}

// RegistryDefaults returns the bootstrap values the registry may override.
// Secrets are intentionally excluded and read through the secrets API.
func (c *AppConfig) RegistryDefaults() map[string]string {
	return map[string]string{
		"DB_HOST":                         c.DBHost,
		"DB_PORT":                         c.DBPort,
		"DB_USER":                         c.DBUser,
		"DB_NAME":                         c.DBName,
		"SERVER_HOST":                     c.ServerHost,
		"SERVER_PORT":                     c.ServerPort,
		"CORS_ORIGINS":                    strings.Join(c.CORSOrigins, ","),
		"SCAN_WORKERS":                    strconv.Itoa(c.ScanWorkers),
		"OCR_ENABLED":                     strconv.FormatBool(c.OCREnabled),
		"OCR_SERVICE_URL":                 c.OCRServiceURL,
		"OCR_CHECK_INTERVAL":              strconv.Itoa(c.OCRCheckInterval),
		"OCR_CONCURRENT_REQUESTS":         strconv.Itoa(c.OCRConcurrentRequests),
		"BOOTSTRAP_LOGIN":                 c.BootstrapLogin,
		"SESSION_IDLE_HOURS":              strconv.Itoa(c.SessionIdleHours),
		"SESSION_ABSOLUTE_DAYS":           strconv.Itoa(c.SessionAbsoluteDays),
		"SESSION_CACHE_TTL":               c.SessionCacheTTL.String(),
		"SETTINGS_CACHE_TTL":              c.SettingsCacheTTL.String(),
		"ACCOUNT_CREATION_MODE":           c.AccountCreationMode,
		"THUMBNAIL_CACHE_ENABLED":         strconv.FormatBool(c.ThumbnailCacheEnabled),
		"THUMBNAIL_CACHE_PATH":            c.ThumbnailCachePath,
		"THUMBNAIL_CACHE_MAX_SIZE":        strconv.Itoa(c.ThumbnailCacheMaxSize),
		"THUMBNAIL_CACHE_QUALITY":         strconv.Itoa(c.ThumbnailCacheQuality),
		"THUMBNAIL_CACHE_PRELOAD_ON_SCAN": strconv.FormatBool(c.ThumbnailCachePreloadOnScan),
		"BACKGROUND_SYNC_ENABLED":         strconv.FormatBool(c.BackgroundSyncEnabled),
		"LLM_MAX_IMAGE_MEGAPIXELS":        strconv.FormatFloat(c.LlmMaxImageMegapixels, 'f', -1, 64),
		"LLM_MODELS_CACHE_TTL":            c.LlmModelsCacheTTL.String(),
		"ASSISTANT_SERVICE_URL":           c.AssistantServiceURL,
		"EXIF_SERVICE_URL":                c.ExifServiceURL,
		"FACES_SERVICE_URL":               c.FacesServiceURL,
		"FACES_BATCH_SIZE":                strconv.Itoa(c.FacesBatchSize),
		"FACES_BATCH_CONCURRENCY":         strconv.Itoa(c.FacesBatchConcurrency),
		"FACES_ANALYZE_TIMEOUT":           c.FacesAnalyzeTimeout.String(),
		"FACES_CLUSTER_MODE":              c.FacesClusterMode,
		"FACES_CLUSTER_NEIGHBOURS":        strconv.Itoa(c.FacesClusterNeighbours),
		"FACES_CLUSTER_TIMEOUT":           c.FacesClusterTimeout.String(),
		"FACES_RECLUSTER_ALL":             strconv.FormatBool(c.FacesReclusterAll),
	}
}

// ApplyRegistry overwrites fields present in a resolved registry map.
func (c *AppConfig) ApplyRegistry(values map[string]string) {
	applyString := func(key string, target *string) {
		if value, ok := values[key]; ok {
			*target = value
		}
	}
	applyPositiveInt := func(key string, target *int) {
		if value, ok := values[key]; ok {
			if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
				*target = parsed
			}
		}
	}
	applyDuration := func(key string, target *time.Duration) {
		if value, ok := values[key]; ok {
			if parsed, err := time.ParseDuration(value); err == nil && parsed > 0 {
				*target = parsed
			}
		}
	}
	applyBool := func(key string, target *bool) {
		if value, ok := values[key]; ok {
			if parsed, err := strconv.ParseBool(value); err == nil {
				*target = parsed
			}
		}
	}
	applyFloat := func(key string, target *float64) {
		if value, ok := values[key]; ok {
			if parsed, err := strconv.ParseFloat(value, 64); err == nil && parsed > 0 {
				*target = parsed
			}
		}
	}

	applyString("DB_HOST", &c.DBHost)
	applyString("DB_PORT", &c.DBPort)
	applyString("DB_USER", &c.DBUser)
	applyString("DB_NAME", &c.DBName)
	applyString("SERVER_HOST", &c.ServerHost)
	applyString("SERVER_PORT", &c.ServerPort)
	applyString("OCR_SERVICE_URL", &c.OCRServiceURL)
	applyString("BOOTSTRAP_LOGIN", &c.BootstrapLogin)
	applyString("THUMBNAIL_CACHE_PATH", &c.ThumbnailCachePath)
	applyString("ASSISTANT_SERVICE_URL", &c.AssistantServiceURL)
	applyString("EXIF_SERVICE_URL", &c.ExifServiceURL)
	applyString("FACES_SERVICE_URL", &c.FacesServiceURL)

	if value, ok := values["CORS_ORIGINS"]; ok {
		origins := strings.Split(value, ",")
		for i := range origins {
			origins[i] = strings.TrimSpace(origins[i])
		}
		c.CORSOrigins = origins
	}

	applyPositiveInt("SCAN_WORKERS", &c.ScanWorkers)
	applyPositiveInt("OCR_CHECK_INTERVAL", &c.OCRCheckInterval)
	applyPositiveInt("OCR_CONCURRENT_REQUESTS", &c.OCRConcurrentRequests)
	applyPositiveInt("SESSION_IDLE_HOURS", &c.SessionIdleHours)
	applyPositiveInt("SESSION_ABSOLUTE_DAYS", &c.SessionAbsoluteDays)
	applyDuration("SESSION_CACHE_TTL", &c.SessionCacheTTL)
	applyDuration("SETTINGS_CACHE_TTL", &c.SettingsCacheTTL)
	applyPositiveInt("THUMBNAIL_CACHE_MAX_SIZE", &c.ThumbnailCacheMaxSize)
	applyPositiveInt("THUMBNAIL_CACHE_QUALITY", &c.ThumbnailCacheQuality)
	applyPositiveInt("FACES_BATCH_SIZE", &c.FacesBatchSize)
	applyPositiveInt("FACES_BATCH_CONCURRENCY", &c.FacesBatchConcurrency)
	applyPositiveInt("FACES_CLUSTER_NEIGHBOURS", &c.FacesClusterNeighbours)

	if value, ok := values["FACES_CLUSTER_MODE"]; ok {
		switch value {
		case domain.FacesClusterModeAuto, domain.FacesClusterModeStore, domain.FacesClusterModeMemory:
			c.FacesClusterMode = value
		}
	}

	applyBool("OCR_ENABLED", &c.OCREnabled)
	applyBool("THUMBNAIL_CACHE_ENABLED", &c.ThumbnailCacheEnabled)
	applyBool("THUMBNAIL_CACHE_PRELOAD_ON_SCAN", &c.ThumbnailCachePreloadOnScan)
	applyBool("BACKGROUND_SYNC_ENABLED", &c.BackgroundSyncEnabled)

	applyFloat("LLM_MAX_IMAGE_MEGAPIXELS", &c.LlmMaxImageMegapixels)

	if value, ok := values["LLM_MODELS_CACHE_TTL"]; ok {
		if parsed, err := time.ParseDuration(value); err == nil && parsed > 0 {
			c.LlmModelsCacheTTL = parsed
		}
	}

	if value, ok := values["FACES_ANALYZE_TIMEOUT"]; ok {
		if parsed, err := time.ParseDuration(value); err == nil && parsed > 0 {
			c.FacesAnalyzeTimeout = parsed
		}
	}

	if value, ok := values["FACES_CLUSTER_TIMEOUT"]; ok {
		if parsed, err := time.ParseDuration(value); err == nil && parsed > 0 {
			c.FacesClusterTimeout = parsed
		}
	}

	applyBool("FACES_RECLUSTER_ALL", &c.FacesReclusterAll)

	if value, ok := values["ACCOUNT_CREATION_MODE"]; ok {
		switch value {
		case domain.AccountCreationModeSelfService,
			domain.AccountCreationModeSelfServiceWithApproval,
			domain.AccountCreationModeAdminOnly:
			c.AccountCreationMode = value
		}
	}
}

// getEnvInt gets environment variable as int with a default value
func getEnvInt(key string, defaultValue int) int {
	if value, exists := os.LookupEnv(key); exists {
		if n, err := strconv.Atoi(value); err == nil {
			return n
		}
	}
	return defaultValue
}

// getEnvDuration gets environment variable as a Go duration with a default value.
// Values that do not parse as a positive duration fall back to the default.
// getEnvBool reads a boolean flag, falling back to *defaultValue* when the
// variable is unset or not a boolean.
func getEnvBool(key string, defaultValue bool) bool {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return defaultValue
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return defaultValue
	}
	return parsed
}

func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	if value, exists := os.LookupEnv(key); exists {
		if d, err := time.ParseDuration(value); err == nil && d > 0 {
			return d
		}
	}
	return defaultValue
}

// getEnvFloat gets environment variable as float64 with a default value
func getEnvFloat(key string, defaultValue float64) float64 {
	if value, exists := os.LookupEnv(key); exists {
		if n, err := strconv.ParseFloat(value, 64); err == nil && n > 0 {
			return n
		}
	}
	return defaultValue
}

// getEnv gets environment variable with a default value
func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}
