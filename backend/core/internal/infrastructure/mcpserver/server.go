package mcpserver

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/flashbacks/core/internal/application/imaging"
	"github.com/flashbacks/core/internal/infrastructure/llm"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gorm.io/gorm"
)

// ConversationImageHeader carries the image the active conversation refers to.
// The assistant sets it per tool call, so search tools exclude that image from
// their results; the value is never stored on the server (concurrent
// conversations must not see each other's image).
const ConversationImageHeader = "X-Conversation-Image-Path"

// FlashbacksMCPServer exposes core's own tools over MCP. EXIF and web-search
// tools live in their own services and are composed by the assistant.
type FlashbacksMCPServer struct {
	server            *mcp.Server
	db                *gorm.DB
	llmService        *imaging.LlmOcrService
	maxMegapixels     float64
	embeddingBackfill *imaging.EmbeddingBackfillManager
}

// NewFlashbacksMCPServer creates and configures the MCP server with all core tools.
func NewFlashbacksMCPServer(db *gorm.DB, llmService *imaging.LlmOcrService, maxMegapixels float64, embeddingBackfill *imaging.EmbeddingBackfillManager) *FlashbacksMCPServer {
	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "image-toolkit",
		Version: "1.0.0",
	}, nil)

	s := &FlashbacksMCPServer{
		server:            srv,
		db:                db,
		llmService:        llmService,
		maxMegapixels:     maxMegapixels,
		embeddingBackfill: embeddingBackfill,
	}

	s.registerImageTools()
	s.registerSearchTools()

	return s
}

// Server returns the underlying MCP server instance.
func (s *FlashbacksMCPServer) Server() *mcp.Server {
	return s.server
}

// HTTPHandler returns an http.Handler that serves MCP over streamable HTTP.
func (s *FlashbacksMCPServer) HTTPHandler() http.Handler {
	return mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		return s.server
	}, nil)
}

// conversationImagePath returns the conversation's image path sent with this
// MCP request, or "" when the caller did not bind one.
func conversationImagePath(req *mcp.CallToolRequest) string {
	if req == nil || req.Extra == nil || req.Extra.Header == nil {
		return ""
	}
	return req.Extra.Header.Get(ConversationImageHeader)
}

// createVLClient creates a VL (vision-language) LLM client from the VL instrument settings.
// Does NOT fall back to chat instrument — requires an explicit VL instrument configuration.
func (s *FlashbacksMCPServer) createVLClient() (llm.Client, string, string, error) {
	var instrument struct {
		Model      string `json:"model"`
		ProviderID uint   `json:"providerId"`
	}
	if err := s.db.Table("llm_instrument_settings").
		Select("model, provider_id").
		Where("type = ?", "vl").
		First(&instrument).Error; err != nil {
		return nil, "", "", fmt.Errorf("VL instrument not configured — please set a VL LLM provider in Admin Settings > Analysis Tools")
	}

	var provider struct {
		Name   string `json:"name"`
		ApiUrl string `json:"apiUrl"`
		ApiKey string `json:"apiKey"`
	}
	if err := s.db.Table("llm_providers").
		Select("name, api_url, api_key").
		Where("id = ?", instrument.ProviderID).
		First(&provider).Error; err != nil {
		return nil, "", "", fmt.Errorf("LLM provider not found")
	}

	client, err := llm.NewClient(provider.Name, provider.ApiUrl, provider.ApiKey, instrument.Model, s.maxMegapixels)
	if err != nil {
		return nil, "", "", fmt.Errorf("failed to create LLM client: %w", err)
	}

	return client, provider.Name, instrument.Model, nil
}

// createImgEditClient creates an LLM client from the image_edit instrument settings.
func (s *FlashbacksMCPServer) createImgEditClient() (llm.Client, string, string, error) {
	var instrument struct {
		Model      string `json:"model"`
		ProviderID uint   `json:"providerId"`
	}
	if err := s.db.Table("llm_instrument_settings").
		Select("model, provider_id").
		Where("type = ?", "image_edit").
		First(&instrument).Error; err != nil {
		return nil, "", "", fmt.Errorf("image_edit instrument not configured")
	}

	var provider struct {
		Name   string `json:"name"`
		ApiUrl string `json:"apiUrl"`
		ApiKey string `json:"apiKey"`
	}
	if err := s.db.Table("llm_providers").
		Select("name, api_url, api_key").
		Where("id = ?", instrument.ProviderID).
		First(&provider).Error; err != nil {
		return nil, "", "", fmt.Errorf("LLM provider not found")
	}

	client, err := llm.NewClient(provider.Name, provider.ApiUrl, provider.ApiKey, instrument.Model, s.maxMegapixels)
	if err != nil {
		return nil, "", "", fmt.Errorf("failed to create LLM client: %w", err)
	}

	return client, provider.Name, instrument.Model, nil
}

// isPathInGalleryFolder checks whether the given file path resides under any
// configured gallery folder. It queries the gallery_folders table directly
// to avoid importing the handler helpers package.
func (s *FlashbacksMCPServer) isPathInGalleryFolder(path string) (bool, error) {
	var folders []struct {
		Path string `json:"path"`
	}
	if err := s.db.Table("gallery_folders").Select("path").Find(&folders).Error; err != nil {
		return false, fmt.Errorf("failed to query gallery folders: %w", err)
	}

	for _, f := range folders {
		if path == f.Path ||
			strings.HasPrefix(path, f.Path+"/") ||
			strings.HasPrefix(path, f.Path+"\\") {
			return true, nil
		}
	}
	return false, nil
}
