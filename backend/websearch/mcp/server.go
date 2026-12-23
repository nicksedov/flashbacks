// Package mcp exposes SearXNG web search as a Model Context Protocol server.
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"websearch/internal/application"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Server wraps the MCP SDK server with the web search tool.
type Server struct {
	server       *mcp.Server
	client       *application.SearxngClient
	defaultLimit int
}

// NewServer creates and configures the MCP server with the web_search tool.
func NewServer(client *application.SearxngClient, defaultLimit int) *mcp.Server {
	return newServer(client, defaultLimit).server
}

// NewHTTPHandler serves the MCP protocol over Streamable HTTP.
func NewHTTPHandler(client *application.SearxngClient, defaultLimit int) http.Handler {
	srv := NewServer(client, defaultLimit)
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return srv
	}, nil)
}

func newServer(client *application.SearxngClient, defaultLimit int) *Server {
	if defaultLimit <= 0 {
		defaultLimit = application.DefaultResultLimit
	}
	s := &Server{
		server: mcp.NewServer(&mcp.Implementation{
			Name:    "websearch",
			Version: "1.0.0",
		}, nil),
		client:       client,
		defaultLimit: defaultLimit,
	}
	s.registerTools()
	return s
}

func (s *Server) registerTools() {
	s.server.AddTool(&mcp.Tool{
		Name:        "web_search",
		Description: "Search the web through the local SearXNG instance and return titles, URLs and snippets",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query":      map[string]any{"type": "string", "description": "Search query"},
				"limit":      map[string]any{"type": "integer", "description": fmt.Sprintf("Maximum number of results (default %d, max %d)", s.defaultLimit, application.MaxResultLimit)},
				"language":   map[string]any{"type": "string", "description": "Result language code, e.g. en or ru"},
				"categories": map[string]any{"type": "string", "description": "Comma-separated SearXNG categories, e.g. general,news,images"},
				"timeRange":  map[string]any{"type": "string", "enum": []string{"day", "week", "month", "year"}, "description": "Restrict results to the last day, week, month or year"},
			},
			"required": []string{"query"},
		},
	}, s.handleWebSearch)
}

func (s *Server) handleWebSearch(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var args struct {
		Query      string `json:"query"`
		Limit      int    `json:"limit"`
		Language   string `json:"language"`
		Categories string `json:"categories"`
		TimeRange  string `json:"timeRange"`
	}
	if err := json.Unmarshal(req.Params.Arguments, &args); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}

	limit := args.Limit
	if limit <= 0 {
		limit = s.defaultLimit
	}

	results, err := s.client.Search(ctx, args.Query, application.SearchOptions{
		Limit:      limit,
		Language:   args.Language,
		Categories: args.Categories,
		TimeRange:  args.TimeRange,
	})
	if err != nil {
		return nil, fmt.Errorf("web search failed: %w", err)
	}

	if len(results) == 0 {
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("No web results for %q", args.Query)}},
		}, nil
	}

	payload, err := json.MarshalIndent(map[string]any{
		"query":   args.Query,
		"results": results,
	}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode search results: %w", err)
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(payload)}},
	}, nil
}
