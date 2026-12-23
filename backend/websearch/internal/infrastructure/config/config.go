// Package config loads websearch service configuration from the environment.
package config

import (
	"net"
	"os"
	"strconv"
	"time"
)

// Defaults used when the environment does not override them.
const (
	DefaultHost        = "0.0.0.0"
	DefaultPort        = "5178"
	DefaultSearxngURL  = "http://searxng-core:8080"
	DefaultTimeout     = 15 * time.Second
	DefaultResultLimit = 5
)

// Config holds the websearch service configuration.
type Config struct {
	ServerHost   string
	ServerPort   string
	SearxngURL   string
	Timeout      time.Duration
	DefaultLimit int
}

// Load reads the configuration from environment variables.
func Load() *Config {
	return &Config{
		ServerHost:   getEnv("WEBSEARCH_HOST", DefaultHost),
		ServerPort:   getEnv("WEBSEARCH_PORT", DefaultPort),
		SearxngURL:   getEnv("SEARXNG_URL", DefaultSearxngURL),
		Timeout:      getEnvDuration("SEARXNG_TIMEOUT", DefaultTimeout),
		DefaultLimit: getEnvInt("WEBSEARCH_DEFAULT_LIMIT", DefaultResultLimit),
	}
}

// Addr returns the host:port the HTTP server listens on.
func (c *Config) Addr() string {
	return net.JoinHostPort(c.ServerHost, c.ServerPort)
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

func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	if value, exists := os.LookupEnv(key); exists {
		if parsed, err := time.ParseDuration(value); err == nil && parsed > 0 {
			return parsed
		}
	}
	return defaultValue
}
