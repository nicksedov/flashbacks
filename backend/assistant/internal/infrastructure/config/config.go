// Package config loads the assistant service configuration.
package config

import (
	"net"
	"os"
	"strconv"
)

// Defaults used when neither the environment nor the registry provides a value.
const (
	DefaultHost                  = "0.0.0.0"
	DefaultPort                  = "5179"
	DefaultDBHost                = "localhost"
	DefaultDBPort                = "5432"
	DefaultDBUser                = "flashbacks"
	DefaultDBName                = "flashbacks"
	DefaultCoreServiceURL        = "http://localhost:5170"
	DefaultExifServiceURL        = "http://localhost:5172"
	DefaultWebSearchServiceURL   = "http://localhost:5178"
	DefaultMaxTokens             = 8000
	DefaultMaxToolRounds         = 10
	DefaultMaxConversationTokens = 128000
)

// Config holds the assistant service configuration.
type Config struct {
	ServerHost string
	ServerPort string

	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string

	// Peer bootstrap addresses. Discovery overrides them while the registry
	// answers; they are the fallback when it cannot.
	CoreServiceURL      string
	ExifServiceURL      string
	WebSearchServiceURL string

	// ServiceToken authenticates the internal API between core and the
	// assistant. Read from the registry secret service_token.
	ServiceToken string

	AgentMaxTokens             int
	AgentMaxToolRounds         int
	AgentMaxConversationTokens int
}

// Load reads the configuration from environment variables.
func Load() *Config {
	return &Config{
		ServerHost:                 getEnv("ASSISTANT_HOST", DefaultHost),
		ServerPort:                 getEnv("ASSISTANT_PORT", DefaultPort),
		DBHost:                     getEnv("DB_HOST", DefaultDBHost),
		DBPort:                     getEnv("DB_PORT", DefaultDBPort),
		DBUser:                     getEnv("DB_USER", DefaultDBUser),
		DBPassword:                 getEnv("DB_PASSWORD", ""),
		DBName:                     getEnv("DB_NAME", DefaultDBName),
		CoreServiceURL:             getEnv("CORE_SERVICE_URL", DefaultCoreServiceURL),
		ExifServiceURL:             getEnv("EXIF_SERVICE_URL", DefaultExifServiceURL),
		WebSearchServiceURL:        getEnv("WEBSEARCH_SERVICE_URL", DefaultWebSearchServiceURL),
		ServiceToken:               getEnv("SERVICE_TOKEN", ""),
		AgentMaxTokens:             getEnvInt("AGENT_MAX_TOKENS", DefaultMaxTokens),
		AgentMaxToolRounds:         getEnvInt("AGENT_MAX_TOOL_ROUNDS", DefaultMaxToolRounds),
		AgentMaxConversationTokens: getEnvInt("AGENT_MAX_CONVERSATION_TOKENS", DefaultMaxConversationTokens),
	}
}

// RegistryDefaults returns the keys the registry may override.
func (c *Config) RegistryDefaults() map[string]string {
	return map[string]string{
		"ASSISTANT_HOST":                c.ServerHost,
		"ASSISTANT_PORT":                c.ServerPort,
		"DB_HOST":                       c.DBHost,
		"DB_PORT":                       c.DBPort,
		"DB_USER":                       c.DBUser,
		"DB_NAME":                       c.DBName,
		"CORE_SERVICE_URL":              c.CoreServiceURL,
		"EXIF_SERVICE_URL":              c.ExifServiceURL,
		"WEBSEARCH_SERVICE_URL":         c.WebSearchServiceURL,
		"AGENT_MAX_TOKENS":              strconv.Itoa(c.AgentMaxTokens),
		"AGENT_MAX_TOOL_ROUNDS":         strconv.Itoa(c.AgentMaxToolRounds),
		"AGENT_MAX_CONVERSATION_TOKENS": strconv.Itoa(c.AgentMaxConversationTokens),
	}
}

// ApplyRegistry applies resolved registry values to the configuration.
// Unknown keys are ignored.
func (c *Config) ApplyRegistry(values map[string]string) {
	for key, value := range values {
		if value == "" {
			continue
		}
		switch key {
		case "ASSISTANT_HOST":
			c.ServerHost = value
		case "ASSISTANT_PORT":
			c.ServerPort = value
		case "DB_HOST":
			c.DBHost = value
		case "DB_PORT":
			c.DBPort = value
		case "DB_USER":
			c.DBUser = value
		case "DB_NAME":
			c.DBName = value
		case "CORE_SERVICE_URL":
			c.CoreServiceURL = value
		case "EXIF_SERVICE_URL":
			c.ExifServiceURL = value
		case "WEBSEARCH_SERVICE_URL":
			c.WebSearchServiceURL = value
		case "AGENT_MAX_TOKENS":
			applyPositiveInt(value, &c.AgentMaxTokens)
		case "AGENT_MAX_TOOL_ROUNDS":
			applyPositiveInt(value, &c.AgentMaxToolRounds)
		case "AGENT_MAX_CONVERSATION_TOKENS":
			applyPositiveInt(value, &c.AgentMaxConversationTokens)
		}
	}
}

// Addr returns the host:port the HTTP server listens on.
func (c *Config) Addr() string {
	return net.JoinHostPort(c.ServerHost, c.ServerPort)
}

func applyPositiveInt(value string, target *int) {
	if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
		*target = parsed
	}
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists && value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value, exists := os.LookupEnv(key); exists {
		if parsed, err := strconv.Atoi(value); err == nil && parsed > 0 {
			return parsed
		}
	}
	return defaultValue
}
