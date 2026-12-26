// Package coreclient calls the core service's internal API from the assistant.
package coreclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"assistant/internal/application/chatconfig"
)

// chatConfigCacheTTL bounds how long a resolved chat configuration is reused.
const chatConfigCacheTTL = 60 * time.Second

// ChatConfigClient reads the active chat instrument from core's internal API.
type ChatConfigClient struct {
	endpoint   func() string
	token      string
	httpClient *http.Client

	mu       sync.Mutex
	cached   *chatconfig.Config
	cachedAt time.Time
}

// NewChatConfigClient creates a client for core's internal chat-config endpoint.
// endpoint resolves the core base URL (registry discovery aware).
func NewChatConfigClient(endpoint func() string, token string) *ChatConfigClient {
	return &ChatConfigClient{
		endpoint:   endpoint,
		token:      token,
		httpClient: &http.Client{Timeout: 15 * time.Second},
	}
}

// Resolve returns the active chat configuration, cached for a short time.
func (c *ChatConfigClient) Resolve(ctx context.Context) (*chatconfig.Config, error) {
	c.mu.Lock()
	if c.cached != nil && time.Since(c.cachedAt) < chatConfigCacheTTL {
		cached := *c.cached
		c.mu.Unlock()
		return &cached, nil
	}
	c.mu.Unlock()

	cfg, err := c.fetch(ctx)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	c.cached = cfg
	c.cachedAt = time.Now()
	c.mu.Unlock()
	return cfg, nil
}

func (c *ChatConfigClient) fetch(ctx context.Context) (*chatconfig.Config, error) {
	url := strings.TrimRight(c.endpoint(), "/") + "/internal/v1/llm/chat"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create chat config request: %w", err)
	}
	if c.token != "" {
		req.Header.Set("X-Service-Token", c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("core chat config request failed: %w", err)
	}
	// The body is fully consumed below; a close error is unactionable.
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		return nil, chatconfig.ErrNoInstrument
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("core chat config returned %d: %s", resp.StatusCode, string(body))
	}

	var cfg chatconfig.Config
	if err := json.NewDecoder(resp.Body).Decode(&cfg); err != nil {
		return nil, fmt.Errorf("decode chat config: %w", err)
	}
	if cfg.Provider.Name == "" || cfg.Provider.Model == "" {
		return nil, chatconfig.ErrNoInstrument
	}
	return &cfg, nil
}
