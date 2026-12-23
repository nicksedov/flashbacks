package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/flashbacks/core/internal/application/agent"
	"github.com/flashbacks/core/internal/application/imaging"
	"github.com/flashbacks/core/internal/infrastructure/llm"
	"github.com/flashbacks/core/internal/interfaces/handler/helpers"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gorm.io/gorm"
)

// FlashbacksMCPServer wraps the official MCP SDK server with domain-specific tools.
type FlashbacksMCPServer struct {
	server            *mcp.Server
	db                *gorm.DB
	llmFactory        *helpers.LLMFactory
	llmService        *imaging.LlmOcrService
	maxMegapixels     float64
	embeddingBackfill *imaging.EmbeddingBackfillManager
	exifAgent         *agent.ExifAgent
	webSearchAgent    *agent.WebSearchAgent
	// currentImagePath is the image the active conversation refers to. Search
	// tools exclude it from their results so the source photo is never
	// returned as a "similar" match. Guarded by currentImagePathMu because
	// the agent sets it before each tool round.
	currentImagePath   string
	currentImagePathMu sync.Mutex
}

// NewFlashbacksMCPServer creates and configures the MCP server with all tools.
func NewFlashbacksMCPServer(db *gorm.DB, llmFactory *helpers.LLMFactory, llmService *imaging.LlmOcrService, maxMegapixels float64, embeddingBackfill *imaging.EmbeddingBackfillManager, exifAgent *agent.ExifAgent, webSearchAgent *agent.WebSearchAgent) *FlashbacksMCPServer {
	srv := mcp.NewServer(&mcp.Implementation{
		Name:    "image-toolkit",
		Version: "1.0.0",
	}, nil)

	s := &FlashbacksMCPServer{
		server:            srv,
		db:                db,
		llmFactory:        llmFactory,
		llmService:        llmService,
		maxMegapixels:     maxMegapixels,
		embeddingBackfill: embeddingBackfill,
		exifAgent:         exifAgent,
		webSearchAgent:    webSearchAgent,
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

// ToolDefinitions returns all registered tool definitions for use by the agent.
func (s *FlashbacksMCPServer) ToolDefinitions() []llm.ToolDefinition {
	tools := []llm.ToolDefinition{
		recognizeTextToolDef(),
		generateTagsToolDef(),
		askAboutImageToolDef(),
		enhanceImageQualityToolDef(),
		resizeImageToolDef(),
		searchByDateToolDef(),
		searchByLocationToolDef(),
		searchByPathToolDef(),
		getCachedMetadataToolDef(),
		semanticSearchToolDef(),
	}

	// Append EXIF agent tools if available
	if s.exifAgent != nil {
		tools = append(tools, s.exifAgent.ToolDefinitions()...)
	}

	// Append WebSearch agent tools if available
	if s.webSearchAgent != nil {
		tools = append(tools, s.webSearchAgent.ToolDefinitions()...)
	}

	return tools
}

// SetCurrentImagePath binds the image the active conversation refers to so
// search tools can exclude it from their results. An empty path clears it.
func (s *FlashbacksMCPServer) SetCurrentImagePath(imagePath string) {
	s.currentImagePathMu.Lock()
	defer s.currentImagePathMu.Unlock()
	s.currentImagePath = imagePath
}

// getCurrentImagePath returns the bound conversation image path ("" when unset).
func (s *FlashbacksMCPServer) getCurrentImagePath() string {
	s.currentImagePathMu.Lock()
	defer s.currentImagePathMu.Unlock()
	return s.currentImagePath
}

// ExecuteTool runs a tool by name with the given arguments. Search tools
// return structured ImagePaths alongside the text output; other tools and
// the EXIF delegate return nil ImagePaths.
func (s *FlashbacksMCPServer) ExecuteTool(ctx context.Context, name string, arguments json.RawMessage) (agent.ToolExecutionResult, error) {
	// Delegate EXIF tools to the ExifAgent
	if agent.IsExifTool(name) {
		if s.exifAgent == nil {
			return agent.ToolExecutionResult{}, fmt.Errorf("EXIF agent not available")
		}
		out, err := s.exifAgent.ExecuteTool(ctx, name, arguments)
		if err != nil {
			return agent.ToolExecutionResult{}, err
		}
		return agent.ToolExecutionResult{Output: out}, nil
	}

	// Delegate WebSearch tools to the WebSearchAgent
	if agent.IsWebSearchTool(name) {
		if s.webSearchAgent == nil {
			return agent.ToolExecutionResult{}, fmt.Errorf("WebSearch agent not available")
		}
		out, err := s.webSearchAgent.ExecuteTool(ctx, name, arguments)
		if err != nil {
			return agent.ToolExecutionResult{}, err
		}
		return agent.ToolExecutionResult{Output: out}, nil
	}

	switch name {
	case "recognize_text":
		out, err := s.executeRecognizeText(ctx, arguments)
		return agent.ToolExecutionResult{Output: out}, err
	case "generate_tags":
		out, err := s.executeGenerateTags(ctx, arguments)
		return agent.ToolExecutionResult{Output: out}, err
	case "ask_about_image":
		out, err := s.executeAskAboutImage(ctx, arguments)
		return agent.ToolExecutionResult{Output: out}, err
	case "enhance_image_quality":
		out, err := s.executeEnhanceImageQuality(ctx, arguments)
		return agent.ToolExecutionResult{Output: out}, err
	case "resize_image":
		out, err := s.executeResizeImage(ctx, arguments)
		return agent.ToolExecutionResult{Output: out}, err
	case "search_by_date":
		return s.executeSearchByDate(ctx, arguments)
	case "search_by_location":
		return s.executeSearchByLocation(ctx, arguments)
	case "search_by_path":
		return s.executeSearchByPath(ctx, arguments)
	case "get_cached_metadata":
		return s.executeGetCachedMetadata(ctx, arguments)
	case "semantic_search":
		return s.executeSemanticSearch(ctx, arguments)
	default:
		return agent.ToolExecutionResult{}, fmt.Errorf("unknown tool: %s", name)
	}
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
