package registrybootstrap

import (
	"context"
	"testing"
)

func TestFromEnvDisabledWithoutRegistryURL(t *testing.T) {
	t.Setenv("REGISTRY_URL", "")

	b := FromEnv("websearch")
	if b.Enabled() {
		t.Fatal("Enabled() = true, want false without REGISTRY_URL")
	}
	// Disabled bootstrap must stay a no-op.
	b.Register(context.Background(), "websearch", "flashbacks-websearch", 5178, "", "/health", "1.0")
	b.Deregister(context.Background())
}

func TestAdvertiseHost(t *testing.T) {
	t.Setenv("SERVICE_HOST", "flashbacks-websearch")
	if got := AdvertiseHost(); got != "flashbacks-websearch" {
		t.Errorf("AdvertiseHost() = %q, want flashbacks-websearch", got)
	}

	t.Setenv("SERVICE_HOST", "")
	if got := AdvertiseHost(); got != "localhost" {
		t.Errorf("AdvertiseHost() = %q, want localhost", got)
	}
}

func TestPortInt(t *testing.T) {
	cases := []struct {
		value string
		want  int
	}{
		{"5178", 5178},
		{"", 5178},
		{"not-a-port", 5178},
		{"0", 5178},
	}
	for _, tc := range cases {
		if got := PortInt(tc.value, 5178); got != tc.want {
			t.Errorf("PortInt(%q) = %d, want %d", tc.value, got, tc.want)
		}
	}
}

func TestVersion(t *testing.T) {
	t.Setenv("SERVICE_VERSION", "production")
	if got := Version(); got != "production" {
		t.Errorf("Version() = %q, want production", got)
	}

	t.Setenv("SERVICE_VERSION", "")
	if got := Version(); got != "dev" {
		t.Errorf("Version() = %q, want dev", got)
	}
}
