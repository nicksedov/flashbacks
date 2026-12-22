package mcpserver

import "testing"

// TestSetCurrentImagePath verifies the conversation image binding used to
// exclude the source photo from search results.
func TestSetCurrentImagePath(t *testing.T) {
	s := &FlashbacksMCPServer{}

	if got := s.getCurrentImagePath(); got != "" {
		t.Fatalf("expected empty current image path, got %q", got)
	}

	s.SetCurrentImagePath("/gallery/a.jpg")
	if got := s.getCurrentImagePath(); got != "/gallery/a.jpg" {
		t.Fatalf("expected %q, got %q", "/gallery/a.jpg", got)
	}

	s.SetCurrentImagePath("")
	if got := s.getCurrentImagePath(); got != "" {
		t.Fatalf("expected cleared current image path, got %q", got)
	}
}
