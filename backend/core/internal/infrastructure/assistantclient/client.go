// Package assistantclient forwards core's public chat API to the AI assistant
// microservice.
package assistantclient

import (
	"net/http"
	"strconv"
	"strings"
)

// Client calls the assistant service. The endpoint resolves through registry
// discovery, so the assistant can move without redeploying core.
type Client struct {
	endpoint   func() string
	token      string
	httpClient *http.Client
}

// NewClient creates an assistant client. The http client has no overall timeout
// because chat responses are streamed (SSE); cancelling the inbound request
// context cancels the call.
func NewClient(endpoint func() string, token string) *Client {
	return &Client{
		endpoint:   endpoint,
		token:      token,
		httpClient: &http.Client{},
	}
}

// Forward sends the inbound request to the assistant, authenticated as the
// internal caller, and returns the (possibly streaming) response. The caller
// owns closing resp.Body.
func (c *Client) Forward(req *http.Request, userID uint, lang string) (*http.Response, error) {
	target := strings.TrimRight(c.endpoint(), "/") + req.URL.Path
	if req.URL.RawQuery != "" {
		target += "?" + req.URL.RawQuery
	}

	out, err := http.NewRequestWithContext(req.Context(), req.Method, target, req.Body)
	if err != nil {
		return nil, err
	}
	if ct := req.Header.Get("Content-Type"); ct != "" {
		out.Header.Set("Content-Type", ct)
	}
	if c.token != "" {
		out.Header.Set("X-Service-Token", c.token)
	}
	out.Header.Set("X-User-ID", strconv.FormatUint(uint64(userID), 10))
	if lang != "" {
		out.Header.Set("X-User-Language", lang)
	}
	return c.httpClient.Do(out)
}
