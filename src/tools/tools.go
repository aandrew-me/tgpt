package tools

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"github.com/aandrew-me/tgpt/v2/src/bubbletea"
	"github.com/aandrew-me/tgpt/v2/src/client"
	"github.com/aandrew-me/tgpt/v2/src/search"
	http "github.com/bogdanfinn/fhttp"
	"github.com/fatih/color"
)

type FunctionSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type ToolSpec struct {
	Type     string       `json:"type"` // "function"
	Function FunctionSpec `json:"function"`
}

type ToolHandler func(ctx context.Context, args map[string]any) (string, error)

type Registry struct {
	mu       sync.RWMutex
	tools    map[string]ToolSpec
	handlers map[string]ToolHandler
}

var DefaultRegistry = NewRegistry()

func NewRegistry() *Registry {
	return &Registry{
		tools:    make(map[string]ToolSpec),
		handlers: make(map[string]ToolHandler),
	}
}

var AllBuiltinTools = []string{
	"web_search_exa",
	"web_search_firecrawl",
	"web_search_keenable",
	"web_search_sofya",
	"web_search_parallel",
	"web_search_specstream",
	"web_search_searchapi",
	"web_search_webrouter",
	"read_directory",
	"read_file",
	"execute_command",
	"web_fetch",
	"web_fetch_exa",
	"write_file",
	"edit_file",
	"grep",
	"glob",
}

func IsBuiltinTool(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, t := range AllBuiltinTools {
		if t == name {
			return true
		}
	}
	return false
}

func ParseToolList(input string) ([]string, bool) {
	if input == "" {
		return nil, false
	}
	parts := strings.Split(input, ",")
	var toolsList []string
	for _, p := range parts {
		trimmed := strings.ToLower(strings.TrimSpace(p))
		if trimmed == "" {
			continue
		}
		if trimmed == "all" || IsBuiltinTool(trimmed) {
			toolsList = append(toolsList, trimmed)
		} else {
			return nil, false
		}
	}
	if len(toolsList) == 0 {
		return nil, false
	}
	return toolsList, true
}

func (r *Registry) RegisterBuiltinTools(selectedTools ...string) {
	r.registerBuiltinTools(selectedTools...)
}

type contextKey string

const AutoExecKey contextKey = "auto_exec"

// ConfirmedKey marks that any required user confirmation for the current
// tool call has already been obtained (e.g. by PreConfirm), so the tool
// handler should not prompt again.
const ConfirmedKey contextKey = "confirmed"

var bold = color.New(color.Bold)

// confirmAction prompts the user with an interactive yes/no question using Bubble Tea.
var confirmAction = func(prompt string) (bool, error) {
	return bubbletea.ConfirmMenu(prompt, true)
}

var confirmRead = bubbletea.ConfirmMenu

func confirmFileRead(path string) (bool, string, error) {
	if path == "" {
		return false, "Missing file path.", nil
	}
	// A missing terminal also selects the default. Never grant a read implicitly.
	ok, err := confirmRead(fmt.Sprintf("Read %q and send its contents to the requesting provider?", path), false)
	if errors.Is(err, bubbletea.ErrCanceled) || (err == nil && !ok) {
		return false, "File read declined.", nil
	}
	return ok && err == nil, "", err
}

func confirmFileWrite(filePath string, appendMode bool) (bool, string, error) {
	displayPath := filePath
	if !filepath.IsAbs(filePath) {
		var err error
		if runtime.GOOS == "windows" {
			displayPath, err = filepath.Abs(filePath)
		} else {
			// Preserve .. components, which can resolve differently through symlinks.
			var cwd string
			cwd, err = os.Getwd()
			displayPath = strings.TrimSuffix(cwd, "/") + "/" + filePath
		}
		if err != nil {
			return false, "", fmt.Errorf("failed to get absolute file path: %w", err)
		}
	}

	prompt := fmt.Sprintf("\nWrite to file %q?", displayPath)
	cancelMsg := "File write cancelled by user."
	_, statErr := os.Stat(filePath)
	switch {
	case errors.Is(statErr, fs.ErrNotExist):
		prompt = fmt.Sprintf("\nCreate new file %q?", displayPath)
		cancelMsg = "File creation cancelled by user."
	case statErr == nil && appendMode:
		prompt = fmt.Sprintf("\nAppend to file %q?", displayPath)
		cancelMsg = "File append cancelled by user."
	case statErr == nil:
		prompt = fmt.Sprintf("\nFile %q already exists. Overwrite it?", displayPath)
		cancelMsg = "File overwrite cancelled by user."
	}

	confirmed, err := confirmAction(prompt)
	if errors.Is(err, bubbletea.ErrCanceled) {
		return false, cancelMsg, nil
	}
	if err != nil {
		return false, "", err
	}
	if !confirmed {
		return false, cancelMsg, nil
	}
	return true, "", nil
}

