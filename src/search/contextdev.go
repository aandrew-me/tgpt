package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/aandrew-me/tgpt/v2/src/client"
)

const (
	contextDevEndpoint         = "https://api.context.dev/v1/search"
	contextDevMaxResponseBytes = 1 << 20
)

var errContextDevMissingKey = errors.New("Context.dev requires CONTEXT_DEV_API_KEY; see SEARCH_SETUP.md")

// CheckSearchCredentials checks for keys required before starting model work.
func CheckSearchCredentials(provider string) error {
	if provider == "contextdev" && strings.TrimSpace(os.Getenv("CONTEXT_DEV_API_KEY")) == "" {
		return errContextDevMissingKey
	}
	return nil
}

type contextDevSearchRequest struct {
	Query string `json:"query"`
	Limit int    `json:"limit"`
	Index struct {
		ID             string   `json:"id"`
		IncludeDomains []string `json:"includeDomains,omitempty"`
	} `json:"index"`
}

func contextDevSearch(params SearchParams, apiKey string, httpClient *http.Client, verbose bool) ([]SearchResult, error) {
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, errContextDevMissingKey
	}
	query := strings.TrimSpace(params.Query)
	if query == "" || !utf8.ValidString(query) || utf8.RuneCountInString(query) > 500 {
		return nil, fmt.Errorf("Context.dev search requires a query of 1 to 500 characters")
	}
	limit := params.NumResults
	if limit <= 0 {
		limit = 5
	}
	// Zero hits cost no credits; one to ten hits cost one credit.
	limit = min(limit, 10)
	payload := contextDevSearchRequest{Query: query, Limit: limit}
	payload.Index.ID = "web"
	if site := strings.TrimSpace(params.SiteFilter); site != "" {
		host, err := contextDevSiteDomain(site)
		if err != nil {
			return nil, err
		}
		payload.Index.IncludeDomains = []string{host}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("could not encode Context.dev search request")
	}
	req, err := http.NewRequest(http.MethodPost, contextDevEndpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("could not create Context.dev search request")
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	// A redirected request must not carry this key to another URL.
	noRedirects := *httpClient
	noRedirects.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if verbose {
		fmt.Println("Calling Context.dev web search")
	}
	resp, err := noRedirects.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("Context.dev search timed out")
		}
		return nil, fmt.Errorf("could not reach Context.dev search")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Context.dev search returned HTTP %d", resp.StatusCode)
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, contextDevMaxResponseBytes+1))
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("Context.dev search timed out")
		}
		return nil, fmt.Errorf("could not read Context.dev search response")
	}
	if len(body) > contextDevMaxResponseBytes {
		return nil, fmt.Errorf("Context.dev search response exceeds 1 MiB")
	}
	results, err := parseContextDevResponse(body, apiKey, limit)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return nil, fmt.Errorf("Context.dev search returned no usable results")
	}
	return results, nil
}

func contextDevSiteDomain(site string) (string, error) {
	invalid := errors.New("Context.dev site filter must be a DNS domain or an HTTP(S) URL without credentials or a port")
	if strings.Contains(site, "://") {
		parsed, err := url.Parse(site)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
			parsed.User != nil || parsed.Host != parsed.Hostname() {
			return "", invalid
		}
		site = parsed.Hostname()
	}
	host := strings.TrimSuffix(site, ".")
	if len(host) > 253 || !strings.Contains(host, ".") || net.ParseIP(host) != nil {
		return "", invalid
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", invalid
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' {
				return "", invalid
			}
		}
	}
	tld := host[strings.LastIndexByte(host, '.')+1:]
	if strings.Trim(tld, "0123456789") == "" {
		return "", invalid
	}
	return strings.ToLower(host), nil
}

func parseContextDevResponse(body []byte, apiKey string, limit int) ([]SearchResult, error) {
	var response struct {
		Results []struct {
			URL         string `json:"url"`
			Title       string `json:"title"`
			Description string `json:"description"`
			PublishedAt string `json:"published_at"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &response); err != nil || response.Results == nil {
		return nil, fmt.Errorf("invalid Context.dev search response")
	}

	results := make([]SearchResult, 0, min(limit, len(response.Results)))
	for _, item := range response.Results {
		if len(results) == limit {
			break
		}
		link := strings.TrimSpace(item.URL)
		parsed, err := url.Parse(link)
		if err != nil || len(link) > 2048 || parsed.Hostname() == "" || parsed.User != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			continue
		}
		decodedLink, err := url.PathUnescape(link)
		if err != nil || strings.Contains(link, apiKey) || strings.Contains(decodedLink, apiKey) {
			continue
		}
		title := contextDevResultText(item.Title, apiKey)
		if title == "" {
			title = link
		}
		snippet := contextDevResultText(item.Description, apiKey)
		if published, err := time.Parse(time.RFC3339, item.PublishedAt); err == nil {
			snippet = strings.TrimSpace("(published " + published.Format(time.DateOnly) + ") " + snippet)
		}
		results = append(results, SearchResult{Title: title, URL: link, Snippet: snippet})
	}
	return results, nil
}

func contextDevResultText(s, apiKey string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, s)
	s = strings.ReplaceAll(strings.Join(strings.Fields(s), " "), apiKey, "[redacted]")
	if runes := []rune(s); len(runes) > 1000 {
		return string(runes[:1000]) + "..."
	}
	return s
}

func performContextDevSearch(params SearchParams, verbose bool) (string, error) {
	httpClient := client.NewStandardHTTPClient(30)
	defer httpClient.CloseIdleConnections()
	results, err := contextDevSearch(params, os.Getenv("CONTEXT_DEV_API_KEY"), httpClient, verbose)
	if err != nil {
		return "", err
	}
	evidence, err := json.Marshal(results)
	if err != nil {
		return "", fmt.Errorf("could not encode Context.dev search evidence")
	}
	return string(evidence), nil
}
