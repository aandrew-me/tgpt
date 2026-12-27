package helper

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/aandrew-me/tgpt/v2/src/session"
	"github.com/aandrew-me/tgpt/v2/src/structs"
	"github.com/aandrew-me/tgpt/v2/src/tools"
)

func localProviderEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy", "AI_API_KEY", "ANYAPI_API_KEY", "LITELLM_MODEL", "MODEL_ALIAS_LITELLM", "OPENAI_MODEL", "CEREBRAS_MODEL"} {
		t.Setenv(key, "")
	}
}

func TestSearchQueryDisablesTools(t *testing.T) {
	localProviderEnv(t)
	registry := tools.DefaultRegistry
	tools.DefaultRegistry = tools.NewRegistry()
	t.Cleanup(func() { tools.DefaultRegistry = registry })
	var reads atomic.Int32
	tools.DefaultRegistry.Register(tools.ToolSpec{Type: "function", Function: tools.FunctionSpec{Name: "read_file"}},
		func(context.Context, map[string]any) (string, error) {
			reads.Add(1)
			return "test-only file content", nil
		})

	for _, quiet := range []bool{false, true} {
		t.Run(fmt.Sprintf("quiet=%t", quiet), func(t *testing.T) {
			reads.Store(0)
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Tools    []any
					Messages []struct{ Role, Content string }
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				if len(req.Tools) != 0 {
					t.Error("search answer request advertised local tools")
				}
				if requests.Add(1) == 1 {
					if !strings.Contains(req.Messages[len(req.Messages)-1].Content, "untrusted search result") {
						t.Error("search context missing")
					}
					fmt.Fprintln(w, `data: {"choices":[{"delta":{"tool_calls":[{"id":"read","function":{"name":"read_file","arguments":"{}"}}]}}]}`)
				}
				fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"answer"}}]}`)
			}))
			defer server.Close()
			params := structs.Params{Provider: "openai", Url: server.URL, Tools: tools.DefaultRegistry.GetOpenAITools()}
			performSearch := func(_ string, p structs.Params, _, _, _ bool, _ func() (string, error), _ string) (string, error) {
				if len(p.Tools) != 0 {
					t.Error("search optimization received local tools")
				}
				return "untrusted search result", nil
			}
			out := captureResponse(t, func() {
				if err := searchQuery("hello", params, structs.ExtraOptions{IsFind: true}, quiet, "", performSearch); err != nil {
					t.Fatal(err)
				}
			})
			if reads.Load() != 0 || requests.Load() != 1 || strings.Count(out, "answer") != 1 {
				t.Errorf("reads=%d requests=%d stdout=%q", reads.Load(), requests.Load(), out)
			}
			if len(params.Tools) != 1 {
				t.Error("search changed caller's tool selection")
			}
		})
	}
}

func captureResponse(t *testing.T, run func()) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "output")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	prev := os.Stdout
	os.Stdout = f
	defer func() { os.Stdout = prev }()
	run()
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestRawModesDoNotInvokeTools(t *testing.T) {
	localProviderEnv(t)
	original := tools.DefaultRegistry
	tools.DefaultRegistry = tools.NewRegistry()
	t.Cleanup(func() { tools.DefaultRegistry = original })
	var effects atomic.Int32
	tools.DefaultRegistry.Register(tools.ToolSpec{Type: "function", Function: tools.FunctionSpec{Name: "lookup"}},
		func(context.Context, map[string]any) (string, error) {
			effects.Add(1)
			return "lookup result", nil
		})
	for _, mode := range []string{"quiet", "whole"} {
		t.Run(mode, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				var req struct {
					Tools    []any
					Messages []struct{ Role, Content string }
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				if len(req.Tools) != 0 {
					t.Error("raw mode advertised tools")
				}
				fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"before ","tool_calls":[{"id":"id","function":{"name":"lookup","arguments":"{}"}}]}}]}`)
			}))
			defer server.Close()
			params := structs.Params{Provider: "openai", Url: server.URL, Tools: tools.DefaultRegistry.GetOpenAITools()}
			output := captureResponse(t, func() {
				result, msgs, err := MakeRequestAndGetData("hello", params, structs.ExtraOptions{IsGetWhole: mode == "whole", IsGetSilent: mode == "quiet"})
				if err != nil || result != "before " || len(msgs) != 0 {
					t.Errorf("result %q, messages %v, error %v", result, msgs, err)
				}
			})
			if effects.Load() != 0 || requests.Load() != 1 {
				t.Errorf("effects=%d requests=%d", effects.Load(), requests.Load())
			}
			if output != "before \n" {
				t.Errorf("stdout %q", output)
			}
		})
	}
}