// PreConfirm performs any interactive confirmation required for a tool call
// before execution begins. Callers should invoke this on an undeadlined
// context (i.e. before starting a per-execution timeout) so that the time
// spent waiting on user input does not count against the tool's execution
// budget. It returns (proceed, message, err): if proceed is false, message
// contains the cancellation message that should be returned as the tool's
// result without running the handler at all.
func PreConfirm(ctx context.Context, name string, argsJSON string) (bool, string, error) {
	if autoExec, _ := ctx.Value(AutoExecKey).(bool); autoExec && name != "read_file" {
		return true, "", nil
	}

	var args map[string]any
	if argsJSON != "" && argsJSON != "{}" {
		_ = json.Unmarshal([]byte(argsJSON), &args)
	}

	switch name {
	case "read_file":
		filePath, _ := args["path"].(string)
		return confirmFileRead(filePath)
	case "execute_command":
		cmdStr, _ := args["command"].(string)
		confirmed, err := confirmAction(fmt.Sprintf("\nExecute tool shell command: `%s` ?", cmdStr))
		if err != nil {
			if errors.Is(err, bubbletea.ErrCanceled) {
				return false, "Command execution cancelled by user.", nil
			}
			return false, "", err
		}
		if !confirmed {
			return false, "Command execution cancelled by user.", nil
		}
	case "write_file":
		filePath, _ := args["path"].(string)
		appendMode, _ := args["append"].(bool)
		if filePath != "" {
			return confirmFileWrite(filePath, appendMode)
		}
	case "edit_file":
		filePath, _ := args["path"].(string)
		if filePath != "" {
			if _, err := os.Stat(filePath); err == nil {
				confirmed, err := confirmAction(fmt.Sprintf("\nEdit file `%s` ?", filePath))
				if err != nil {
					if errors.Is(err, bubbletea.ErrCanceled) {
						return false, "File edit cancelled by user.", nil
					}
					return false, "", err
				}
				if !confirmed {
					return false, "File edit cancelled by user.", nil
				}
			}
		}
	}

	return true, "", nil
}

func (r *Registry) Register(spec ToolSpec, handler ToolHandler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tools[spec.Function.Name] = spec
	r.handlers[spec.Function.Name] = handler
}

func (r *Registry) Has(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, exists := r.handlers[name]
	return exists
}

func (r *Registry) GetOpenAITools() []any {
	r.mu.RLock()
	defer r.mu.RUnlock()
	res := make([]any, 0, len(r.tools))
	for _, t := range r.tools {
		res = append(res, t)
	}
	return res
}

func (r *Registry) ListSpecs() []ToolSpec {
	r.mu.RLock()
	defer r.mu.RUnlock()
	res := make([]ToolSpec, 0, len(r.tools))
	for _, t := range r.tools {
		res = append(res, t)
	}
	return res
}

func (r *Registry) Execute(ctx context.Context, name string, argsJSON string) (string, error) {
	r.mu.RLock()
	handler, exists := r.handlers[name]
	r.mu.RUnlock()

	if !exists {
		return "", fmt.Errorf("tool %q not found in registry", name)
	}

	var args map[string]any
	if argsJSON != "" && argsJSON != "{}" {
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return "", fmt.Errorf("failed to parse tool arguments: %w", err)
		}
	} else {
		args = make(map[string]any)
	}

	return handler(ctx, args)
}

