package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"

	"github.com/aandrew-me/tgpt/v2/src/client"
)

const serpapiEndpoint = "https://serpapi.com/search.json"

// PerformSerpApiSearch searches one page of Google organic results through SerpApi.
func PerformSerpApiSearch(ctx context.Context, params SearchParams, verbose bool) (string, error) {
	httpClient := client.NewStandardHTTPClient(60)
	defer httpClient.CloseIdleConnections()
	// SerpApi authenticates in the query string. Don't forward it in a Referer.
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return performSerpApiSearch(ctx, params, verbose, serpapiEndpoint, httpClient)
}

// Preserve interruptions while waiting for headers or reading the body, but
// never surface the underlying HTTP error, which can include the keyed URL.
func serpapiRequestError(ctx context.Context, err error, fallback string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("SerpApi request timed out: %w", context.DeadlineExceeded)
	}
	return errors.New(fallback)
}

func performSerpApiSearch(ctx context.Context, params SearchParams, verbose bool, endpoint string, httpClient *http.Client) (string, error) {
	query := strings.TrimSpace(params.Query)
	if query == "" {
		return "", fmt.Errorf("query parameter is required")
	}
	apiKey := strings.TrimSpace(os.Getenv("SERPAPI_API_KEY"))
	if apiKey == "" {
		return "", fmt.Errorf("missing required environment variable: SERPAPI_API_KEY must be set. Please check SEARCH_SETUP.md for configuration instructions")
	}
	if site := strings.TrimSpace(params.SiteFilter); site != "" {
		query = "site:" + site + " " + query
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create SerpApi request")
	}
	req.URL.RawQuery = url.Values{"engine": {"google"}, "q": {query}, "api_key": {apiKey}}.Encode()
	req.Header.Set("Accept", "application/json")
	if verbose {
		fmt.Println("Searching Google via SerpApi")
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", serpapiRequestError(ctx, err, "SerpApi request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("SerpApi returned status %d: %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	var data struct {
		Metadata struct {
			Status string `json:"status"`
		} `json:"search_metadata"`
		Information struct {
			State string `json:"organic_results_state"`
		} `json:"search_information"`
		Error   string `json:"error"`
		Organic []struct {
			Title   string `json:"title"`
			Link    string `json:"link"`
			Snippet string `json:"snippet"`
			Date    string `json:"date"`
		} `json:"organic_results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&data); err != nil {
		return "", serpapiRequestError(ctx, err, "invalid SerpApi response")
	}
	// Google no-hit searches can carry an error message even on success.
	if data.Metadata.Status != "Success" || (data.Error != "" && !strings.EqualFold(data.Information.State, "Fully empty")) {
		return "", fmt.Errorf("SerpApi search failed")
	}
	if len(data.Organic) == 0 {
		return "No search results found.", nil
	}
	limit := params.NumResults
	if limit <= 0 {
		limit = 5
	}
	var results []SearchResult
	for _, item := range data.Organic {
		u, err := url.Parse(item.Link)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
			continue
		}
		snippet := item.Snippet
		if item.Date != "" {
			snippet = "(published " + item.Date + ") " + snippet
		}
		results = append(results, SearchResult{Title: item.Title, URL: item.Link, Snippet: snippet})
		if len(results) == limit {
			break
		}
	}
	if len(results) == 0 {
		return "", fmt.Errorf("SerpApi returned no usable result links")
	}
	if _, err := exec.LookPath("is-fast"); err == nil {
		if err := extractContentForResults(ctx, results, verbose, extractContentContext); err != nil {
			return "", err
		}
	}
	formatted := formatResultsForAI(results, params.Query)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return formatted, nil
}
