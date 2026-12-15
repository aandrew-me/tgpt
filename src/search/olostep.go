package search

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/aandrew-me/tgpt/v2/src/client"
)

const olostepEndpoint = "https://api.olostep.com/v1/searches"

// olostepScrapeTimeout is the wallclock budget, in seconds, that Olostep gives
// the scraping of all returned links. Links still loading after it come back
// without content.
const olostepScrapeTimeout = 25

// OlostepSearchRequest is the body of an Olostep search. With scrape_options
// each returned link also carries the page as markdown, so no content
// extractor is needed.
type OlostepSearchRequest struct {
	Query          string                `json:"query"`
	Limit          int                   `json:"limit"`
	IncludeDomains []string              `json:"include_domains,omitempty"`
	ScrapeOptions  *OlostepScrapeOptions `json:"scrape_options,omitempty"`
}

// OlostepScrapeOptions asks Olostep to scrape every returned link.
type OlostepScrapeOptions struct {
	Formats []string `json:"formats"`
	Timeout int      `json:"timeout"`
}

// OlostepSearchResponse holds the part of an Olostep search reply that tgpt
// uses: the links and their page content.
type OlostepSearchResponse struct {
	Result struct {
		Links []struct {
			URL             string `json:"url"`
			Title           string `json:"title"`
			Description     string `json:"description"`
			MarkdownContent string `json:"markdown_content"`
			PublishedAt     string `json:"published_at"`
		} `json:"links"`
	} `json:"result"`
}

// olostepRequestBody builds the JSON body of an Olostep search. The site
// filter uses the include_domains field, and the result count is kept within
// the API's 1 to 25.
func olostepRequestBody(params SearchParams) ([]byte, error) {
	limit := params.NumResults
	if limit <= 0 {
		limit = 5
	}
	if limit > 25 {
		limit = 25
	}

	body := OlostepSearchRequest{
		Query: params.Query,
		Limit: limit,
		ScrapeOptions: &OlostepScrapeOptions{
			Formats: []string{"markdown"},
			Timeout: olostepScrapeTimeout,
		},
	}
	if params.SiteFilter != "" {
		body.IncludeDomains = []string{params.SiteFilter}
	}
	return json.Marshal(body)
}

// olostepSearch performs the actual Olostep search API call. The key is sent
// as a bearer token.
func olostepSearch(params SearchParams, apiKey, endpoint string, httpClient *http.Client, verbose bool) ([]SearchResult, error) {
	payload, err := olostepRequestBody(params)
	if err != nil {
		return nil, fmt.Errorf("failed to build request: %v", err)
	}

	if verbose {
		fmt.Printf("Calling Olostep: POST %s %s\n", endpoint, string(payload))
	}

	req, err := http.NewRequest("POST", endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %v", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("User-Agent", "TGPT/2.11.0")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute search request: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read search response: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		// Olostep errors are {"message": "..."}; show the message.
		var apiErr struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(body, &apiErr) == nil && apiErr.Message != "" {
			return nil, fmt.Errorf("search API returned status %d: %s", resp.StatusCode, apiErr.Message)
		}
		return nil, fmt.Errorf("search API returned status %d: %s", resp.StatusCode, string(body))
	}

	return parseOlostepResponse(body, verbose)
}

// parseOlostepResponse converts an Olostep JSON response into search results.
// The page markdown becomes the result content, cut to maxContentPerURL. A
// link whose scrape failed or timed out keeps its description only.
func parseOlostepResponse(body []byte, verbose bool) ([]SearchResult, error) {
	var searchResp OlostepSearchResponse
	if err := json.Unmarshal(body, &searchResp); err != nil {
		return nil, fmt.Errorf("failed to parse search response: %v", err)
	}

	var results []SearchResult
	for _, item := range searchResp.Result.Links {
		if _, err := url.ParseRequestURI(item.URL); err != nil {
			if verbose {
				fmt.Printf("Warning: Skipping invalid URL: %s\n", item.URL)
			}
			continue
		}
		snippet := item.Description
		if date, _, _ := strings.Cut(item.PublishedAt, "T"); date != "" {
			snippet = "(published " + date + ") " + snippet
		}
		content := item.MarkdownContent
		if r := []rune(content); len(r) > maxContentPerURL {
			content = string(r[:maxContentPerURL]) + "..."
		}
		results = append(results, SearchResult{
			Title:   item.Title,
			URL:     item.URL,
			Snippet: snippet,
			Content: content,
		})
	}

	return results, nil
}

// PerformOlostepSearch searches with the Olostep Search API and formats the
// results for the model. It needs OLOSTEP_API_KEY but no content extractor:
// the reply carries each page as markdown.
func PerformOlostepSearch(params SearchParams, verbose bool) (string, error) {
	apiKey := strings.TrimSpace(os.Getenv("OLOSTEP_API_KEY"))
	if apiKey == "" {
		return "", fmt.Errorf("missing required environment variable: OLOSTEP_API_KEY must be set. Please check SEARCH_SETUP.md for configuration instructions")
	}

	httpClient := client.NewStandardHTTPClient(60)
	defer httpClient.CloseIdleConnections()
	results, err := olostepSearch(params, apiKey, olostepEndpoint, httpClient, verbose)
	if err != nil {
		return "", fmt.Errorf("search failed: %v", err)
	}
	return formatResultsForAI(results, params.Query), nil
}