func (r *Registry) registerBuiltinTools(selectedTools ...string) {
	for _, t := range selectedTools {
		trimmed := strings.ToLower(strings.TrimSpace(t))
		if trimmed == "" || trimmed == "all" || IsBuiltinTool(trimmed) {
			continue
		}
		fmt.Fprintf(os.Stderr, "Warning: unknown tool %q ignored. Available tools: %s\n", t, strings.Join(AllBuiltinTools, ", "))
	}

	shouldRegister := func(name string) bool {
		if len(selectedTools) == 0 {
			return true
		}
		for _, t := range selectedTools {
			trimmed := strings.ToLower(strings.TrimSpace(t))
			if trimmed == "all" || trimmed == name {
				return true
			}
		}
		return false
	}

	// 1. web_search_exa
	if shouldRegister("web_search_exa") {
		r.Register(ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        "web_search_exa",
				Description: "Search the web for up-to-date information on any topic using Exa",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query": map[string]any{
							"type":        "string",
							"description": "The search query",
						},
					},
					"required": []string{"query"},
				},
			},
		}, func(ctx context.Context, args map[string]any) (string, error) {
			query, _ := args["query"].(string)
			if query == "" {
				return "", fmt.Errorf("query parameter is required")
			}
			params := search.SearchParams{Query: query, NumResults: 5}
			res, err := search.PerformExaMCPSearch(params, false)
			if err != nil {
				return "", fmt.Errorf("search failed: %w", err)
			}
			return res, nil
		})
	}

	// 2. web_search_firecrawl
	if shouldRegister("web_search_firecrawl") {
		r.Register(ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        "web_search_firecrawl",
				Description: "Search the web for up-to-date information on any topic using Firecrawl",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query": map[string]any{
							"type":        "string",
							"description": "The search query",
						},
					},
					"required": []string{"query"},
				},
			},
		}, func(ctx context.Context, args map[string]any) (string, error) {
			query, _ := args["query"].(string)
			if query == "" {
				return "", fmt.Errorf("query parameter is required")
			}
			params := search.SearchParams{Query: query, NumResults: 5}
			res, err := search.PerformFirecrawlMCPSearch(params, false)
			if err != nil {
				return "", fmt.Errorf("search failed: %w", err)
			}
			return res, nil
		})
	}

	// 3. web_search_keenable
	if shouldRegister("web_search_keenable") {
		r.Register(ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        "web_search_keenable",
				Description: "Search the web for up-to-date information on any topic using Keenable",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query": map[string]any{
							"type":        "string",
							"description": "The search query",
						},
					},
					"required": []string{"query"},
				},
			},
		}, func(ctx context.Context, args map[string]any) (string, error) {
			query, _ := args["query"].(string)
			if query == "" {
				return "", fmt.Errorf("query parameter is required")
			}
			params := search.SearchParams{Query: query, NumResults: 5}
			res, err := search.PerformKeenableSearch(params, false)
			if err != nil {
				return "", fmt.Errorf("search failed: %w", err)
			}
			return res, nil
		})
	}

	// 4. web_search_sofya
	if shouldRegister("web_search_sofya") {
		r.Register(ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        "web_search_sofya",
				Description: "Search the web for up-to-date information on any topic using Sofya",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query": map[string]any{
							"type":        "string",
							"description": "The search query",
						},
					},
					"required": []string{"query"},
				},
			},
		}, func(ctx context.Context, args map[string]any) (string, error) {
			query, _ := args["query"].(string)
			if query == "" {
				return "", fmt.Errorf("query parameter is required")
			}
			params := search.SearchParams{Query: query, NumResults: 5}
			res, err := search.PerformSofyaSearch(params, false)
			if err != nil {
				return "", fmt.Errorf("search failed: %w", err)
			}
			return res, nil
		})
	}

	// web_search_specstream
	if shouldRegister("web_search_specstream") {
		r.Register(ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        "web_search_specstream",
				Description: "Search the web for up-to-date information on any topic using SpecStream",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query": map[string]any{
							"type":        "string",
							"description": "The search query",
						},
					},
					"required": []string{"query"},
				},
			},
		}, func(ctx context.Context, args map[string]any) (string, error) {
			query, _ := args["query"].(string)
			if query == "" {
				return "", fmt.Errorf("query parameter is required")
			}
			params := search.SearchParams{Query: query, NumResults: 5}
			res, err := search.PerformSpecStreamSearch(params, false)
			if err != nil {
				return "", fmt.Errorf("search failed: %w", err)
			}
			return res, nil
		})
	}

	// web_search_searchapi
	if shouldRegister("web_search_searchapi") {
		r.Register(ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        "web_search_searchapi",
				Description: "Search the web for up-to-date information on any topic using Google results from SearchApi",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query": map[string]any{
							"type":        "string",
							"description": "The search query",
						},
					},
					"required": []string{"query"},
				},
			},
		}, func(ctx context.Context, args map[string]any) (string, error) {
			query, _ := args["query"].(string)
			if query == "" {
				return "", fmt.Errorf("query parameter is required")
			}
			params := search.SearchParams{Query: query, NumResults: 5}
			res, err := search.PerformSearchapiSearch(params, false)
			if err != nil {
				return "", fmt.Errorf("search failed: %w", err)
			}
			return res, nil
		})
	}

	// web_search_webrouter
	if shouldRegister("web_search_webrouter") {
		r.Register(ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        "web_search_webrouter",
				Description: "Search the web for up-to-date information on any topic using WebRouter (no API key required)",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query": map[string]any{
							"type":        "string",
							"description": "The search query",
						},
					},
					"required": []string{"query"},
				},
			},
		}, func(ctx context.Context, args map[string]any) (string, error) {
			query, _ := args["query"].(string)
			if query == "" {
				return "", fmt.Errorf("query parameter is required")
			}
			params := search.SearchParams{Query: query, NumResults: 5}
			res, err := search.PerformWebRouterSearch(ctx, params, false)
			if err != nil {
				return "", fmt.Errorf("search failed: %w", err)
			}
			return res, nil
		})
	}

	// Parallel is available only through the normal built-in tool selection.
	if shouldRegister("web_search_parallel") {
		r.Register(ToolSpec{Type: "function", Function: FunctionSpec{
			Name:        "web_search_parallel",
			Description: "Search the web using Parallel and return source excerpts (no API key required)",
			Parameters: map[string]any{"type": "object", "properties": map[string]any{
				"query":       map[string]any{"type": "string", "description": "The search query"},
				"num_results": map[string]any{"type": "integer", "minimum": 1, "maximum": 20, "description": "Maximum results to return, default 5 (limited locally)"},
				"site_filter": map[string]any{"type": "string", "description": "Optional bare domain, passed as a site: query filter"},
			}, "required": []string{"query"}},
		}}, func(ctx context.Context, args map[string]any) (string, error) {
			query, _ := args["query"].(string)
			site, _ := args["site_filter"].(string)
			limit := 5
			if n, ok := args["num_results"].(float64); ok {
				if n < 1 || n > 20 || n != float64(int(n)) {
					return "", fmt.Errorf("num_results must be an integer from 1 to 20")
				}
				limit = int(n)
			}
			return search.PerformParallelSearch(ctx, search.SearchParams{Query: query, NumResults: limit, SiteFilter: site}, false)
		})
	}

	// 2. read_directory
	if shouldRegister("read_directory") {
		r.Register(ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        "read_directory",
				Description: "List the contents of a directory",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{
							"type":        "string",
							"description": "Directory path (defaults to current directory if empty)",
						},
					},
				},
			},
		}, func(ctx context.Context, args map[string]any) (string, error) {
			dirPath, _ := args["path"].(string)
			if dirPath == "" {
				dirPath = "."
			}
			entries, err := os.ReadDir(dirPath)
			if err != nil {
				return "", fmt.Errorf("failed to read directory: %w", err)
			}
			var out string
			for _, entry := range entries {
				kind := "file"
				if entry.IsDir() {
					kind = "dir"
				}
				info, _ := entry.Info()
				size := int64(0)
				if info != nil {
					size = info.Size()
				}
				out += fmt.Sprintf("[%s] %s (%d bytes)\n", kind, entry.Name(), size)
			}
			if out == "" {
				return "Directory is empty.", nil
			}
			return out, nil
		})
	}

	// 3. read_file
	if shouldRegister("read_file") {
		r.Register(ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        "read_file",
				Description: "Read content from a text file",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{
							"type":        "string",
							"description": "Path to the file to read",
						},
					},
					"required": []string{"path"},
				},
			},
		}, func(ctx context.Context, args map[string]any) (string, error) {
			filePath, _ := args["path"].(string)
			if filePath == "" {
				return "", fmt.Errorf("path parameter is required")
			}
			if confirmed, _ := ctx.Value(ConfirmedKey).(bool); !confirmed {
				if ok, msg, err := confirmFileRead(filePath); !ok {
					return msg, err
				}
			}
			content, err := os.ReadFile(filePath)
			if err != nil {
				return "", fmt.Errorf("failed to read file: %w", err)
			}
			str := string(content)
			runes := []rune(str)
			if len(runes) > 10000 {
				str = string(runes[:10000]) + "\n... [content truncated]"
			}
			return str, nil
		})
	}

	// 4. execute_command
	if shouldRegister("execute_command") {
		r.Register(ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        "execute_command",
				Description: "Execute a shell command",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"command": map[string]any{
							"type":        "string",
							"description": "The shell command line to execute",
						},
					},
					"required": []string{"command"},
				},
			},
		}, func(ctx context.Context, args map[string]any) (string, error) {
			cmdStr, _ := args["command"].(string)
			if cmdStr == "" {
				return "", fmt.Errorf("command parameter is required")
			}

			autoExec, _ := ctx.Value(AutoExecKey).(bool)
			confirmed, _ := ctx.Value(ConfirmedKey).(bool)
			if !autoExec && !confirmed {
				c, err := confirmAction(fmt.Sprintf("\nExecute tool shell command: `%s` ?", cmdStr))
				if err != nil {
					if errors.Is(err, bubbletea.ErrCanceled) {
						return "Command execution cancelled by user.", nil
					}
					return "", err
				}
				if !c {
					return "Command execution cancelled by user.", nil
				}
			}

			var cmd *exec.Cmd
			if runtime.GOOS == "windows" {
				cmd = exec.CommandContext(ctx, "cmd.exe", "/C", cmdStr)
			} else {
				cmd = exec.CommandContext(ctx, "sh", "-c", cmdStr)
			}
			out, err := cmd.CombinedOutput()
			if err != nil {
				return "", fmt.Errorf("command failed with error: %w\nOutput: %s", err, out)
			}
			return string(out), nil
		})
	}

	// 5. web_fetch
	// Fetches content of site, then converts the html to markdown
	if shouldRegister("web_fetch") {
		r.Register(ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        "web_fetch",
				Description: "Fetch and clean webpage content into structured Markdown",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"url": map[string]any{
							"type":        "string",
							"description": "The URL to fetch content from",
						},
					},
					"required": []string{"url"},
				},
			},
		}, func(ctx context.Context, args map[string]any) (string, error) {
			fetchURL, _ := args["url"].(string)
			if fetchURL == "" {
				return "", fmt.Errorf("url parameter is required")
			}

			if !strings.HasPrefix(fetchURL, "http://") && !strings.HasPrefix(fetchURL, "https://") {
				fetchURL = "https://" + fetchURL
			}

			return fetchPageDirect(ctx, fetchURL)
		})
	}

	// 5b. web_fetch_exa
	// The same job through Exa's crawler: Exa renders the page in its own browser, so this works
	// where web_fetch hits a bot challenge or a JavaScript-only page.
	if shouldRegister("web_fetch_exa") {
		r.Register(ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        "web_fetch_exa",
				Description: "Fetch a webpage through Exa's crawler into clean Markdown; use when web_fetch is blocked by a bot challenge or the page needs JavaScript",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"url": map[string]any{
							"type":        "string",
							"description": "The URL to fetch content from",
						},
					},
					"required": []string{"url"},
				},
			},
		}, func(ctx context.Context, args map[string]any) (string, error) {
			fetchURL, _ := args["url"].(string)
			if fetchURL == "" {
				return "", fmt.Errorf("url parameter is required")
			}

			if !strings.HasPrefix(fetchURL, "http://") && !strings.HasPrefix(fetchURL, "https://") {
				fetchURL = "https://" + fetchURL
			}

			if !exaFetchAllowed(fetchURL) {
				return "", fmt.Errorf("refusing to send %s to Exa: private, intranet or credentialed URL", fetchURL)
			}

			return search.ExaFetchContent(ctx, fetchURL, maxWebFetchRunes)
		})
	}

	// 6. write_file
	if shouldRegister("write_file") {
		r.Register(ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        "write_file",
				Description: "Write content to a file",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{
							"type":        "string",
							"description": "Path to the file to write",
						},
						"content": map[string]any{
							"type":        "string",
							"description": "Content to write to the file",
						},
						"append": map[string]any{
							"type":        "boolean",
							"description": "If true, append content to the file instead of overwriting it (defaults to false)",
						},
					},
					"required": []string{"path", "content"},
				},
			},
		}, func(ctx context.Context, args map[string]any) (string, error) {
			filePath, _ := args["path"].(string)
			if filePath == "" {
				return "", fmt.Errorf("path parameter is required")
			}
			content, ok := args["content"].(string)
			if !ok {
				return "", fmt.Errorf("content parameter is required")
			}
			appendMode, _ := args["append"].(bool)

			autoExec, _ := ctx.Value(AutoExecKey).(bool)
			confirmed, _ := ctx.Value(ConfirmedKey).(bool)
			if !autoExec && !confirmed {
				proceed, cancelMsg, err := confirmFileWrite(filePath, appendMode)
				if !proceed {
					return cancelMsg, err
				}
			}

			dir := filepath.Dir(filePath)
			if dir != "" && dir != "." {
				if err := os.MkdirAll(dir, 0755); err != nil {
					return "", fmt.Errorf("failed to create parent directories: %w", err)
				}
			}

			if appendMode {
				f, err := os.OpenFile(filePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
				if err != nil {
					return "", fmt.Errorf("failed to open file for appending: %w", err)
				}
				defer f.Close()
				if _, err := f.WriteString(content); err != nil {
					return "", fmt.Errorf("failed to append to file: %w", err)
				}
				return fmt.Sprintf("Successfully appended to %s", filePath), nil
			}

			if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
				return "", fmt.Errorf("failed to write file: %w", err)
			}

			return fmt.Sprintf("Successfully wrote to %s", filePath), nil
		})
	}

	// 7. edit_file
	if shouldRegister("edit_file") {
		r.Register(ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        "edit_file",
				Description: "Edit a file by replacing old_content with new_content",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{
							"type":        "string",
							"description": "Path to the file to edit",
						},
						"old_content": map[string]any{
							"type":        "string",
							"description": "Exact text or code block in the file to be replaced",
						},
						"new_content": map[string]any{
							"type":        "string",
							"description": "New text or code block to replace old_content with",
						},
					},
					"required": []string{"path", "old_content", "new_content"},
				},
			},
		}, func(ctx context.Context, args map[string]any) (string, error) {
			filePath, _ := args["path"].(string)
			if filePath == "" {
				return "", fmt.Errorf("path parameter is required")
			}
			oldContent, ok := args["old_content"].(string)
			if !ok {
				return "", fmt.Errorf("old_content parameter is required")
			}
			if oldContent == "" {
				return "", fmt.Errorf("old_content parameter cannot be empty")
			}
			newContent, ok := args["new_content"].(string)
			if !ok {
				return "", fmt.Errorf("new_content parameter is required")
			}
			if oldContent == newContent {
				return "", fmt.Errorf("old_content and new_content are identical; no changes to make")
			}

			if _, err := os.Stat(filePath); err != nil {
				return "", fmt.Errorf("failed to read file for editing: %w", err)
			}

			autoExec, _ := ctx.Value(AutoExecKey).(bool)
			confirmed, _ := ctx.Value(ConfirmedKey).(bool)
			if !autoExec && !confirmed {
				c, err := confirmAction(fmt.Sprintf("\nEdit file `%s` ?", filePath))
				if err != nil {
					if errors.Is(err, bubbletea.ErrCanceled) {
						return "File edit cancelled by user.", nil
					}
					return "", err
				}
				if !c {
					return "File edit cancelled by user.", nil
				}
			}

			data, err := os.ReadFile(filePath)
			if err != nil {
				return "", fmt.Errorf("failed to read file for editing: %w", err)
			}

			fileStr := string(data)
			// Models send "\n" even when the file uses "\r\n", so retry with
			// the file's own line endings and keep them in the replacement.
			if !strings.Contains(fileStr, oldContent) && strings.Contains(fileStr, "\r\n") {
				oldContent = toCRLF(oldContent)
				newContent = toCRLF(newContent)
			}
			count := strings.Count(fileStr, oldContent)
			if count == 0 {
				return "", fmt.Errorf("old_content not found in %s", filePath)
			}
			if count > 1 {
				return "", fmt.Errorf("old_content appears %d times in %s; please provide more surrounding context to make it unique", count, filePath)
			}

			updatedStr := strings.Replace(fileStr, oldContent, newContent, 1)
			if err := os.WriteFile(filePath, []byte(updatedStr), 0644); err != nil {
				return "", fmt.Errorf("failed to write edited file: %w", err)
			}

			return fmt.Sprintf("Successfully edited %s", filePath), nil
		})
	}

	// 8. grep
	if shouldRegister("grep") {
		r.Register(ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        "grep",
				Description: "Search file contents using regular expressions",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"pattern": map[string]any{
							"type":        "string",
							"description": "Regular expression pattern to search for",
						},
						"path": map[string]any{
							"type":        "string",
							"description": "Directory or file path to search in (defaults to current directory)",
						},
						"include": map[string]any{
							"type":        "string",
							"description": "Optional file filter: a glob (e.g. '*.go', '**/*.{ts,tsx}', 'src/**/*.go'; with a '/' it is matched against the path relative to 'path'), or a plain file name or extension (e.g. 'package.json', 'go')",
						},
					},
					"required": []string{"pattern"},
				},
			},
		}, func(ctx context.Context, args map[string]any) (string, error) {
			pattern, _ := args["pattern"].(string)
			if pattern == "" {
				return "", fmt.Errorf("pattern parameter is required")
			}
			re, err := regexp.Compile(pattern)
			if err != nil {
				return "", fmt.Errorf("invalid regular expression: %w", err)
			}

			searchPath, _ := args["path"].(string)
			if searchPath == "" {
				searchPath = "."
			}
			include, _ := args["include"].(string)
			includes := []string{include}
			if !strings.Contains(filepath.ToSlash(include), "/") {
				names, err := expandBraces(include)
				if err != nil {
					return "", fmt.Errorf("invalid include filter: %w", err)
				}
				for _, name := range names {
					// A plain word is a file name ("Makefile") or an extension ("go", ".go").
					if !strings.Contains(name, "*") {
						includes = append(includes, "*."+strings.TrimPrefix(name, "."))
					}
				}
			}
			included, err := globMatcher(includes...)
			if err != nil {
				return "", fmt.Errorf("invalid include filter: %w", err)
			}

			info, err := os.Stat(searchPath)
			if err != nil {
				return "", fmt.Errorf("failed to access path: %w", err)
			}

			var matches []string
			matchCount := 0
			maxMatches := 200

			searchFile := func(filePath, relPath string) error {
				if include != "" && !included(relPath) {
					return nil
				}

				f, err := os.Open(filePath)
				if err != nil {
					return nil
				}
				defer f.Close()

				head := make([]byte, 512)
				n, err := f.Read(head)
				if err != nil && err != io.EOF {
					return nil
				}
				if bytes.IndexByte(head[:n], 0) != -1 {
					return nil
				}
				if _, err := f.Seek(0, io.SeekStart); err != nil {
					return nil
				}

				// A bufio.Scanner stops at the first line over its buffer, so one minified bundle
				// line would hide every later line in the file. Read in fragments, keep the first
				// maxGrepLineBytes of a long line and drop the rest.
				reader := bufio.NewReaderSize(f, 64*1024)

				lineNum := 0
				for {
					fragment, isPrefix, err := reader.ReadLine()
					if err != nil {
						break
					}
					lineBytes := append([]byte(nil), fragment...)
					for isPrefix {
						fragment, isPrefix, err = reader.ReadLine()
						if err != nil {
							break
						}
						if room := maxGrepLineBytes - len(lineBytes); room > 0 {
							lineBytes = append(lineBytes, fragment[:min(room, len(fragment))]...)
						}
					}
					lineNum++
					line := string(lineBytes)
					if re.MatchString(line) {
						matches = append(matches, fmt.Sprintf("%s:%d:%s", filePath, lineNum, line))
						matchCount++
						if matchCount >= maxMatches {
							break
						}
					}
				}
				return nil
			}

			if !info.IsDir() {
				_ = searchFile(searchPath, filepath.Base(searchPath))
			} else {
				err = filepath.WalkDir(searchPath, func(p string, d fs.DirEntry, err error) error {
					if err != nil {
						return nil
					}
					if d.IsDir() {
						name := d.Name()
						// A hidden directory passed as the search path is the root of the walk, not something to skip.
						if p != searchPath && strings.HasPrefix(name, ".") && name != "." && name != ".." {
							return filepath.SkipDir
						}
						if name == "node_modules" || name == "vendor" {
							return filepath.SkipDir
						}
						return nil
					}
					if matchCount >= maxMatches {
						return filepath.SkipAll
					}
					relPath, _ := filepath.Rel(searchPath, p)
					return searchFile(p, relPath)
				})
				if err != nil {
					return "", fmt.Errorf("search failed: %w", err)
				}
			}

			if len(matches) == 0 {
				return "No matches found.", nil
			}

			out := strings.Join(matches, "\n")
			if matchCount >= maxMatches {
				out += fmt.Sprintf("\n... [truncated at %d matches]", maxMatches)
			}
			runes := []rune(out)
			if len(runes) > 10000 {
				out = string(runes[:10000]) + "\n... [content truncated]"
			}
			return out, nil
		})
	}

	// 9. glob
	if shouldRegister("glob") {
		r.Register(ToolSpec{
			Type: "function",
			Function: FunctionSpec{
				Name:        "glob",
				Description: "Find files and directories matching a glob pattern",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"pattern": map[string]any{
							"type":        "string",
							"description": "Glob pattern to match files (e.g. '*.go', '**/*.json', 'src/*.{ts,tsx}')",
						},
						"path": map[string]any{
							"type":        "string",
							"description": "Directory path to start search from (defaults to current directory)",
						},
					},
					"required": []string{"pattern"},
				},
			},
		}, func(ctx context.Context, args map[string]any) (string, error) {
			pattern, _ := args["pattern"].(string)
			if pattern == "" {
				return "", fmt.Errorf("pattern parameter is required")
			}
			searchPath, _ := args["path"].(string)
			if searchPath == "" {
				searchPath = "."
			}

			var matches []string
			maxMatches := 500

			matchesPattern, err := globMatcher(pattern)
			if err != nil {
				return "", fmt.Errorf("invalid glob pattern: %w", err)
			}

			err = filepath.WalkDir(searchPath, func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if d.IsDir() {
					name := d.Name()
					// A hidden directory passed as the search path is the root of the walk, not something to skip.
					if p != searchPath && strings.HasPrefix(name, ".") && name != "." && name != ".." {
						return filepath.SkipDir
					}
					if name == "node_modules" || name == "vendor" {
						return filepath.SkipDir
					}
				}

				relPath, _ := filepath.Rel(searchPath, p)
				if relPath == "." {
					return nil
				}

				if matchesPattern(relPath) {
					if d.IsDir() {
						matches = append(matches, p+"/")
					} else {
						matches = append(matches, p)
					}
					if len(matches) >= maxMatches {
						return filepath.SkipAll
					}
				}
				return nil
			})
			if err != nil {
				return "", fmt.Errorf("glob search failed: %w", err)
			}

			if len(matches) == 0 {
				return "No matching files found.", nil
			}

			return strings.Join(matches, "\n"), nil
		})
	}
}

