package config

import (
	"os"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	unset := []string{
		"ASSISTANT_HOST", "ASSISTANT_PORT", "DB_HOST", "DB_PORT", "DB_USER", "DB_PASSWORD",
		"DB_NAME", "CORE_SERVICE_URL", "EXIF_SERVICE_URL", "WEBSEARCH_SERVICE_URL",
		"SERVICE_TOKEN", "AGENT_MAX_TOKENS", "AGENT_MAX_TOOL_ROUNDS", "AGENT_MAX_CONVERSATION_TOKENS",
	}
	for _, key := range unset {
		t.Setenv(key, "")
		_ = os.Unsetenv(key)
	}

	cfg := Load()
	if cfg.ServerPort != DefaultPort {
		t.Errorf("expected default port %s, got %s", DefaultPort, cfg.ServerPort)
	}
	if cfg.Addr() != "0.0.0.0:5179" {
		t.Errorf("unexpected addr %s", cfg.Addr())
	}
	if cfg.CoreServiceURL != DefaultCoreServiceURL || cfg.ExifServiceURL != DefaultExifServiceURL || cfg.WebSearchServiceURL != DefaultWebSearchServiceURL {
		t.Errorf("unexpected peer defaults: %+v", cfg)
	}
	if cfg.AgentMaxConversationTokens != DefaultMaxConversationTokens {
		t.Errorf("unexpected conversation token default %d", cfg.AgentMaxConversationTokens)
	}
}

func TestLoadEnvOverrides(t *testing.T) {
	t.Setenv("ASSISTANT_PORT", "6000")
	t.Setenv("DB_HOST", "postgres")
	t.Setenv("AGENT_MAX_CONVERSATION_TOKENS", "64000")
	t.Setenv("SERVICE_TOKEN", "tok")

	cfg := Load()
	if cfg.ServerPort != "6000" || cfg.DBHost != "postgres" || cfg.AgentMaxConversationTokens != 64000 || cfg.ServiceToken != "tok" {
		t.Errorf("env overrides not applied: %+v", cfg)
	}
}

func TestApplyRegistryOverridesDefaults(t *testing.T) {
	cfg := Load()
	cfg.ApplyRegistry(map[string]string{
		"ASSISTANT_PORT":                "7000",
		"DB_HOST":                       "db",
		"AGENT_MAX_TOOL_ROUNDS":         "3",
		"AGENT_MAX_CONVERSATION_TOKENS": "9000",
		"UNKNOWN_KEY":                   "ignored",
		"SERVICE_TOKEN":                 "cannot come from plain config",
	})

	if cfg.ServerPort != "7000" {
		t.Errorf("expected registry port override, got %s", cfg.ServerPort)
	}
	if cfg.DBHost != "db" || cfg.AgentMaxToolRounds != 3 || cfg.AgentMaxConversationTokens != 9000 {
		t.Errorf("registry values not applied: %+v", cfg)
	}
	if cfg.ServiceToken == "cannot come from plain config" {
		t.Error("service token must be read from the secrets API, never plain config")
	}
}

func TestApplyRegistryIgnoresInvalidValues(t *testing.T) {
	cfg := Load()
	before := cfg.AgentMaxTokens
	cfg.ApplyRegistry(map[string]string{"AGENT_MAX_TOKENS": "not-a-number"})
	if cfg.AgentMaxTokens != before {
		t.Errorf("invalid value must not change the config: got %d, want %d", cfg.AgentMaxTokens, before)
	}
}
