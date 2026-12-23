package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/aandrew-me/tgpt/v2/src/structs"
)

type contextDevRoundTripper func(*http.Request) (*http.Response, error)

func (f contextDevRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestContextDevSearchRequest(t *testing.T) {
	unicodeQuery := strings.Repeat("日", 500)
	for _, tc := range []struct {
		name   string
		params SearchParams
		want   string
	}{
		{"default", SearchParams{Query: " Go release history "}, `{"query":"Go release history","limit":5,"index":{"id":"web"}}`},
		{"bounded URL", SearchParams{Query: "Go release history", NumResults: 99, SiteFilter: " https://Go.Dev./doc/?x=1#top "}, `{"query":"Go release history","limit":10,"index":{"id":"web","includeDomains":["go.dev"]}}`},
		{"one result and 500 runes", SearchParams{Query: unicodeQuery, NumResults: 1, SiteFilter: "Go.Dev"}, fmt.Sprintf(`{"query":%q,"limit":1,"index":{"id":"web","includeDomains":["go.dev"]}}`, unicodeQuery)},
		{"negative limit", SearchParams{Query: "Go release history", NumResults: -3}, `{"query":"Go release history","limit":5,"index":{"id":"web"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			httpClient := &http.Client{Transport: contextDevRoundTripper(func(req *http.Request) (*http.Response, error) {
				calls++
				if req.Method != http.MethodPost || req.URL.String() != "https://api.context.dev/v1/search" {
					t.Errorf("request: %s %s", req.Method, req.URL)
				}
				if req.Header.Get("Authorization") != "Bearer synthetic-context-key" ||
					req.Header.Get("Content-Type") != "application/json" || req.Header.Get("Accept") != "application/json" {
					t.Error("wrong search headers")
				}
				defer req.Body.Close()
				var got, want any
				if err := json.NewDecoder(req.Body).Decode(&got); err != nil {
					t.Fatalf("decode request: %v", err)
				}
				if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
					t.Fatalf("decode fixture: %v", err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("body = %#v, want %#v", got, want)
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(`{"results":[{"url":"https://go.dev/doc/","title":"Go documentation"}]}`)),
				}, nil
			})}
			results, err := contextDevSearch(tc.params, " synthetic-context-key ", httpClient, false)
			if err != nil || len(results) != 1 || calls != 1 {
				t.Fatalf("expected one request and one result; calls=%d, results=%v, err=%v", calls, results, err)
			}
		})
	}
}

func TestContextDevSearchPreflight(t *testing.T) {
	httpClient := &http.Client{Transport: contextDevRoundTripper(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid search must not send an HTTP request")
		return nil, nil
	})}
	for _, tc := range []struct {
		key, query, site, want string
	}{
		{" ", "release history", "", "Context.dev requires CONTEXT_DEV_API_KEY"},
		{"synthetic-context-key", "  ", "", "Context.dev search requires a query"},
		{"synthetic-context-key", strings.Repeat("日", 501), "", "Context.dev search requires a query"},
		{"synthetic-context-key", "bad\xff", "", "Context.dev search requires a query"},
		{"synthetic-context-key", "q", "https://user:pass@go.dev/doc", "Context.dev site filter must be"},
		{"synthetic-context-key", "q", "ftp://go.dev/doc", "Context.dev site filter must be"},
		{"synthetic-context-key", "q", "https://go.dev:443/doc", "Context.dev site filter must be"},
		{"synthetic-context-key", "q", "go.dev/doc", "Context.dev site filter must be"},
		{"synthetic-context-key", "q", "foo..go.dev", "Context.dev site filter must be"},
		{"synthetic-context-key", "q", "https://127.0.0.1/doc", "Context.dev site filter must be"},
	} {
		params := SearchParams{Query: tc.query, SiteFilter: tc.site}
		if _, err := contextDevSearch(params, tc.key, httpClient, false); err == nil || !strings.HasPrefix(err.Error(), tc.want) {
			t.Errorf("preflight error = %v, want %q", err, tc.want)
		}
	}
}

func TestContextDevMissingKeyStopsBeforeOptimization(t *testing.T) {
	t.Setenv("CONTEXT_DEV_API_KEY", "")
	t.Setenv("AI_API_KEY", "synthetic-model-key")
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		t.Setenv(name, "")
	}
	var calls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer model.Close()
	params := structs.Params{Provider: "openai", Url: model.URL, ApiKey: "synthetic-model-key"}
	_, err := ProcessSearchWithConfirmation("release history", params, false, true, true, nil, "contextdev")
	if !errors.Is(err, errContextDevMissingKey) || calls.Load() != 0 {
		t.Fatalf("model calls=%d, err=%v; want missing key before model work", calls.Load(), err)
	}
	if err := CheckSearchCredentials("exa"); err != nil {
		t.Fatalf("Context.dev credential check affected Exa: %v", err)
	}
}

func TestContextDevSearchSafeErrors(t *testing.T) {
	const key = "synthetic-context-key"
	for _, tc := range []struct {
		name, response, want string
		status               int
		transportErr         error
	}{
		{"redirect", key, "Context.dev search returned HTTP 307", http.StatusTemporaryRedirect, nil},
		{"unauthorized", key, "Context.dev search returned HTTP 401", http.StatusUnauthorized, nil},
		{"rate limit", key, "Context.dev search returned HTTP 429", http.StatusTooManyRequests, nil},
		{"malformed", key, "invalid Context.dev search response", http.StatusOK, nil},
		{"missing results", `{"error":"synthetic-context-key"}`, "invalid Context.dev search response", http.StatusOK, nil},
		{"null results", `{"results":null}`, "invalid Context.dev search response", http.StatusOK, nil},
		{"no hits", `{"results":[]}`, "Context.dev search returned no usable results", http.StatusOK, nil},
		{"all unusable", `{"results":[{"url":"/relative"},{"url":"file:///tmp/private"}]}`, "Context.dev search returned no usable results", http.StatusOK, nil},
		{"oversized", strings.Repeat(" ", contextDevMaxResponseBytes+1), "Context.dev search response exceeds 1 MiB", http.StatusOK, nil},
		{"transport", "", "could not reach Context.dev search", 0, errors.New(key)},
		{"timeout", "", "Context.dev search timed out", 0, fmt.Errorf("%s: %w", key, context.DeadlineExceeded)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			httpClient := &http.Client{Transport: contextDevRoundTripper(func(req *http.Request) (*http.Response, error) {
				calls++
				if calls > 1 {
					t.Fatalf("unexpected follow-up request to %v", req.URL)
				}
				if req.Body != nil {
					req.Body.Close()
				}
				if tc.transportErr != nil {
					return nil, tc.transportErr
				}
				header := make(http.Header)
				header.Set("Location", "https://api.context.dev/redirected")
				return &http.Response{
					StatusCode: tc.status,
					Header:     header,
					Body:       io.NopCloser(strings.NewReader(tc.response)),
				}, nil
			})}
			_, err := contextDevSearch(SearchParams{Query: "test search"}, key, httpClient, false)
			if err == nil || err.Error() != tc.want || calls != 1 {
				t.Errorf("calls=%d, error=%v; want one request and %q", calls, err, tc.want)
			}
		})
	}
}

func TestContextDevResultFormatting(t *testing.T) {
	fixture := `{"results":[
		{"url":"javascript:alert(0)"},
		{"url":"https://user:pass@go.dev/"},
		{"url":"https://go.dev/%73ynthetic-context-key"},
		{"url":"/guide"},
		{"url":"https://go.dev/doc/devel/release","title":"Go\nRelease History","description":"Release notes with \u001b synthetic-context-key","published_at":"2026-12-01T11:23:00Z"},
		{"url":"https://go.dev/doc/","title":"","description":"","published_at":null},
		{"url":"https://go.dev/not-requested"}
	]}`
	results, err := parseContextDevResponse([]byte(fixture), "synthetic-context-key", 2)
	want := []SearchResult{
		{Title: "Go Release History", URL: "https://go.dev/doc/devel/release", Snippet: "(published 2026-12-01) Release notes with [redacted]"},
		{Title: "https://go.dev/doc/", URL: "https://go.dev/doc/"},
	}
	if err != nil || !reflect.DeepEqual(results, want) {
		t.Fatalf("results=%+v, err=%v; want %+v", results, err, want)
	}
}