// maxGrepLineBytes caps how much of a single line grep matches against.
const maxGrepLineBytes = 1024 * 1024

const firefoxUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:148.0) Gecko/20100101 Firefox/148.0"

// challengePhrases are wording from JavaScript interstitials (Cloudflare, DataDome, ...). Some are
// everyday English ("just a moment", "attention required"), so they only count on error statuses.
var challengePhrases = []string{
	"just a moment",
	"attention required",
	"checking your browser",
	"verifying you are human",
	"verifying connection",
	"enable javascript and cookies to continue",
}

// challengeTokens appear only in the challenge interstitial. The plain "challenge-platform" prefix
// does not qualify: Bot Management and JavaScript Detections inject
// /cdn-cgi/challenge-platform/scripts/jsd/ into ordinary pages.
var challengeTokens = []string{"/cdn-cgi/challenge-platform/h/", "cf_chl_opt"}

// challengeTitles are the <title> texts challenge pages use.
var challengeTitles = append([]string{"verifying your connection", "please wait"}, challengePhrases...)

// isBotChallenge reports an anti-bot interstitial instead of page content. On a 200 the phrases are
// far too common ("just a moment") and the JSD script is injected into real pages, so only the
// <title>, an interstitial-only path, or the cf-mitigated header counts.
func isBotChallenge(status int, mitigated, body string) bool {
	if strings.Contains(strings.ToLower(mitigated), "challenge") {
		return true
	}

	low := strings.ToLower(body)

	if status >= 400 {
		// An error page carries no real content, so a phrase anywhere is enough, but only for the
		// statuses challenges use: a 404 that happens to say "just a moment" stays a 404.
		switch status {
		case 401, 403, 429, 503:
			return containsAny(low, challengePhrases)
		}
		return false
	}

	if containsAny(pageTitle(low), challengeTitles) {
		return true
	}
	return len(body) < 20000 && containsAny(low, challengeTokens)
}

