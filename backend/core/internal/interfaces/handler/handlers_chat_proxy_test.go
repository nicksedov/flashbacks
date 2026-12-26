package handler

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/flashbacks/core/internal/domain"
	"github.com/flashbacks/core/internal/domain/repository"
	"github.com/flashbacks/core/internal/infrastructure/assistantclient"
	"github.com/flashbacks/core/internal/interfaces/handler/helpers"
	"github.com/flashbacks/core/internal/interfaces/i18n"
	"github.com/flashbacks/core/internal/interfaces/middleware"
	"github.com/flashbacks/core/internal/testutil"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// newChatTestServer builds a Server wired for the chat proxy and internal API tests.
func newChatTestServer(t *testing.T, assistantURL string, serviceToken string) (*Server, *gorm.DB) {
	t.Helper()
	db, cleanup := testutil.NewTestDB(t)
	t.Cleanup(cleanup)

	i18nSvc, err := i18n.NewService()
	if err != nil {
		t.Fatalf("i18n service: %v", err)
	}

	srv := NewServer(ServerDeps{
		DB:             db,
		I18n:           i18nSvc,
		SettingsLoader: helpers.NewSettingsLoader(db),
		LlmRepo:        repository.NewLlmRepository(db),
		Assistant:      assistantclient.NewClient(func() string { return assistantURL }, serviceToken),
		ServiceToken:   serviceToken,
	})
	return srv, db
}

// chatProxyRouter mounts the proxy handler behind a middleware that mimics the
// authenticated session context. The X-Test-Lang header selects the language.
func chatProxyRouter(s *Server) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(middleware.ContextKeyUserID, uint(42))
		lang := c.GetHeader("X-Test-Lang")
		if lang == "" {
			lang = "en"
		}
		c.Set("language", lang)
		c.Next()
	})
	r.POST("/api/chat/conversations/:id/messages", s.proxyChat)
	r.GET("/api/chat/conversations", s.proxyChat)
	r.POST("/internal/v1/llm/chat", s.requireServiceToken(), s.handleInternalChatConfig)
	r.POST("/internal/v1/mcp", s.requireServiceToken(), func(c *gin.Context) { c.Status(http.StatusOK) })
	return r
}

func TestChatProxyRelaysSSEEvents(t *testing.T) {
	var gotPath, gotToken, gotUser, gotLang string
	assistant := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotToken = r.Header.Get("X-Service-Token")
		gotUser = r.Header.Get("X-User-ID")
		gotLang = r.Header.Get("X-User-Language")

		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		for _, event := range []string{
			`data: {"type":"tool_call","name":"semantic_search","status":"running"}`,
			`data: {"type":"message","content":"Found 2 images"}`,
			`data: {"type":"done"}`,
		} {
			_, _ = fmt.Fprintf(w, "%s\n\n", event)
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer assistant.Close()

	srv, _ := newChatTestServer(t, assistant.URL, "core-token")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/chat/conversations/7/messages", strings.NewReader(`{"content":"find cats"}`))
	req.Header.Set("Content-Type", "application/json")
	chatProxyRouter(srv).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Errorf("expected an event stream response, got %q", ct)
	}
	for _, want := range []string{
		`data: {"type":"tool_call","name":"semantic_search","status":"running"}`,
		`data: {"type":"message","content":"Found 2 images"}`,
		`data: {"type":"done"}`,
	} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("event %q missing from the relayed stream: %s", want, rec.Body.String())
		}
	}
	if gotPath != "/api/chat/conversations/7/messages" {
		t.Errorf("proxy target path = %q", gotPath)
	}
	if gotToken != "core-token" || gotUser != "42" || gotLang != "en" {
		t.Errorf("proxy headers not set: token=%q user=%q lang=%q", gotToken, gotUser, gotLang)
	}
}

func TestChatProxyReturns503WhenAssistantDown(t *testing.T) {
	assistant := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := assistant.URL
	assistant.Close()

	srv, _ := newChatTestServer(t, deadURL, "core-token")
	router := chatProxyRouter(srv)
	i18nSvc, err := i18n.NewService()
	if err != nil {
		t.Fatalf("i18n service: %v", err)
	}

	for _, lang := range []string{"en", "ru"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/chat/conversations", nil)
		req.Header.Set("X-Test-Lang", lang)
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("[%s] expected 503, got %d (%s)", lang, rec.Code, rec.Body.String())
		}
		want := i18nSvc.GetMessage(i18n.MsgChatAssistantUnavailable, lang)
		if want == "" || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("[%s] expected localized message %q in %s", lang, want, rec.Body.String())
		}
	}
}

func TestInternalChatConfigReturnsResolvedInstrument(t *testing.T) {
	srv, db := newChatTestServer(t, "http://assistant", "core-token")

	// Give the seeded chat provider model a known context window.
	var provider domain.LlmProvider
	if err := db.Where("alias = ?", "ollama_test").First(&provider).Error; err != nil {
		t.Fatalf("seed provider: %v", err)
	}
	if err := db.Create(&domain.LlmProviderModel{
		LlmProviderID: provider.ID,
		ModelID:       "minicpm-v",
		ModelName:     "minicpm-v",
		ContextLength: 32768,
	}).Error; err != nil {
		t.Fatalf("seed model: %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/internal/v1/llm/chat", nil)
	req.Header.Set("X-Service-Token", "core-token")
	chatProxyRouter(srv).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`"name":"ollama"`, `"model":"minicpm-v"`, `"maxTokens":32768`} {
		if !strings.Contains(body, want) {
			t.Errorf("expected %q in %s", want, body)
		}
	}
}

func TestInternalRoutesRejectMissingServiceToken(t *testing.T) {
	srv, _ := newChatTestServer(t, "http://assistant", "core-token")
	router := chatProxyRouter(srv)

	for _, path := range []string{"/internal/v1/llm/chat", "/internal/v1/mcp"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("[%s] expected 401 without the service token, got %d", path, rec.Code)
		}
	}

	// Fail closed when no token is configured at all.
	unconfigured, _ := newChatTestServer(t, "http://assistant", "")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/internal/v1/llm/chat", nil)
	req.Header.Set("X-Service-Token", "anything")
	chatProxyRouter(unconfigured).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected fail-closed 401 when the token is unset, got %d", rec.Code)
	}
}
