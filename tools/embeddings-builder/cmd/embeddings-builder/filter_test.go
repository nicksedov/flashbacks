package main

import (
	"crypto/md5"
	"fmt"
	"testing"
)

// --- hashMatches ---

func TestHashMatches(t *testing.T) {
	tests := []struct {
		name         string
		storedHash   string
		computedHash string
		want         bool
	}{
		{"matching hashes", "abc123", "abc123", true},
		{"different hashes", "abc123", "def456", false},
		{"empty stored hash never matches", "", "abc123", false},
		{"both empty does not match", "", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hashMatches(tt.storedHash, tt.computedHash); got != tt.want {
				t.Errorf("hashMatches(%q, %q) = %v, want %v", tt.storedHash, tt.computedHash, got, tt.want)
			}
		})
	}
}

// --- hashTags compatibility with core ---

func TestHashTagsFormat(t *testing.T) {
	// Must stay byte-compatible with core's imaging.tagHash:
	// MD5 hex of the sorted, lowercased tag text joined with ", ".
	got := hashTags("cat, dog")
	want := fmt.Sprintf("%x", md5.Sum([]byte("cat, dog")))
	if got != want {
		t.Errorf("hashTags(%q) = %q, want %q", "cat, dog", got, want)
	}
	if len(got) != 32 {
		t.Errorf("hashTags must be a 32-char hex digest, got %q", got)
	}
}

// --- embeddingTableName parity with core domain.EmbeddingTableName ---

func TestEmbeddingTableName(t *testing.T) {
	tests := []struct {
		name  string
		model string
		want  string
	}{
		{"standard model", "qwen3-embedding:4b", "tag_embeddings_qwen3_embedding_4b"},
		{"mixed case and dashes", "GigaEmbeddings-3B-2025-09", "tag_embeddings_gigaembeddings_3b_2025_09"},
		{"slashes and dots", "org/model:v1.0", "tag_embeddings_org_model_v1_0"},
		{"already clean", "model_name_v1", "tag_embeddings_model_name_v1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := embeddingTableName(tt.model); got != tt.want {
				t.Errorf("embeddingTableName(%q) = %q, want %q", tt.model, got, tt.want)
			}
		})
	}
}