// pageTitle returns the lowercased text of the first <title> element.
func pageTitle(lowBody string) string {
	i := strings.Index(lowBody, "<title")
	if i < 0 {
		return ""
	}
	open := strings.Index(lowBody[i:], ">")
	end := strings.Index(lowBody[i:], "</title>")
	if open < 0 || end < open {
		return ""
	}
	return strings.TrimSpace(lowBody[i+open+1 : i+end])
}

func containsAny(s string, needles []string) bool {
	for _, n := range needles {
		if strings.Contains(s, n) {
			return true
		}
	}
	return false
}

const maxWebFetchRunes = 12000

// fetchPageDirect is the free path: the shared browser-emulating client plus HTML-to-Markdown.
func fetchPageDirect(ctx context.Context, fetchURL string) (string, error) {
	httpClient, err := client.DefaultPageClient()
	if err != nil {
		return "", fmt.Errorf("failed to create HTTP client: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "GET", fetchURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}
	// Firefox UA and header order to match the client's Firefox TLS profile: a Chrome UA
	// next to a Firefox ClientHello is itself a bot signal. Accept-Encoding is left to the
	// transport so it decompresses gzip itself.
	req.Header = http.Header{
		"user-agent":                {firefoxUA},
		"accept":                    {"text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8"},
		"accept-language":           {"en-US,en;q=0.5"},
		"upgrade-insecure-requests": {"1"},
		"sec-fetch-dest":            {"document"},
		"sec-fetch-mode":            {"navigate"},
		"sec-fetch-site":            {"none"},
		"sec-fetch-user":            {"?1"},
		http.HeaderOrderKey: {
			"user-agent", "accept", "accept-language", "upgrade-insecure-requests",
			"sec-fetch-dest", "sec-fetch-mode", "sec-fetch-site", "sec-fetch-user",
		},
	}

	res, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch URL: %w", err)
	}
	defer res.Body.Close()

	bodyBytes, err := io.ReadAll(res.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response body: %w", err)
	}

	if isBotChallenge(res.StatusCode, res.Header.Get("cf-mitigated"), string(bodyBytes)) {
		return "", fmt.Errorf("fetch blocked by a bot challenge (HTTP %d); the page needs JavaScript to clear it, which this client cannot run (try web_fetch_exa)", res.StatusCode)
	}

	if res.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP error %d: %s", res.StatusCode, res.Status)
	}

	conv := converter.NewConverter(
		converter.WithPlugins(
			base.NewBasePlugin(),
			commonmark.NewCommonmarkPlugin(),
		),
	)

	tagsToRemove := []string{"nav", "footer", "header", "aside", "iframe", "svg"}
	for _, tag := range tagsToRemove {
		conv.Register.TagType(tag, converter.TagTypeRemove, converter.PriorityStandard)
	}

	markdown, err := conv.ConvertString(
		string(bodyBytes),
		converter.WithDomain(fetchURL),
	)
	if err != nil {
		return string(bodyBytes), nil
	}

	if strings.TrimSpace(markdown) == "" {
		return "", fmt.Errorf("fetched %s (HTTP %d) but found no readable text; the page is probably rendered by JavaScript", fetchURL, res.StatusCode)
	}

	rMarkdown := []rune(markdown)
	if len(rMarkdown) > maxWebFetchRunes {
		markdown = string(rMarkdown[:maxWebFetchRunes]) + "\n\n... [content truncated]"
	}

	return markdown, nil
}

