package search

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOlostepRequestBody(t *testing.T) {
	body, err := olostepRequestBody(SearchParams{Query: "docker tutorial", NumResults: 3})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var req OlostepSearchRequest
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("invalid JSON body: %v", err)
	}
	if req.Query != "docker tutorial" || req.Limit != 3 || req.IncludeDomains != nil {
		t.Errorf("unexpected request without site filter: %+v", req)
	}
	if req.ScrapeOptions == nil || len(req.ScrapeOptions.Formats) != 1 || req.ScrapeOptions.Formats[0] != "markdown" || req.ScrapeOptions.Timeout != olostepScrapeTimeout {
		t.Errorf("expected markdown scrape options, got %+v", req.ScrapeOptions)
	}

	body, _ = olostepRequestBody(SearchParams{Query: "docker tutorial", SiteFilter: "reddit.com"})
	req = OlostepSearchRequest{}
	_ = json.Unmarshal(body, &req)
	if req.Limit != 5 || len(req.IncludeDomains) != 1 || req.IncludeDomains[0] != "reddit.com" || req.Query != "docker tutorial" {
		t.Errorf("unexpected request with site filter: %+v", req)
	}

	body, _ = olostepRequestBody(SearchParams{Query: "q", NumResults: 40})
	req = OlostepSearchRequest{}
	_ = json.Unmarshal(body, &req)
	if req.Limit != 25 {
		t.Errorf("expected limit capped at 25, got %d", req.Limit)
	}
}

func TestParseOlostepResponse(t *testing.T) {
	body := []byte(`{
		"id": "search_1",
		"object": "search",
		"credits_consumed": 17,
		"result": {
			"json_hosted_url": "https://example.com/search_1.json",
			"links": [
				{"url": "https://go.dev/blog/go1.13-errors", "title": "Working with Errors in Go 1.13", "description": "Go 1.13 introduces new features to the errors and fmt standard library packages.", "markdown_content": "# Working with Errors in Go 1.13", "published_at": "2019-10-17T00:00:00Z"},
				{"url": "not a url", "title": "Broken link", "description": "should be skipped"},
				{"url": "https://go.dev/doc/effective_go#errors", "title": "Effective Go", "description": "Library routines must often return some sort of error indication.", "markdown_content": null, "published_at": null}
			]
		}
	}`)

	results, err := parseOlostepResponse(body, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results (invalid URL skipped), got %d", len(results))
	}

	if results[0].Title != "Working with Errors in Go 1.13" || results[0].URL != "https://go.dev/blog/go1.13-errors" {
		t.Errorf("unexpected first result: %+v", results[0])
	}
	if results[0].Snippet != "(published 2019-10-17) Go 1.13 introduces new features to the errors and fmt standard library packages." {
		t.Errorf("unexpected first snippet: %q", results[0].Snippet)
	}
	if results[0].Content != "# Working with Errors in Go 1.13" {
		t.Errorf("unexpected first content: %q", results[0].Content)
	}

	// A link whose scrape failed keeps its description and has no content.
	if results[1].Snippet != "Library routines must often return some sort of error indication." || results[1].Content != "" {
		t.Errorf("unexpected second result: %+v", results[1])
	}
}

func TestParseOlostepResponseTruncatesContent(t *testing.T) {
	long := strings.Repeat("日", maxContentPerURL+10)
	body := []byte(fmt.Sprintf(`{"result": {"links": [{"url": "https://example.com", "title": "Long", "description": "d", "markdown_content": %q}]}}`, long))

	results, err := parseOlostepResponse(body, false)
	if err != nil || len(results) != 1 {
		t.Fatalf("results=%+v, error=%v", results, err)
	}
	if got := []rune(results[0].Content); len(got) != maxContentPerURL+3 || !strings.HasSuffix(results[0].Content, "...") {
		t.Errorf("expected content cut to %d runes plus ..., got %d runes", maxContentPerURL, len(got))
	}
}

func TestParseOlostepResponseEmptyAndInvalid(t *testing.T) {
	results, err := parseOlostepResponse([]byte(`{"result": {"links": []}}`), false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("expected no results, got %d", len(results))
	}

	if _, err := parseOlostepResponse([]byte(`not json`), false); err == nil {
		t.Errorf("expected error for invalid JSON")
	}
}

func TestOlostepSearchHTTP(t *testing.T) {
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/searches" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("unexpected Authorization header %q", r.Header.Get("Authorization"))
		}
		if r.URL.RawQuery != "" {
			t.Errorf("nothing should be sent in the URL: %s", r.URL.RawQuery)
		}
		raw, _ := io.ReadAll(r.Body)
		var req OlostepSearchRequest
		if err := json.Unmarshal(raw, &req); err != nil || req.Query != "release notes" || req.Limit != 2 || len(req.IncludeDomains) != 1 || req.IncludeDomains[0] != "go.dev" {
			t.Errorf("unexpected body %s", raw)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status != http.StatusOK {
			fmt.Fprint(w, `{"invalid_api_key": true, "message": "Your API key is invalid."}`)
			return
		}
		fmt.Fprint(w, `{"result": {"links": [{"url": "https://go.dev/doc/devel/release", "title": "Release History", "description": "go1.26 released", "markdown_content": "# Release History"}]}}`)
	}))
	defer server.Close()

	params := SearchParams{Query: "release notes", NumResults: 2, SiteFilter: "go.dev"}
	results, err := olostepSearch(params, "test-key", server.URL+"/v1/searches", server.Client(), false)
	if err != nil || len(results) != 1 || results[0].Title != "Release History" || results[0].Content != "# Release History" {
		t.Fatalf("results=%+v, error=%v", results, err)
	}

	status = http.StatusUnauthorized
	_, err = olostepSearch(params, "test-key", server.URL+"/v1/searches", server.Client(), false)
	if err == nil || !strings.Contains(err.Error(), "status 401: Your API key is invalid.") {
		t.Fatalf("expected the API error message, got %v", err)
	}
}

func TestOlostepRequiresKey(t *testing.T) {
	t.Setenv("OLOSTEP_API_KEY", "")
	if _, err := PerformOlostepSearch(SearchParams{Query: "q", NumResults: 1}, false); err == nil || !strings.Contains(err.Error(), "OLOSTEP_API_KEY") {
		t.Fatalf("Olostep missing-key error: %v", err)
	}
}
