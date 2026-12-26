package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/aandrew-me/tgpt/v2/src/client"
)

// webrouterPackage is the WebRouter release uvx installs and runs.
const webrouterPackage = "webrouter==0.19.0"

// webrouterTimeout covers the first run too, when uvx downloads WebRouter.
const webrouterTimeout = 90 * time.Second

// webrouterEnvAllowlist is everything the WebRouter process may see. Provider
// API keys (TAVILY_API_KEY, EXA_API_KEY and so on) are left out on purpose, so
// the search stays keyless whatever the user has exported.
var webrouterEnvAllowlist = []string{
	"PATH", "PATHEXT", "HOME", "USERPROFILE", "TMPDIR", "TEMP", "TMP",
	"LANG", "LC_ALL", "SYSTEMROOT", "LOCALAPPDATA", "APPDATA",
	"XDG_CACHE_HOME", "XDG_DATA_HOME", "UV_CACHE_DIR", "UV_PYTHON_INSTALL_DIR",
	"SSL_CERT_FILE", "SSL_CERT_DIR", "NO_PROXY", "no_proxy",
	// uv's package index and TLS settings, for users behind a company mirror
	// or with custom certificates.
	"UV_INDEX_URL", "UV_EXTRA_INDEX_URL", "UV_DEFAULT_INDEX", "UV_INDEX", "UV_NATIVE_TLS",
}

// WebRouterResponse holds the parts of `webrouter search` output tgpt uses.
type WebRouterResponse struct {
	Results []struct {
		URL         string `json:"url"`
		Title       string `json:"title"`
		Description string `json:"description"`
		Content     string `json:"content"`
	} `json:"results"`
}

// runWebRouterCommand runs uvx and returns its stdout. Tests replace it.
var runWebRouterCommand = func(ctx context.Context, args []string, env []string, dir string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "uvx", args...)
	// A child of uvx may hold the output pipes open after uvx exits.
	cmd.WaitDelay = 250 * time.Millisecond
	cmd.Env = env
	cmd.Dir = dir
	return cmd.Output()
}

// webrouterLimit is the result count asked of the CLI and kept from its
// answer: 5 by default, at most 20.
func webrouterLimit(n int) int {
	if n <= 0 {
		return 5
	}
	if n > 20 {
		return 20
	}
	return n
}

// webrouterArgs builds the uvx arguments. The query goes after "--", so a
// query starting with "-" is never read as a flag.
func webrouterArgs(params SearchParams) []string {
	numResults := webrouterLimit(params.NumResults)
	args := []string{
		"--python", ">=3.11", "--from", webrouterPackage, "webrouter", "search",
		"-n", strconv.Itoa(numResults), "--no-data-apis", "--timeout", "30",
	}
	if params.SiteFilter != "" {
		args = append(args, "--include-domain", params.SiteFilter)
	}
	return append(args, "--", params.Query)
}

// webrouterEnv keeps only the allowlisted variables from environ. Windows
// names are case-insensitive, so there a variable matches in any case and is
// passed once, under its upper-case name. tgpt's own proxy setting is passed
// as HTTP_PROXY and HTTPS_PROXY; WebRouter can't use a SOCKS proxy.
func webrouterEnv(environ []string, goos string, proxy string) ([]string, error) {
	values := map[string]string{}
	for _, entry := range environ {
		name, value, ok := strings.Cut(entry, "=")
		if !ok || name == "" {
			continue
		}
		for _, allowed := range webrouterEnvAllowlist {
			if goos != "windows" {
				if name == allowed {
					values[name] = value
				}
				continue
			}
			key := strings.ToUpper(allowed)
			if strings.EqualFold(name, key) {
				// An exact upper-case name wins over another spelling.
				if _, seen := values[key]; !seen || name == key {
					values[key] = value
				}
			}
		}
	}

	proxy = strings.TrimSpace(proxy)
	if proxy != "" && !strings.HasPrefix(proxy, "#") {
		if !strings.HasPrefix(proxy, "http://") && !strings.HasPrefix(proxy, "https://") {
			return nil, fmt.Errorf("WebRouter can't use the configured proxy: only http:// and https:// proxies are supported")
		}
		values["HTTP_PROXY"] = proxy
		values["HTTPS_PROXY"] = proxy
	}

	env := make([]string, 0, len(values))
	for name, value := range values {
		env = append(env, name+"="+value)
	}
	return env, nil
}

// parseWebRouterResponse converts `webrouter search` JSON into search results.
// Only http(s) links are kept.
func parseWebRouterResponse(body []byte, numResults int, verbose bool) ([]SearchResult, error) {
	var resp WebRouterResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse WebRouter output: %v", err)
	}

	var results []SearchResult
	for _, item := range resp.Results {
		if numResults > 0 && len(results) >= numResults {
			break
		}
		parsed, err := url.ParseRequestURI(item.URL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			if verbose {
				fmt.Printf("Warning: Skipping invalid URL: %s\n", item.URL)
			}
			continue
		}
		title := item.Title
		if title == "" {
			title = item.URL
		}
		content := item.Content
		if content == item.Description {
			content = ""
		}
		if r := []rune(content); len(r) > maxContentPerURL {
			content = string(r[:maxContentPerURL]) + "..."
		}
		results = append(results, SearchResult{
			Title:   title,
			URL:     item.URL,
			Snippet: item.Description,
			Content: content,
		})
	}
	return results, nil
}

// webrouterSearch runs one WebRouter search through uvx.
func webrouterSearch(ctx context.Context, params SearchParams, environ []string, goos string, proxy string, verbose bool) ([]SearchResult, error) {
	env, err := webrouterEnv(environ, goos, proxy)
	if err != nil {
		return nil, err
	}
	args := webrouterArgs(params)
	if verbose {
		fmt.Printf("Calling WebRouter: uvx %s\n", strings.Join(args, " "))
	}

	ctx, cancel := context.WithTimeout(ctx, webrouterTimeout)
	defer cancel()
	out, err := runWebRouterCommand(ctx, args, env, os.TempDir())
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, fmt.Errorf("WebRouter needs uv: install it from https://docs.astral.sh/uv/ so that uvx is on PATH")
		}
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("WebRouter search timed out: %w", ctx.Err())
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var exitErr *exec.ExitError
		if verbose && errors.As(err, &exitErr) {
			fmt.Printf("WebRouter stderr: %s\n", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, fmt.Errorf("WebRouter search failed (run with --verbose for details)")
	}
	return parseWebRouterResponse(out, webrouterLimit(params.NumResults), verbose)
}

// PerformWebRouterSearch searches with WebRouter and formats the results for
// the model. It needs no API key and no content extractor, only uv: uvx runs
// the WebRouter CLI as a separate process with provider keys removed from its
// environment. Cancelling ctx stops the uvx process.
func PerformWebRouterSearch(ctx context.Context, params SearchParams, verbose bool) (string, error) {
	results, err := webrouterSearch(ctx, params, os.Environ(), runtime.GOOS, client.GetProxyURL(), verbose)
	if err != nil {
		return "", err
	}
	return formatResultsForAI(results, params.Query), nil
}