// exaFetchAllowed keeps private hosts and credentialed URLs off Exa's servers; only public
// FQDNs go out.
func exaFetchAllowed(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.User != nil {
		return false
	}
	host := u.Hostname()
	// A single-label host is an intranet name.
	if host == "" || !strings.Contains(host, ".") {
		return false
	}
	if strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".localdomain") {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return !(ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsLinkLocalMulticast())
	}
	return true
}

func toCRLF(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}

// globMatcher returns a function that reports whether a path relative to the search root matches
// any of the glob patterns. A pattern without "/" is matched against the last path element only.
func globMatcher(patterns ...string) (func(relPath string) bool, error) {
	var matchers []func(rel string) bool
	for _, pattern := range patterns {
		pattern = filepath.ToSlash(pattern)
		hasPath := strings.Contains(pattern, "/")
		globs, err := expandBraces(pattern)
		if err != nil {
			return nil, err
		}
		for _, glob := range globs {
			// Relative paths never start with "./", so "./src/*.go" must match as "src/*.go".
			for strings.HasPrefix(glob, "./") {
				glob = glob[2:]
			}
			if hasPath && strings.Contains(glob, "**") {
				if re, err := compileDoubleStarGlob(glob); err == nil {
					matchers = append(matchers, re.MatchString)
				}
				continue
			}
			matchers = append(matchers, func(rel string) bool {
				if !hasPath {
					rel = path.Base(rel)
				}
				// Both sides use "/" here, so use path.Match: on Windows,
				// filepath.Match lets "*" and "?" match "/" as well.
				matched, _ := path.Match(glob, rel)
				return matched
			})
		}
	}
	return func(relPath string) bool {
		rel := filepath.ToSlash(relPath)
		for _, matches := range matchers {
			if matches(rel) {
				return true
			}
		}
		return false
	}, nil
}

