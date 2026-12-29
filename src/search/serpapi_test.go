package search

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestSerpApiSearch(t *testing.T) {
	t.Setenv("SERPAPI_API_KEY", " test-key ")
	t.Setenv("PATH", "") // Snippets must work without is-fast.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method != http.MethodGet || q.Get("engine") != "google" || q.Get("api_key") != "test-key" ||
			q.Get("q") != "site:go.dev maps & slices + 日本語" {
			t.Error("unexpected SerpApi request")
		}
		fmt.Fprint(w, `{
			"search_metadata":{"status":"Success"},
			"organic_results":[
				{"link":"file:///ignore"},
				{"title":"Maps","link":"https://go.dev/maps","snippet":"Map keys","date":"Jan 1, 2026"},
				{"link":"/relative"},
				{"title":"Slices","link":"https://go.dev/slices"},
				{"title":"Surplus","link":"https://go.dev/extra"}
			]
		}`)
	}))
	defer srv.Close()

	params := SearchParams{Query: "maps & slices + 日本語", SiteFilter: "go.dev", NumResults: 2}
	got, err := performSerpApiSearch(t.Context(), params, false, srv.URL, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "Result 1:\nTitle: Maps\nURL: https://go.dev/maps\nSnippet: (published Jan 1, 2026) Map keys") ||
		!strings.Contains(got, "Result 2:\nTitle: Slices\nURL: https://go.dev/slices") || strings.Contains(got, "Result 3:") {
		t.Fatalf("unexpected results: %s", got)
	}
}

func TestSerpApiEmptyAndErrors(t *testing.T) {
	t.Setenv("SERPAPI_API_KEY", "test-key")
	for _, tc := range []struct {
		name, body, wantErr string
		status              int
	}{
		{"empty", `{"search_metadata":{"status":"Success"},"search_information":{"organic_results_state":"Fully empty"},"error":"Google hasn't returned any results for this query."}`, "", 200},
		{"no organic section", `{"search_metadata":{"status":"Success"}}`, "", 200},
		{"authentication", `{"error":"test-key"}`, "401", 401},
		{"rate limit", `{"error":"test-key"}`, "429", 429},
		{"server error", `test-key`, "503", 503},
		{"failed search", `{"search_metadata":{"status":"Error"},"error":"test-key"}`, "SerpApi", 200},
		{"processing", `{"search_metadata":{"status":"Processing"}}`, "SerpApi", 200},
		{"only invalid links", `{"search_metadata":{"status":"Success"},"organic_results":[{"link":"/relative"}]}`, "SerpApi", 200},
		{"unexpected error", `{"error":"test-key"}`, "SerpApi", 200},
		{"malformed response", `not json`, "SerpApi", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			got, err := performSerpApiSearch(t.Context(), SearchParams{Query: "test"}, false, srv.URL, srv.Client())
			if tc.wantErr == "" {
				if err != nil || !strings.Contains(got, "No search results found") {
					t.Fatalf("expected no hits, got %q, %v", got, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantErr) || strings.Contains(err.Error(), "test-key") {
				t.Fatalf("expected sanitized error containing %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestSerpApiExtraction(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script in place of is-fast")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
test -z "$SERPAPI_API_KEY" && test "$2" = https://go.dev/ && echo "Page text"
`
	if err := os.WriteFile(filepath.Join(dir, "is-fast"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("SERPAPI_API_KEY", "test-key")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"search_metadata":{"status":"Success"},"organic_results":[{"link":"https://go.dev/"}]}`)
	}))
	defer srv.Close()
	got, err := performSerpApiSearch(t.Context(), SearchParams{Query: "go"}, false, srv.URL, srv.Client())
	if err != nil || !strings.Contains(got, "Content: Page text") {
		t.Fatalf("expected extraction without passing the key to is-fast: %q, %v", got, err)
	}
}

func TestSerpApiExtractionDeadline(t *testing.T) {
	for _, tc := range []struct {
		name     string
		timeout  time.Duration
		wantErr  error
		wantText string
	}{
		{name: "deadline", timeout: 50 * time.Millisecond, wantErr: context.DeadlineExceeded},
		{name: "completes before deadline", timeout: time.Second, wantText: "Page text"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				extractorDone := make(chan error, 1)
				extract := func(ctx context.Context, _ string) (string, error) {
					timer := time.NewTimer(400 * time.Millisecond)
					defer timer.Stop()
					select {
					case <-ctx.Done():
						extractorDone <- ctx.Err()
						return "", ctx.Err()
					case <-timer.C:
						extractorDone <- nil
						return "Page text", nil
					}
				}

				start := time.Now()
				ctx, cancel := context.WithTimeout(t.Context(), tc.timeout)
				defer cancel()
				results := []SearchResult{{URL: "https://go.dev/"}}
				if err := extractContentForResults(ctx, results, false, extract); !errors.Is(err, tc.wantErr) {
					t.Fatalf("extraction error = %v, want %v", err, tc.wantErr)
				}
				if elapsed := time.Since(start); tc.wantErr != nil && elapsed >= 200*time.Millisecond {
					t.Fatalf("extraction did not stop promptly: %s", elapsed)
				}
				if results[0].Content != tc.wantText {
					t.Fatalf("extracted content = %q, want %q", results[0].Content, tc.wantText)
				}
				synctest.Wait()
				select {
				case err := <-extractorDone:
					if !errors.Is(err, tc.wantErr) {
						t.Fatalf("extractor error = %v, want %v", err, tc.wantErr)
					}
				default:
					t.Fatal("extractor did not stop with the caller")
				}
			})
		})
	}
}

func TestSerpApiInterruptedRequest(t *testing.T) {
	t.Setenv("SERPAPI_API_KEY", "test-key")
	for _, tc := range []struct {
		name    string
		body    bool
		wantErr error
	}{
		{"waiting for headers", false, context.DeadlineExceeded},
		{"body timeout", true, context.DeadlineExceeded},
		{"body cancellation", true, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.body {
					fmt.Fprint(w, `{"search_metadata":`)
					w.(http.Flusher).Flush()
				}
				if tc.wantErr == context.Canceled {
					time.AfterFunc(50*time.Millisecond, cancel)
				}
				<-r.Context().Done()
			}))
			defer srv.Close()
			client := srv.Client()
			client.Timeout = 500 * time.Millisecond
			_, err := performSerpApiSearch(ctx, SearchParams{Query: "go"}, false, srv.URL, client)
			if !errors.Is(err, tc.wantErr) || strings.Contains(err.Error(), "test-key") {
				t.Fatalf("expected sanitized %v, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestSerpApiTransportErrors(t *testing.T) {
	t.Setenv("SERPAPI_API_KEY", "test-key")
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	params := SearchParams{Query: "go"}
	_, err := performSerpApiSearch(t.Context(), params, false, srv.URL, srv.Client())
	if err == nil || strings.Contains(err.Error(), "test-key") || strings.Contains(err.Error(), srv.URL) {
		t.Fatalf("expected sanitized transport error, got %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := PerformSerpApiSearch(ctx, params, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
