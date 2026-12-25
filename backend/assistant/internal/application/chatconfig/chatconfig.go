// Package chatconfig defines the chat LLM configuration the assistant obtains
// from the core service's internal API.
package chatconfig

import (
	"context"
	"errors"
)

// ErrNoInstrument is returned when core has no chat-capable provider configured.
var ErrNoInstrument = errors.New("no chat-capable provider configured")

// Provider is the active chat provider configuration returned by core.
type Provider struct {
	Alias  string `json:"alias"`
	Name   string `json:"name"`
	APIURL string `json:"apiUrl"`
	APIKey string `json:"apiKey"`
	Model  string `json:"model"`
}

// Config is the resolved chat instrument and the model's token budget.
type Config struct {
	Provider  Provider `json:"provider"`
	MaxTokens int      `json:"maxTokens"`
}

// Resolver returns the current chat configuration.
type Resolver interface {
	Resolve(ctx context.Context) (*Config, error)
}
