package registrybootstrap

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	registryclient "github.com/flashbacks/registry/client"
)

// fakeRegistry records the registered instance under its service name and
// counts lease heartbeats.
type fakeRegistry struct {
	mu           sync.Mutex
	serviceName  string
	instanceID   string
	instance     registryclient.Instance
	heartbeats   atomic.Int32
	registerHits atomic.Int32
}

func (f *fakeRegistry) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && len(r.URL.Path) > len("/registry/v1/services/"):
			var inst registryclient.Instance
			if err := json.NewDecoder(r.Body).Decode(&inst); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			f.mu.Lock()
			f.instance = inst
			parts := splitPath(r.URL.Path)
			if len(parts) >= 5 {
				f.serviceName = parts[3]
				f.instanceID = parts[4]
			}
			f.mu.Unlock()
			f.registerHits.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"leaseId": 42, "ttl": 3})
		case r.Method == http.MethodPost && hasSuffix(r.URL.Path, "/heartbeat"):
			f.heartbeats.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodGet:
			f.mu.Lock()
			inst := f.instance
			name := f.serviceName
			f.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			if name != "assistant" {
				_ = json.NewEncoder(w).Encode(map[string]any{"instances": []any{}})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"instances": []map[string]any{{
					"id": "assistant-staging", "host": inst.Host, "port": inst.Port,
					"basePath": inst.BasePath, "healthPath": inst.HealthPath, "version": inst.Version,
				}},
			})
		default:
			http.NotFound(w, r)
		}
	})
}

func splitPath(p string) []string {
	var parts []string
	start := 0
	for i := 0; i <= len(p); i++ {
		if i == len(p) || p[i] == '/' {
			if i > start {
				parts = append(parts, p[start:i])
			}
			start = i + 1
		}
	}
	return parts
}

func hasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

func TestRegisterAdvertisesInstance(t *testing.T) {
	reg := &fakeRegistry{}
	server := httptest.NewServer(reg.handler())
	defer server.Close()

	t.Setenv("REGISTRY_URL", server.URL)
	t.Setenv("SERVICE_NAME", "assistant")
	t.Setenv("SERVICE_ID", "assistant-staging")
	t.Setenv("SERVICE_HOST", "flashbacks-assistant-staging")
	t.Setenv("SERVICE_VERSION", "staging")

	bootstrap := FromEnv("assistant")
	defer bootstrap.Close()
	if !bootstrap.Enabled() {
		t.Fatal("expected registry integration to be enabled")
	}

	bootstrap.Register(context.Background(), "assistant", AdvertiseHost(), 5179, "/api", "/health", Version())

	reg.mu.Lock()
	serviceName := reg.serviceName
	instance := reg.instance
	reg.mu.Unlock()
	if serviceName != "assistant" {
		t.Errorf("registered under service %q, want assistant", serviceName)
	}
	if instance.Host != "flashbacks-assistant-staging" || instance.Port != 5179 {
		t.Errorf("unexpected registered host/port: %+v", instance)
	}
	if instance.BasePath != "/api" || instance.HealthPath != "/health" || instance.Version != "staging" {
		t.Errorf("unexpected registered instance metadata: %+v", instance)
	}

	// The registration is discoverable through the same client.
	client, err := registryclient.New(registryclient.Config{
		Endpoint: server.URL, ServiceName: "assistant", InstanceID: "probe",
	})
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	instances, err := client.Discover(context.Background(), "assistant")
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if len(instances) != 1 || instances[0].Port != 5179 {
		t.Errorf("unexpected discovered instances: %+v", instances)
	}
}

func TestRegisterStartsHeartbeat(t *testing.T) {
	reg := &fakeRegistry{}
	server := httptest.NewServer(reg.handler())
	defer server.Close()

	client, err := registryclient.New(registryclient.Config{
		Endpoint: server.URL, ServiceName: "assistant", InstanceID: "assistant-test", TTLSeconds: 3,
	})
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	bootstrap := &Bootstrap{client: client, ctx: context.Background(), cancel: func() {}}
	defer bootstrap.Close()

	bootstrap.Register(context.Background(), "assistant", "flashbacks-assistant", 5179, "/api", "/health", "dev")

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if reg.heartbeats.Load() > 0 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("expected a lease heartbeat after registration, got %d", reg.heartbeats.Load())
}

func TestFromEnvDisabledWithoutRegistry(t *testing.T) {
	t.Setenv("REGISTRY_URL", "")
	bootstrap := FromEnv("assistant")
	defer bootstrap.Close()
	if bootstrap.Enabled() {
		t.Error("empty REGISTRY_URL must disable registry integration")
	}
	// Resolver still answers with the bootstrap URL.
	resolver := bootstrap.NewResolver("core", "http://localhost:5170")
	if resolver.URL() != "http://localhost:5170" {
		t.Errorf("unexpected resolver URL %q", resolver.URL())
	}
}
