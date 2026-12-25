package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"assistant/internal/application/agent"
	"assistant/internal/application/chatconfig"
	"assistant/internal/domain"
	"assistant/internal/infrastructure/llm"
	"assistant/internal/testutil"

	"gorm.io/gorm"
)

// staticChatConfig is a fixed chatconfig.Resolver for tests.
type staticChatConfig struct {
	cfg *chatconfig.Config
	err error
}

func (s staticChatConfig) Resolve(context.Context) (*chatconfig.Config, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.cfg, nil
}

func newTestServer(t *testing.T) (*Server, *gorm.DB) {
	t.Helper()
	db, cleanup := testutil.NewTestDB(t)
	t.Cleanup(cleanup)

	srv := NewServer(Deps{
		DB:                  db,
		ConversationService: agent.NewConversationService(db),
		AgentConfig:         agent.DefaultAgentConfig(),
		ChatConfig: staticChatConfig{cfg: &chatconfig.Config{
			Provider:  chatconfig.Provider{Alias: "chat", Name: "openai", Model: "gpt-test"},
			MaxTokens: 12345,
		}},
		ServiceToken: "test-service-token",
		DBReady:      func() error { return nil },
	})
	return srv, db
}

// internalRequest builds an authenticated internal request.
func internalRequest(method, path string, body []byte) *http.Request {
	var reader *bytes.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Service-Token", "test-service-token")
	req.Header.Set("X-User-ID", "42")
	req.Header.Set("X-User-Language", "en")
	return req
}

func TestHealthReportsReady(t *testing.T) {
	srv, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestHealthFailsWhenDatabaseUnavailable(t *testing.T) {
	srv, _ := newTestServer(t)
	srv.dbReady = func() error { return errors.New("connection refused") }

	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec.Code)
	}
}

func TestChatAPIRejectsMissingServiceToken(t *testing.T) {
	srv, _ := newTestServer(t)

	req := httptest.NewRequest(http.MethodPost, "/api/chat/conversations", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-ID", "42")
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without the service token, got %d", rec.Code)
	}
}

func TestChatAPIRejectsWhenServiceTokenUnset(t *testing.T) {
	srv, _ := newTestServer(t)
	srv.serviceToken = ""

	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, internalRequest(http.MethodGet, "/api/chat/conversations", nil))

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected fail-closed 401 when the token is not configured, got %d", rec.Code)
	}
}

func TestCreateConversationPersistsRow(t *testing.T) {
	srv, db := newTestServer(t)

	req := internalRequest(http.MethodPost, "/api/chat/conversations", []byte(`{"imagePath":"/photos/a.jpg","language":"ru"}`))
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d (%s)", rec.Code, rec.Body.String())
	}

	var stored domain.Conversation
	if err := db.Where("user_id = ?", 42).First(&stored).Error; err != nil {
		t.Fatalf("conversation row not persisted by the assistant: %v", err)
	}
	if stored.ImagePath != "/photos/a.jpg" || stored.Language != "ru" {
		t.Errorf("unexpected stored conversation: %+v", stored)
	}
}

func TestListConversationsReturnsCamelCaseFields(t *testing.T) {
	srv, db := newTestServer(t)

	conv := domain.Conversation{UserID: 42, ImagePath: "/photos/a.jpg", Title: "Hello", Summary: "Summary text", Language: "en", TokenCount: 5}
	if err := db.Create(&conv).Error; err != nil {
		t.Fatalf("seed conversation: %v", err)
	}

	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, internalRequest(http.MethodGet, "/api/chat/conversations", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	var body []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body) != 1 {
		t.Fatalf("expected one conversation, got %d", len(body))
	}
	for _, field := range []string{"id", "imagePath", "title", "summary", "tokenCount", "maxTokens", "language", "createdAt", "updatedAt"} {
		if _, ok := body[0][field]; !ok {
			t.Errorf("response is missing the %q field: %v", field, body[0])
		}
	}
}

func TestGetMessagesMergesStoredToolResults(t *testing.T) {
	srv, db := newTestServer(t)

	conv := domain.Conversation{UserID: 42, ImagePath: "/photos/a.jpg", Title: "t", Language: "en", TokenCount: 10}
	if err := db.Create(&conv).Error; err != nil {
		t.Fatalf("seed conversation: %v", err)
	}
	// The agent stores the structured image paths alongside the call (so history
	// replay can render thumbnails without re-parsing the tool output); the tool
	// output itself lives in the following "tool" message and is folded back in
	// by MergeToolResults.
	storedCalls, err := json.Marshal([]llm.ToolCall{{
		ID:         "call_1",
		Name:       "semantic_search",
		Arguments:  json.RawMessage(`{"query":"cats"}`),
		ImagePaths: []string{"/b.jpg"},
	}})
	if err != nil {
		t.Fatalf("marshal tool calls: %v", err)
	}
	messages := []domain.ConversationMessage{
		{ConversationID: conv.ID, Role: "user", Content: "find cats"},
		{ConversationID: conv.ID, Role: "assistant", ToolCallsJSON: string(storedCalls)},
		{ConversationID: conv.ID, Role: "tool", Content: `{"images":[{"path":"/b.jpg"}]}`, ToolCallID: "call_1"},
		{ConversationID: conv.ID, Role: "assistant", Content: "Found one"},
	}
	if err := db.Create(&messages).Error; err != nil {
		t.Fatalf("seed messages: %v", err)
	}

	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, internalRequest(http.MethodGet, "/api/chat/conversations/1/messages", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}

	var body []struct {
		ID        uint `json:"id"`
		Role      string
		Content   string `json:"content"`
		ToolCalls []struct {
			ID         string   `json:"id"`
			Name       string   `json:"name"`
			Arguments  string   `json:"arguments"`
			Result     string   `json:"result"`
			ImagePaths []string `json:"imagePaths"`
		} `json:"toolCalls"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	var merged bool
	for _, msg := range body {
		if msg.Role == "assistant" && len(msg.ToolCalls) == 1 {
			tc := msg.ToolCalls[0]
			if tc.Name != "semantic_search" || tc.Result == "" || len(tc.ImagePaths) != 1 || tc.ImagePaths[0] != "/b.jpg" {
				t.Errorf("stored tool result not merged into the assistant message: %+v", tc)
			}
			merged = true
		}
	}
	if !merged {
		t.Fatalf("expected the assistant message to carry its merged tool call: %s", rec.Body.String())
	}
}

func TestSendMessageReportsMissingChatConfig(t *testing.T) {
	srv, db := newTestServer(t)
	srv.chatConfig = staticChatConfig{err: chatconfig.ErrNoInstrument}

	conv := domain.Conversation{UserID: 42, Title: "t", Language: "en", TokenCount: 1}
	if err := db.Create(&conv).Error; err != nil {
		t.Fatalf("seed conversation: %v", err)
	}

	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, internalRequest(http.MethodPost, "/api/chat/conversations/1/messages", []byte(`{"content":"hi"}`)))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when no chat instrument is configured, got %d (%s)", rec.Code, rec.Body.String())
	}
}