// maxBraceExpansions limits how many patterns one pattern can expand to: every "{a,b}" doubles them.
const maxBraceExpansions = 1000

// expandBraces turns "*.{ts,tsx}" into "*.ts" and "*.tsx". As in a shell, braces that are
// unbalanced or hold no comma are left as they are.
func expandBraces(pattern string) ([]string, error) {
	var expanded []string
	pending := []string{pattern}
	for len(pending) > 0 {
		next := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		alternatives := expandFirstBraces(next)
		if alternatives == nil {
			expanded = append(expanded, next)
			continue
		}
		pending = append(pending, alternatives...)
		if len(expanded)+len(pending) > maxBraceExpansions {
			return nil, fmt.Errorf("braces expand to more than %d patterns", maxBraceExpansions)
		}
	}
	return expanded, nil
}

// expandFirstBraces expands the first "{a,b}" of pattern, or returns nil if there is none.
func expandFirstBraces(pattern string) []string {
	for start := 0; start < len(pattern); start += globTokenLen(pattern[start:]) {
		if pattern[start] != '{' {
			continue
		}
		var parts []string
		depth, from := 0, start+1
		for i := start; i < len(pattern); i += globTokenLen(pattern[i:]) {
			switch pattern[i] {
			case '{':
				depth++
			case '}':
				depth--
			case ',':
				if depth == 1 {
					parts = append(parts, pattern[from:i])
					from = i + 1
				}
			}
			if depth > 0 {
				continue
			}
			if parts == nil {
				break
			}
			parts = append(parts, pattern[from:i])
			for j, part := range parts {
				parts[j] = pattern[:start] + part + pattern[i+1:]
			}
			return parts
		}
	}
	return nil
}