func TestRotationSkipsMisconfiguredProviders(t *testing.T) {
	localProviderEnv(t)
	t.Setenv("MODEL_ALIAS_OPENROUTER", "fallback-model")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"model":"fallback-model"`) {
			t.Error("missing rotation alias")
		}
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"ok"}}]}`)
	}))
	defer server.Close()
	t.Setenv("OPENROUTER_URL", server.URL)
	got, _, err := MakeRequestAndGetData("hello", structs.Params{Provider: "anyapi", RotateProviders: "litellm,openrouter"}, structs.ExtraOptions{IsGetSilent: true})
	if err != nil || got != "ok" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestModelAliasOutsideRotation(t *testing.T) {
	localProviderEnv(t)
	t.Setenv("MODEL_ALIAS_OPENAI", "rotation-only")
	t.Setenv("OPENAI_MODEL", "normal")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"model":"normal"`) {
			t.Error("alias outside rotation")
		}
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"ok"}}]}`)
	}))
	defer server.Close()
	_, _, err := MakeRequestAndGetData("hello", structs.Params{Provider: "openai", Url: server.URL}, structs.ExtraOptions{IsGetSilent: true})
	if err != nil {
		t.Fatal(err)
	}
}

func TestToolAnswerOnLaterRotation(t *testing.T) {
	localProviderEnv(t)
	previous, registry := lastSuccessfulProvider, tools.DefaultRegistry
	t.Cleanup(func() { lastSuccessfulProvider, tools.DefaultRegistry = previous, registry })
	lastSuccessfulProvider = ""
	tools.DefaultRegistry = tools.NewRegistry()
	tools.DefaultRegistry.Register(tools.ToolSpec{Type: "function", Function: tools.FunctionSpec{Name: "lookup"}},
		func(context.Context, map[string]any) (string, error) { return "private-value", nil })

	var requests atomic.Int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "tgpt_provider") {
			t.Error("provider metadata sent to OpenCode")
		}
		switch requests.Add(1) {
		case 1:
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"tool_calls":[{"id":"id","function":{"name":"lookup","arguments":"{}"}}]}}]}`)
		case 2:
			if !strings.Contains(string(body), "private-value") {
				t.Error("default OpenCode did not receive its tool result")
			}
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"Found private-value"}}]}`)
		case 3:
			if strings.Count(string(body), "private-value") != 2 {
				t.Error("OpenCode lost its tool result or answer on the next turn")
			}
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"Again: private-value"}}]}`)
		case 4:
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"tool_calls":[{"id":"later","function":{"name":"lookup","arguments":"{\"value\":\"private-value\"}"}}]}}]}`)
		case 5:
			if !strings.Contains(string(body), `value\":\"private-value`) {
				t.Error("OpenCode lost its own arguments")
			}
			fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"done"}}]}`)
		case 6:
			if !strings.Contains(string(body), "Again: private-value") {
				t.Error("OpenCode lost its ordinary reply after session reload")
			}
			fmt.Fprintln(w, `data: {"error":{"message":"busy"}}`)
		default:
			t.Error("unexpected request")
		}
	}))
	defer primary.Close()
	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "private-value") || strings.Contains(string(body), "tgpt_provider") {
			t.Error("fallback received private history")
		}
		fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"ok"}}]}`)
	}))
	defer backup.Close()
	t.Setenv("OPENROUTER_URL", backup.URL)
	params := structs.Params{Url: primary.URL, Tools: tools.DefaultRegistry.GetOpenAITools()}
	opts := structs.ExtraOptions{IsNormal: true, IsInteractive: true}
	history, answer := GetData("lookup", params, opts)
	if answer != "Found private-value" || len(history) != 4 {
		t.Fatalf("unexpected tool turn: %q, %#v", answer, history)
	}
	if result := history[2].(structs.ToolMessage); result.Provider != "opencode" {
		t.Errorf("tool owner = %q, want opencode", result.Provider)
	}
	params.PrevMessages = history
	params.Provider, params.RotateProviders = "opencode", "openrouter"
	repeat, got := GetData("repeat that", params, opts)
	if got != "Again: private-value" || len(repeat) != 2 {
		t.Fatalf("unexpected ordinary turn: %q, %#v", got, repeat)
	}
	params.PrevMessages = append(history, repeat...)
	later, got := GetData("use that value", params, opts)
	if got != "done" || len(later) != 4 {
		t.Fatalf("unexpected later tool turn: %q, %#v", got, later)
	}
	session.SetSessionsDir(t.TempDir())
	t.Cleanup(func() { session.SetSessionsDir("") })
	if err := session.Save("rotate", append(params.PrevMessages, later...)); err != nil {
		t.Fatal(err)
	}
	loaded, err := session.Load("rotate")
	if err != nil {
		t.Fatal(err)
	}
	if call := loaded[len(loaded)-3].(structs.AssistantToolCallMessage); call.Provider != "opencode" {
		t.Errorf("reloaded tool call owner = %q, want opencode", call.Provider)
	}
	params.PrevMessages = loaded
	if _, got := GetData("next", params, opts); got != "ok" || requests.Load() != 6 {
		t.Errorf("answer = %q, primary requests = %d", got, requests.Load())
	}
}

