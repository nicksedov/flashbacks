// Package application holds the web-search logic of the websearch service.
package application

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultResultLimit is used when the caller does not ask for a specific count.
const DefaultResultLimit = 5

// MaxResultLimit caps how many hits a single search may request.
const MaxResultLimit = 20

// maxResponseBytes bounds the SearXNG response body so a misbehaving instance
// cannot exhaust memory.
const maxResponseBytes = 4 << 20

// SearchResult is a single SearXNG search hit.
type SearchResult struct {
	Title   string `json:"title"`
	URL     string `json:"url"`
	Snippet string `json:"snippet"`
	Engine  string `json:"engine,omitempty"`
}

// SearchOptions narrows a SearXNG query.
type SearchOptions struct {
	Limit      int
	Language   string
	Categories string
	TimeRange  string
}

// SearxngClient calls the SearXNG JSON search API.
type SearxngClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewSearxngClient builds a client for baseURL (e.g. http://searxng-core:8080).
func NewSearxngClient(baseURL string, timeout time.Duration) *SearxngClient {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &SearxngClient{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: timeout},
	}
}

// BaseURL returns the SearXNG base address this client talks to.
func (c *SearxngClient) BaseURL() string {
	return c.baseURL
}

// Search runs a query against SearXNG and returns at most the requested hits.
func (c *SearxngClient) Search(ctx context.Context, query string, opts SearchOptions) ([]SearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("search query must not be empty")
	}
	if c.baseURL == "" {
		return nil, fmt.Errorf("searxng URL is not configured")
	}

	limit := opts.Limit
	if limit <= 0 {
		limit = DefaultResultLimit
	}
	if limit > MaxResultLimit {
		limit = MaxResultLimit
	}

	endpoint, err := url.Parse(c.baseURL + "/search")
	if err != nil {
		return nil, fmt.Errorf("invalid searxng URL %q: %w", c.baseURL, err)
	}
	params := endpoint.Query()
	params.Set("q", query)
	params.Set("format", "json")
	if opts.Language != "" {
		params.Set("language", opts.Language)
	}
	if opts.Categories != "" {
		params.Set("categories", opts.Categories)
	}
	if opts.TimeRange != "" {
		params.Set("time_range", opts.TimeRange)
	}
	endpoint.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("build searxng request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("searxng request failed: %w", err)
	}
	// A close error on an already-read response body is unactionable here.
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("searxng refused the JSON API (%s): add `json` to search.formats in the SearXNG settings.yml", resp.Status)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("searxng returned %s", resp.Status)
	}

	var payload struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Content string `json:"content"`
			Engine  string `json:"engine"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode searxng response: %w", err)
	}

	results := make([]SearchResult, 0, min(limit, len(payload.Results)))
	for _, hit := range payload.Results {
		if len(results) == limit {
			break
		}
		results = append(results, SearchResult{
			Title:   strings.TrimSpace(hit.Title),
			URL:     hit.URL,
			Snippet: strings.TrimSpace(hit.Content),
			Engine:  hit.Engine,
		})
	}
	return results, nil
}
