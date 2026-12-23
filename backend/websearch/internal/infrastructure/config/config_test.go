package config

import (
	"testing"
	"time"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"WEBSEARCH_HOST",
		"WEBSEARCH_PORT",
		"SEARXNG_URL",
		"SEARXNG_TIMEOUT",
		"WEBSEARCH_DEFAULT_LIMIT",
	} {
		t.Setenv(key, "")
	}
}

func TestLoadDefaults(t *testing.T) {
	clearEnv(t)

	cfg := Load()

	if cfg.ServerHost != DefaultHost {
		t.Errorf("ServerHost = %q, want %q", cfg.ServerHost, DefaultHost)
	}
	if cfg.ServerPort != DefaultPort {
		t.Errorf("ServerPort = %q, want %q", cfg.ServerPort, DefaultPort)
	}
	if cfg.SearxngURL != DefaultSearxngURL {
		t.Errorf("SearxngURL = %q, want %q", cfg.SearxngURL, DefaultSearxngURL)
	}
	if cfg.Timeout != DefaultTimeout {
		t.Errorf("Timeout = %s, want %s", cfg.Timeout, DefaultTimeout)
	}
	if cfg.DefaultLimit != DefaultResultLimit {
		t.Errorf("DefaultLimit = %d, want %d", cfg.DefaultLimit, DefaultResultLimit)
	}
	if cfg.Addr() != "0.0.0.0:5178" {
		t.Errorf("Addr() = %q, want 0.0.0.0:5178", cfg.Addr())
	}
}

func TestLoadOverrides(t *testing.T) {
	clearEnv(t)
	t.Setenv("WEBSEARCH_HOST", "127.0.0.1")
	t.Setenv("WEBSEARCH_PORT", "6000")
	t.Setenv("SEARXNG_URL", "http://searxng:9999")
	t.Setenv("SEARXNG_TIMEOUT", "3s")
	t.Setenv("WEBSEARCH_DEFAULT_LIMIT", "9")

	cfg := Load()

	if cfg.ServerHost != "127.0.0.1" || cfg.ServerPort != "6000" {
		t.Errorf("host:port = %s:%s, want 127.0.0.1:6000", cfg.ServerHost, cfg.ServerPort)
	}
	if cfg.SearxngURL != "http://searxng:9999" {
		t.Errorf("SearxngURL = %q", cfg.SearxngURL)
	}
	if cfg.Timeout != 3*time.Second {
		t.Errorf("Timeout = %s, want 3s", cfg.Timeout)
	}
	if cfg.DefaultLimit != 9 {
		t.Errorf("DefaultLimit = %d, want 9", cfg.DefaultLimit)
	}
}

func TestLoadIgnoresInvalidValues(t *testing.T) {
	clearEnv(t)
	t.Setenv("SEARXNG_TIMEOUT", "soon")
	t.Setenv("WEBSEARCH_DEFAULT_LIMIT", "-4")

	cfg := Load()

	if cfg.Timeout != DefaultTimeout {
		t.Errorf("Timeout = %s, want default %s", cfg.Timeout, DefaultTimeout)
	}
	if cfg.DefaultLimit != DefaultResultLimit {
		t.Errorf("DefaultLimit = %d, want default %d", cfg.DefaultLimit, DefaultResultLimit)
	}
}