// globTokenLen returns the length of the escaped character, character class or
// single byte that pattern starts with. Braces in the first two are literal.
func globTokenLen(pattern string) int {
	switch pattern[0] {
	case '\\':
		return min(2, len(pattern))
	case '[':
		for i := 1; i < len(pattern); i++ {
			switch pattern[i] {
			case '\\':
				i++
			case ']':
				return i + 1
			}
		}
	}
	return 1
}

func compileDoubleStarGlob(pattern string) (*regexp.Regexp, error) {
	var b strings.Builder
	b.WriteByte('^')
	for i := 0; i < len(pattern); {
		switch {
		case (i == 0 || pattern[i-1] == '/') && strings.HasPrefix(pattern[i:], "**/"):
			b.WriteString("(?:.+/)?")
			i += 3
		case strings.HasPrefix(pattern[i:], "**"):
			b.WriteString(".*")
			i += 2
		case pattern[i] == '*':
			b.WriteString("[^/]*")
			i++
		case pattern[i] == '?':
			b.WriteString("[^/]")
			i++
		case pattern[i] == '[':
			n, err := writeGlobCharClass(&b, pattern[i:])
			if err != nil {
				return nil, err
			}
			i += n
		case pattern[i] == '\\':
			if i+1 >= len(pattern) {
				return nil, path.ErrBadPattern
			}
			_, size := utf8.DecodeRuneInString(pattern[i+1:])
			b.WriteString(regexp.QuoteMeta(pattern[i+1 : i+1+size]))
			i += 1 + size
		default:
			_, size := utf8.DecodeRuneInString(pattern[i:])
			b.WriteString(regexp.QuoteMeta(pattern[i : i+size]))
			i += size
		}
	}
	b.WriteByte('$')
	return regexp.Compile(b.String())
}

func writeGlobCharClass(b *strings.Builder, pattern string) (int, error) {
	i := 1
	if i >= len(pattern) {
		return 0, path.ErrBadPattern
	}
	negated := false
	if pattern[i] == '^' || pattern[i] == '!' {
		negated = true
		i++
	}

	readRune := func() (rune, error) {
		if i >= len(pattern) {
			return 0, path.ErrBadPattern
		}
		if pattern[i] == '\\' {
			i++
			if i >= len(pattern) {
				return 0, path.ErrBadPattern
			}
		}
		r, size := utf8.DecodeRuneInString(pattern[i:])
		i += size
		return r, nil
	}

	var cls strings.Builder
	cls.WriteByte('[')
	if negated {
		cls.WriteString("^/")
	}

	elemCount := 0
	wroteAny := negated
	for i < len(pattern) {
		if pattern[i] == ']' {
			if elemCount == 0 {
				return 0, path.ErrBadPattern
			}
			if !wroteAny {
				// Positive class only contained '/', which cannot match inside a path segment.
				b.WriteString(`[^\s\S]`)
				return i + 1, nil
			}
			cls.WriteByte(']')
			b.WriteString(cls.String())
			return i + 1, nil
		}

		lo, err := readRune()
		if err != nil {
			return 0, err
		}
		hi := lo
		if i < len(pattern) && pattern[i] == '-' && i+1 < len(pattern) && pattern[i+1] != ']' {
			i++ // consume '-'
			hi, err = readRune()
			if err != nil {
				return 0, err
			}
			if hi < lo {
				return 0, path.ErrBadPattern
			}
		}
		elemCount++

		if !negated && lo <= '/' && '/' <= hi {
			if lo < '/' {
				writeRegexClassRange(&cls, lo, '/'-1)
				wroteAny = true
			}
			if hi > '/' {
				writeRegexClassRange(&cls, '/'+1, hi)
				wroteAny = true
			}
			continue
		}
		writeRegexClassRange(&cls, lo, hi)
		wroteAny = true
	}
	return 0, path.ErrBadPattern
}

func writeRegexClassRange(b *strings.Builder, lo, hi rune) {
	writeRegexClassRune(b, lo)
	if hi != lo {
		b.WriteByte('-')
		writeRegexClassRune(b, hi)
	}
}

func writeRegexClassRune(b *strings.Builder, r rune) {
	switch r {
	case '\\', '-', ']', '[', '^':
		b.WriteByte('\\')
	}
	b.WriteRune(r)
}
