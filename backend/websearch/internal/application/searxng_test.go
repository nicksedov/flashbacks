package application

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// stubSearxng starts a SearXNG stand-in that always answers with body/status.
func stubSearxng(t *testing.T, status int, body string, onRequest func(url.Values)) *SearxngClient {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search" {
			t.Errorf("unexpected path %q, want /search", r.URL.Path)
		}
		if onRequest != nil {
			onRequest(r.URL.Query())
		}
		w.Header().Set("Content-Type", "application/json")
		if status != 0 {
			w.WriteHeader(status)
		}
		if body != "" {
			_, _ = io.WriteString(w, body)
		}
	}))
	t.Cleanup(srv.Close)

	return NewSearxngClient(srv.URL, 2*time.Second)
}

func resultsBody(n int) string {
	hits := make([]map[string]string, 0, n)
	for i := 0; i < n; i++ {
		hits = append(hits, map[string]string{
			"title":   fmt.Sprintf("Title %d", i),
			"url":     fmt.Sprintf("https://example.com/%d", i),
			"content": fmt.Sprintf("  snippet %d  ", i),
			"engine":  "duckduckgo",
		})
	}
	payload, err := json.Marshal(map[string]any{"results": hits})
	if err != nil {
		panic(err)
	}
	return string(payload)
}

func TestSearchRejectsEmptyQuery(t *testing.T) {
	called := false
	client := stubSearxng(t, 0, resultsBody(1), func(url.Values) { called = true })

	for _, query := range []string{"", "   "} {
		if _, err := client.Search(context.Background(), query, SearchOptions{}); err == nil {
			t.Fatalf("Search(%q) error = nil, want an error", query)
		}
	}
	if called {
		t.Error("SearXNG must not be called for an empty query")
	}
}

func TestSearchAppliesLimit(t *testing.T) {
	cases := []struct {
		name      string
		available int
		limit     int
		want      int
	}{
		{"default limit", 10, 0, DefaultResultLimit},
		{"explicit limit", 10, 3, 3},
		{"clamped to max", MaxResultLimit + 10, 100, MaxResultLimit},
		{"fewer hits than limit", 2, 5, 2},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := stubSearxng(t, 0, resultsBody(tc.available), nil)

			got, err := client.Search(context.Background(), "cats", SearchOptions{Limit: tc.limit})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != tc.want {
				t.Fatalf("got %d results, want %d", len(got), tc.want)
			}
			if got[0].Title != "Title 0" || got[0].Snippet != "snippet 0" || got[0].Engine != "duckduckgo" {
				t.Errorf("unexpected first result: %+v", got[0])
			}
		})
	}
}

func TestSearchForwardsQueryOptions(t *testing.T) {
	var query url.Values
	client := stubSearxng(t, 0, resultsBody(1), func(values url.Values) { query = values })

	_, err := client.Search(context.Background(), "  cats  ", SearchOptions{
		Limit:      2,
		Language:   "ru",
		Categories: "news",
		TimeRange:  "week",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := map[string]string{
		"q":          "cats",
		"format":     "json",
		"language":   "ru",
		"categories": "news",
		"time_range": "week",
	}
	for key, wantValue := range want {
		if got := query.Get(key); got != wantValue {
			t.Errorf("%s = %q, want %q", key, got, wantValue)
		}
	}
}

func TestSearchErrors(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		wantSub string
	}{
		{"json api disabled", http.StatusForbidden, "", "search.formats"},
		{"server error", http.StatusInternalServerError, "", "500"},
		{"malformed body", http.StatusOK, "not json", "decode"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := stubSearxng(t, tc.status, tc.body, nil)

			_, err := client.Search(context.Background(), "cats", SearchOptions{})
			if err == nil {
				t.Fatal("error = nil, want an error")
			}
			if tc.wantSub != "" && !strings.Contains(err.Error(), tc.wantSub) {
				t.Errorf("error = %q, want it to contain %q", err.Error(), tc.wantSub)
			}
		})
	}
}

func TestSearchPropagatesContextCancellation(t *testing.T) {
	client := stubSearxng(t, 0, resultsBody(1), nil)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := client.Search(ctx, "cats", SearchOptions{}); err == nil {
		t.Fatal("error = nil, want a context cancellation error")
	}
}

func TestSearchRequiresConfiguredURL(t *testing.T) {
	client := NewSearxngClient("", time.Second)

	if _, err := client.Search(context.Background(), "cats", SearchOptions{}); err == nil {
		t.Fatal("error = nil, want a missing-URL error")
	}
}