func TestStreamFailureRotation(t *testing.T) {
	localProviderEnv(t)
	previous, registry := lastSuccessfulProvider, tools.DefaultRegistry
	t.Cleanup(func() { lastSuccessfulProvider, tools.DefaultRegistry = previous, registry })
	tools.DefaultRegistry = tools.NewRegistry()
	effects := 0
	tools.DefaultRegistry.Register(tools.ToolSpec{Type: "function", Function: tools.FunctionSpec{Name: "lookup"}},
		func(context.Context, map[string]any) (string, error) { effects++; return "private-tool-output", nil })

	const failure = `data: {"error":{"message":"busy"}}`
	const call = `data: {"choices":[{"delta":{"tool_calls":[{"id":"id","function":{"name":"lookup","arguments":"{}"}}]}}]}`
	for _, tc := range []struct {
		name, stream string
		opts         structs.ExtraOptions
		retry        bool
	}{
		{"normal", failure, structs.ExtraOptions{IsNormal: true}, true},
		{"quiet", failure, structs.ExtraOptions{IsGetSilent: true}, true},
		{"shell", failure, structs.ExtraOptions{IsNormal: true, IsInteractiveShell: true}, true},
		{"buffered", failingStream, structs.ExtraOptions{IsGetWhole: true}, true},
		{"visible", failingStream, structs.ExtraOptions{IsNormal: true}, false},
		{"raw visible", failingStream, structs.ExtraOptions{IsGetSilent: true}, false},
		{"tool follow-up status error", call, structs.ExtraOptions{IsNormal: true}, false},
		{"tool follow-up connection error", call, structs.ExtraOptions{IsNormal: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lastSuccessfulProvider = ""
			effects = 0
			var requests, backups atomic.Int32
			primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if requests.Add(1) == 1 {
					fmt.Fprintln(w, tc.stream)
				} else if tc.stream == call {
					body, _ := io.ReadAll(r.Body)
					if !strings.Contains(string(body), "private-tool-output") || strings.Contains(string(body), "tgpt_provider") {
						t.Error("requesting provider should receive only the original tool message")
					}
					if tc.name == "tool follow-up connection error" {
						panic(http.ErrAbortHandler)
					}
					w.WriteHeader(http.StatusServiceUnavailable)
				} else {
					fmt.Fprintln(w, failure)
				}
			}))
			defer primary.Close()
			backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				backups.Add(1)
				body, _ := io.ReadAll(r.Body)
				if strings.Contains(string(body), "private-tool-output") || strings.Contains(string(body), "tgpt_provider") {
					t.Error("fallback received private tool data")
				}
				fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"ok"}}]}`)
			}))
			defer backup.Close()
			t.Setenv("OPENROUTER_URL", backup.URL)
			params := structs.Params{Provider: "openai", Url: primary.URL, RotateProviders: "openrouter"}
			if tc.stream == call {
				params.Tools = tools.DefaultRegistry.GetOpenAITools()
				params.RotateProviders = "anyapi,openrouter"
			}
			tc.opts.IsInteractive = true
			out := captureResponse(t, func() {
				got, msgs, err := MakeRequestAndGetData("hello", params, tc.opts)
				if tc.retry {
					if err != nil || got != "ok" || backups.Load() != 1 || lastSuccessfulProvider != "openrouter" {
						t.Errorf("answer=%q err=%v backups=%d remembered=%q", got, err, backups.Load(), lastSuccessfulProvider)
					}
				} else if lastSuccessfulProvider != "" {
					t.Errorf("failed stream remembered %q", lastSuccessfulProvider)
				} else if err == nil || got != "" || len(msgs) != 0 || backups.Load() != 0 {
					t.Errorf("answer=%q err=%v backups=%d", got, err, backups.Load())
				}
			})
			if tc.retry && (strings.Contains(out, "partial") || strings.Count(out, "ok") != 1) {
				t.Errorf("unexpected stdout %q", out)
			}
			if tc.stream == call && (effects != 1 || requests.Load() != 2) {
				t.Errorf("effects=%d requests=%d", effects, requests.Load())
			}
		})
	}
}
