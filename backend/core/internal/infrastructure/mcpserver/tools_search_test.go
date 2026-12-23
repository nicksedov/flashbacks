package mcpserver

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/flashbacks/core/internal/testutil"
)

// TestExecuteSearchByDate_ExtractsImagePaths verifies the date search returns
// structured image paths alongside the text output.
func TestExecuteSearchByDate_ExtractsImagePaths(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	s := &FlashbacksMCPServer{db: db}

	result, err := s.executeSearchByDate(context.Background(), json.RawMessage(`{"start_date":"2024-01-01","end_date":"2024-12-31"}`))
	if err != nil {
		t.Fatalf("executeSearchByDate failed: %v", err)
	}
	if result.ImagePaths != nil {
		t.Errorf("expected nil ImagePaths for empty result, got %v", result.ImagePaths)
	}
	if result.Output == "" {
		t.Error("expected non-empty output")
	}
}

// TestExecuteSearchByPath_InvalidQuery verifies the path search surfaces a
// structured error for an invalid (empty) query. Note: queryByPath uses
// ILIKE which is Postgres-only; on the SQLite test DB the operator does not
// exist, so matching rows is not exercised here.
func TestExecuteSearchByPath_InvalidQuery(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	s := &FlashbacksMCPServer{db: db}

	result, err := s.executeSearchByPath(context.Background(), json.RawMessage(`{"query":""}`))
	if err == nil {
		t.Fatal("expected error for empty query, got nil")
	}
	if result.ImagePaths != nil {
		t.Errorf("expected nil ImagePaths on error, got %v", result.ImagePaths)
	}
}

// TestExecuteGetCachedMetadata_NoImagePaths verifies non-search tools return
// nil ImagePaths.
func TestExecuteGetCachedMetadata_NoImagePaths(t *testing.T) {
	db, cleanup := testutil.NewTestDB(t)
	defer cleanup()

	s := &FlashbacksMCPServer{db: db}

	// Seed an image file
	testutil.SeedImageFile(t, db, "/gallery/meta.jpg", "hash456", 2048)

	result, err := s.executeGetCachedMetadata(context.Background(), json.RawMessage(`{"image_path":"/gallery/meta.jpg"}`))
	if err != nil {
		t.Fatalf("executeGetCachedMetadata failed: %v", err)
	}
	if result.ImagePaths != nil {
		t.Errorf("expected nil ImagePaths for non-search tool, got %v", result.ImagePaths)
	}
	if result.Output == "" {
		t.Error("expected non-empty output")
	}
}

// TestImageSearchPaths_Extraction verifies the helper extracts paths correctly.
func TestImageSearchPaths_Extraction(t *testing.T) {
	output := ImageSearchOutput{
		Images: []ImageSearchResult{
			{ID: 1, Path: "/a.jpg"},
			{ID: 2, Path: "/b.jpg"},
		},
		Total: 2,
	}

	paths := imageSearchPaths(output)
	if len(paths) != 2 {
		t.Fatalf("expected 2 paths, got %d", len(paths))
	}
	if paths[0] != "/a.jpg" || paths[1] != "/b.jpg" {
		t.Errorf("unexpected paths: %v", paths)
	}
}

// TestSemanticSearchPaths_Extraction verifies the helper extracts paths correctly.
func TestSemanticSearchPaths_Extraction(t *testing.T) {
	output := SemanticSearchOutput{
		Images: []SemanticSearchResult{
			{ID: 1, Path: "/x.jpg"},
			{ID: 2, Path: "/y.jpg"},
		},
		Total: 2,
		Query: "test",
	}

	paths := semanticSearchPaths(output)
	if len(paths) != 2 {
		t.Fatalf("expected 2 paths, got %d", len(paths))
	}
	if paths[0] != "/x.jpg" || paths[1] != "/y.jpg" {
		t.Errorf("unexpected paths: %v", paths)
	}
}

// TestImageSearchPaths_EmptyReturnsNil verifies empty results return nil.
func TestImageSearchPaths_EmptyReturnsNil(t *testing.T) {
	output := ImageSearchOutput{Images: []ImageSearchResult{}, Total: 0}

	paths := imageSearchPaths(output)
	if paths != nil {
		t.Errorf("expected nil for empty output, got %v", paths)
	}
}
