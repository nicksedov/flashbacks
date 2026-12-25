package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"testing"

	"github.com/flashbacks/core/internal/application/imaging"
	"github.com/flashbacks/core/internal/testutil"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gorm.io/gorm"
)

// TestQueryByDate_EmptyResult verifies the date search reports no images for an
// empty gallery instead of failing.
func TestQueryByDate_EmptyResult(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	s := &FlashbacksMCPServer{db: db}
	output, err := s.queryByDate("2024-01-01", "2024-12-31", clampLimit(20))
	if err != nil {
		t.Fatalf("queryByDate failed: %v", err)
	}
	if len(output.Images) != 0 || output.Total != 0 {
		t.Errorf("expected an empty result, got %+v", output)
	}
}

// TestQueryByPath_InvalidQuery verifies the path search surfaces a structured
// error for an invalid (empty) query. Note: queryByPath uses ILIKE which is
// Postgres-only; on the SQLite test DB the operator does not exist, so matching
// rows are not exercised here.
func TestQueryByPath_InvalidQuery(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	s := &FlashbacksMCPServer{db: db}
	if _, err := s.queryByPath("", clampLimit(20)); err == nil {
		t.Fatal("expected error for empty query, got nil")
	}
}

// TestQueryImageMetadata_ReturnsRow verifies the cached-metadata tool reads the
// image file row for the requested path.
func TestQueryImageMetadata_ReturnsRow(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	testutil.SeedImageFile(t, db, "/gallery/meta.jpg", "hash456", 2048)

	s := &FlashbacksMCPServer{db: db}
	output, err := s.queryImageMetadata("/gallery/meta.jpg")
	if err != nil {
		t.Fatalf("queryImageMetadata failed: %v", err)
	}
	if output.Path != "/gallery/meta.jpg" {
		t.Errorf("unexpected metadata path %q", output.Path)
	}
}

// TestConversationImagePathReadsRequestHeader verifies the conversation image
// path is taken from the MCP request, never from shared server state.
func TestConversationImagePathReadsRequestHeader(t *testing.T) {
	req := &mcp.CallToolRequest{Extra: &mcp.RequestExtra{Header: http.Header{
		ConversationImageHeader: {"/photos/source.jpg"},
	}}}
	if got := conversationImagePath(req); got != "/photos/source.jpg" {
		t.Errorf("conversationImagePath = %q, want /photos/source.jpg", got)
	}
	if got := conversationImagePath(&mcp.CallToolRequest{}); got != "" {
		t.Errorf("expected empty path without request headers, got %q", got)
	}
}

// TestConcurrentToolCallsUseOwnImagePath guards the per-request conversation
// image binding: two concurrent semantic searches bound to different images must
// each exclude their own image and never the other conversation's.
func TestConcurrentToolCallsUseOwnImagePath(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	original := semanticSearchFunc
	defer func() { semanticSearchFunc = original }()
	semanticSearchFunc = func(_ *gorm.DB, _ string, _ int) (imaging.SmartSearchResponse, error) {
		return imaging.SmartSearchResponse{Images: []imaging.SmartSearchResult{
			{ImageFileID: 1, Path: "/photos/one.jpg", Similarity: 0.9},
			{ImageFileID: 2, Path: "/photos/two.jpg", Similarity: 0.8},
			{ImageFileID: 3, Path: "/photos/three.jpg", Similarity: 0.7},
		}}, nil
	}

	s := &FlashbacksMCPServer{db: db}

	type result struct {
		exclude string
		paths   []string
		err     error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for _, exclude := range []string{"/photos/one.jpg", "/photos/two.jpg"} {
		wg.Add(1)
		go func(exclude string) {
			defer wg.Done()
			req := &mcp.CallToolRequest{Extra: &mcp.RequestExtra{Header: http.Header{
				ConversationImageHeader: {exclude},
			}}}
			_, output, err := s.handleSemanticSearch(context.Background(), req, SemanticSearchInput{Query: "cats", Limit: 10})
			var paths []string
			for _, img := range output.Images {
				paths = append(paths, img.Path)
			}
			results <- result{exclude: exclude, paths: paths, err: err}
		}(exclude)
	}
	wg.Wait()
	close(results)

	for r := range results {
		if r.err != nil {
			t.Fatalf("semantic search failed: %v", r.err)
		}
		if len(r.paths) != 2 {
			t.Fatalf("expected 2 results after excluding one image, got %v", r.paths)
		}
		for _, p := range r.paths {
			if p == r.exclude {
				t.Errorf("search bound to %q returned its own image: %v", r.exclude, r.paths)
			}
		}
	}
}

// TestSemanticSearchOutputMarshalsToJSON guards the structured content the
// assistant reads for result thumbnails.
func TestSemanticSearchOutputMarshalsToJSON(t *testing.T) {
	output := SemanticSearchOutput{
		Images: []SemanticSearchResult{{ID: 1, Path: "/a.jpg", FileName: "a.jpg"}},
		Total:  1,
		Query:  "cats",
	}
	data, err := json.Marshal(output)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	images, ok := decoded["images"].([]any)
	if !ok || len(images) != 1 {
		t.Fatalf("unexpected images payload: %v", decoded["images"])
	}
}
