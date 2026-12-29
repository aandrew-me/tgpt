package providers

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/aandrew-me/tgpt/v2/src/providers/openai"
	"github.com/aandrew-me/tgpt/v2/src/structs"
	"github.com/google/uuid"
)

func TestSupportsTools(t *testing.T) {
	supported := []string{"openai", "opencode", "gemini", "groq", "kado", "kilocode", "deepseek", "ollama", "ollamacloud", "litellm", "minimax", "omniroute", "openrouter", "anyapi", "atlascloud", "apiroute", "cheaperinference", "demonroute", "dory2metal", "obscurifyai", "pollinations", "rapidmlx", "runcrate", "traceengine", "trustedrouter", "morse", ""}
	for _, p := range supported {
		if !SupportsTools(p) {
			t.Errorf("expected provider %q to support tools", p)
		}
	}

	unsupported := []string{"aihorde", "deepseek-web", "fx", "isou", "koboldai", "powerbrain", "qai", "invalid"}
	for _, p := range unsupported {
		if SupportsTools(p) {
			t.Errorf("expected provider %q NOT to support tools", p)
		}
	}

	if !IsValidProvider("deepseek-web") {
		t.Errorf("expected deepseek-web to be a valid provider")
	}

	if !IsValidProvider("fx") {
		t.Errorf("expected fx to be a valid provider")
	}

	if !IsValidProvider("qai") {
		t.Errorf("expected qai to be a valid provider")
	}
}

func TestKadoChatCompletion(t *testing.T) {
	for _, env := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy", "KADO_MODEL"} {
		t.Setenv(env, "")
	}
	t.Setenv("AI_API_KEY", "fallback-key")
	t.Setenv("KADO_SAFETY_IDENTIFIER", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var body openai.RequestBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		id, err := uuid.Parse(body.SafetyIdentifier)
		if body.Model != "kado" || err != nil || id.Version() != 4 || !body.Stream || len(body.Messages) != 1 {
			t.Errorf("unexpected request body %#v", body)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Test-Authorization", r.Header.Get("Authorization"))
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()

	if !IsValidProvider("kado") {
		t.Fatal("kado must be registered as a provider")
	}
	for _, tc := range []struct {
		name, flagKey, providerKey, wantKey string
	}{
		{name: "fallback", wantKey: "fallback-key"},
		{name: "provider environment", providerKey: "provider-key", wantKey: "provider-key"},
		{name: "explicit key", flagKey: "explicit-key", providerKey: "provider-key", wantKey: "explicit-key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("KADO_API_KEY", tc.providerKey)
			params := structs.Params{Provider: "kado", Url: server.URL + "/v1/chat/completions", ApiKey: tc.flagKey}
			resp, err := NewRequest("Hi", params, structs.ExtraOptions{})
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()

			if got := resp.Header.Get("X-Test-Authorization"); got != "Bearer "+tc.wantKey {
				t.Fatalf("unexpected authorization header %q", got)
			}
			stream := bufio.NewScanner(resp.Body)
			if !stream.Scan() || GetMainText(stream.Text(), "kado", "") != "Hello" {
				t.Fatalf("unexpected stream response %q (%v)", stream.Text(), stream.Err())
			}
		})
	}
}

func TestGetMainTextKeepsContentContainingDataPrefix(t *testing.T) {
	line := `data: {"choices":[{"delta":{"content":"the header is data: x"}}]}`
	for _, p := range []string{"deepseek", "gemini", "groq", "minimax", "openai", "opencode", "pollinations"} {
		if got := GetMainText(line, p, ""); got != "the header is data: x" {
			t.Errorf("provider %q: got %q", p, got)
		}
	}
}

func TestKoboldAIKeepsTokenContainingDataPrefix(t *testing.T) {
	line := `data: {"token":"the header is data: x"}`
	if got := GetMainText(line, "koboldai", ""); got != "the header is data: x" {
		t.Errorf("got %q", got)
	}
}

func TestMessagesForProviderProtectsToolAnswers(t *testing.T) {
	answer := &structs.DefaultMessage{Role: "assistant", Content: "quoted result"}
	saved := map[string]any{"role": "assistant", "content": "quoted result"}
	question := structs.DefaultMessage{Role: "user", Content: "next question"}
	plain := structs.DefaultMessage{Role: "assistant", Content: "ordinary answer"}
	history := []any{
		structs.ToolMessage{Role: "tool", Provider: "openai", Content: "result"}, answer,
		question, plain,
		map[string]any{"role": "tool", "content": "result"}, saved,
	}

	const redacted = "[Tool-assisted answer withheld from this provider]"
	out := messagesForProvider(history, "opencode")
	if got := out[1].(*structs.DefaultMessage).Content; got != redacted {
		t.Errorf("pointer answer = %q, want %q", got, redacted)
	}
	if got := out[5].(map[string]any)["content"]; got != redacted {
		t.Errorf("map answer = %v, want %q", got, redacted)
	}
	if answer.Content != "quoted result" || saved["content"] != "quoted result" {
		t.Error("redaction modified the original history")
	}
	if out[2] != question || out[3].(structs.DefaultMessage).Content != redacted {
		t.Error("expected the next question and a withheld unowned answer")
	}
	if got := messagesForProvider(history, "openai"); got[1] != answer || got[3] != plain || got[5].(map[string]any)["content"] != redacted {
		t.Error("expected only the answer with a known matching owner")
	}
}

func TestMessagesForProviderWithholdsUnownedAnswersAcrossTurns(t *testing.T) {
	const redacted = "[Tool-assisted answer withheld from this provider]"
	parts := []any{map[string]any{"type": "text", "text": "private"}, map[string]any{"type": "text", "text": "more"}}
	answer := map[string]any{"role": "assistant", "content": parts}
	call := structs.AssistantToolCallMessage{Role: "assistant", Content: "private", ToolCalls: []structs.ToolCall{{ID: "next"}}}
	owned := structs.DefaultMessage{Role: "assistant", Provider: "openrouter", Content: "own answer"}
	history := []any{
		structs.ToolMessage{Role: "tool", Provider: "openai", Content: "private"},
		answer, call,
		structs.ToolMessage{Role: "tool", Provider: "openrouter", Content: "visible"},
		structs.DefaultMessage{Role: "assistant", Content: "quoted private"},
		map[string]any{"role": "user", "content": "next question"}, owned,
		structs.DefaultMessage{Role: "user", Content: "repeat"}, answer, call,
	}

	out := messagesForProvider(history, "openrouter")
	want := []any{map[string]any{"type": "text", "text": redacted}}
	if got := out[1].(map[string]any)["content"]; !reflect.DeepEqual(got, want) {
		t.Errorf("content parts = %#v, want %#v", got, want)
	}
	wantCalls := []structs.ToolCall{{ID: "next", Function: structs.ToolCallFunction{Arguments: "{}"}}}
	if got := out[2].(structs.AssistantToolCallMessage); got.Content != redacted || !reflect.DeepEqual(got.ToolCalls, wantCalls) {
		t.Errorf("intermediate tool call = %#v", got)
	}
	if got := out[4].(structs.DefaultMessage).Content; got != redacted {
		t.Errorf("final answer = %q, want %q", got, redacted)
	}
	wantParts := []any{map[string]any{"type": "text", "text": "private"}, map[string]any{"type": "text", "text": "more"}}
	if out[6] != (structs.DefaultMessage{Role: "assistant", Content: "own answer"}) || !reflect.DeepEqual(answer["content"], wantParts) {
		t.Error("redaction changed the matching owner's answer or original content")
	}
	if !reflect.DeepEqual(out[8].(map[string]any)["content"], want) || out[9].(structs.AssistantToolCallMessage).Content != redacted {
		t.Error("unowned assistant content exposed after a later user message")
	}
}

func TestMessagesForProviderWithholdsToolArguments(t *testing.T) {
	calls := []structs.ToolCall{
		{ID: "1", Type: "function", Function: structs.ToolCallFunction{Name: "write", Arguments: `{"text":"private"}`}},
		{ID: "2", Type: "function", Function: structs.ToolCallFunction{Name: "send", Arguments: `{"body":"private"}`}},
	}
	msg := structs.AssistantToolCallMessage{Role: "assistant", ToolCalls: calls}
	var mapped map[string]any
	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &mapped); err != nil {
		t.Fatal(err)
	}
	owned := msg
	owned.Provider = "openrouter"
	ownedMap := map[string]any{"role": "assistant", "tgpt_provider": "openrouter", "tool_calls": mapped["tool_calls"]}
	history := []any{
		msg, structs.ToolMessage{Role: "tool", Provider: "openai", Content: "private"},
		msg, &msg, mapped,
		map[string]any{"role": "assistant", "content": "private", "tool_calls": mapped["tool_calls"]},
		owned, &owned, ownedMap,
		structs.DefaultMessage{Role: "user", Content: "next"},
		msg, mapped,
	}
	before, err := json.Marshal(history)
	if err != nil {
		t.Fatal(err)
	}
	want := []structs.ToolCall{
		{ID: "1", Type: "function", Function: structs.ToolCallFunction{Name: "write", Arguments: "{}"}},
		{ID: "2", Type: "function", Function: structs.ToolCallFunction{Name: "send", Arguments: "{}"}},
	}
	for _, tc := range []struct {
		provider string
		hidden   map[int]bool
	}{
		{"openrouter", map[int]bool{2: true, 3: true, 4: true, 5: true, 10: true, 11: true}},
		{"openai", map[int]bool{6: true, 7: true, 8: true}},
	} {
		for i, entry := range messagesForProvider(history, tc.provider) {
			wire, err := json.Marshal(entry)
			if err != nil {
				t.Fatal(err)
			}
			var got structs.AssistantToolCallMessage
			if err := json.Unmarshal(wire, &got); err != nil {
				t.Fatal(err)
			}
			if got.Provider != "" {
				t.Errorf("%s message %d exposed local ownership", tc.provider, i)
			}
			if got.Role != "assistant" {
				continue
			}
			expected := calls
			if tc.hidden[i] {
				expected = want
			}
			if !reflect.DeepEqual(got.ToolCalls, expected) {
				t.Errorf("%s message %d: calls = %#v, want %#v", tc.provider, i, got.ToolCalls, expected)
			}
		}
	}
	if after, err := json.Marshal(history); err != nil || string(after) != string(before) {
		t.Errorf("original history changed: %s, %v", after, err)
	}
}

func TestMessagesForProviderRedactsToolMessageForms(t *testing.T) {
	const redacted = "[Tool result withheld from this provider]"
	pointer := &structs.ToolMessage{Provider: "openai", Role: "tool", ToolCallID: "pointer", Name: "read_file", Content: "private-pointer"}
	mapEntry := map[string]any{"tgpt_provider": "openai", "role": "tool", "tool_call_id": "map", "name": "read_file", "content": "private-map"}
	originless := map[string]any{"role": "tool", "tool_call_id": "originless", "name": "read_file", "content": "private-originless"}
	sameMap := map[string]any{"tgpt_provider": "openrouter", "role": "tool", "tool_call_id": "same-map", "name": "read_file", "content": "visible-map"}
	messages := []any{
		structs.ToolMessage{Provider: "openai", Role: "tool", ToolCallID: "value", Name: "read_file", Content: "private-value"},
		pointer,
		mapEntry,
		originless,
		structs.ToolMessage{Provider: "openrouter", Role: "tool", ToolCallID: "same", Name: "read_file", Content: "visible-value"},
		sameMap,
		structs.DefaultMessage{Role: "assistant", Content: "quoted private result"},
		structs.DefaultMessage{Role: "tool", Content: "private-demoted"},
	}

	out := messagesForProvider(messages, "openrouter")
	if len(out) != len(messages) {
		t.Fatalf("got %d messages, want %d", len(out), len(messages))
	}
	if got := out[0].(structs.ToolMessage); got.Provider != "" || got.Content != redacted {
		t.Errorf("value tool message not redacted: %+v", got)
	}
	if got := out[1].(*structs.ToolMessage); got.Provider != "" || got.Content != redacted {
		t.Errorf("pointer tool message not redacted: %+v", got)
	}
	if pointer.Provider != "openai" || pointer.Content != "private-pointer" {
		t.Errorf("pointer tool message was mutated: %+v", pointer)
	}
	if got := out[2].(map[string]any); got["content"] != redacted {
		t.Errorf("map tool message not redacted: %+v", got)
	}
	if _, ok := out[2].(map[string]any)["tgpt_provider"]; ok {
		t.Errorf("provider field kept on map tool message: %+v", out[2])
	}
	if mapEntry["tgpt_provider"] != "openai" || mapEntry["content"] != "private-map" {
		t.Errorf("map tool message was mutated: %+v", mapEntry)
	}
	if got := out[3].(map[string]any); got["content"] != redacted {
		t.Errorf("originless map tool message not redacted: %+v", got)
	}
	if got := out[4].(structs.ToolMessage); got.Provider != "" || got.Content != "visible-value" {
		t.Errorf("same-provider value tool message mishandled: %+v", got)
	}
	if got := out[5].(map[string]any); got["content"] != "visible-map" {
		t.Errorf("same-provider map tool message mishandled: %+v", got)
	} else if _, ok := got["tgpt_provider"]; ok {
		t.Errorf("provider field kept on same-provider map tool message: %+v", got)
	}
	if got := out[6].(structs.DefaultMessage).Content; got != "[Tool-assisted answer withheld from this provider]" {
		t.Errorf("answer after mixed-owner tools = %q", got)
	}
	if got := out[7].(structs.DefaultMessage); got.Content != redacted {
		t.Errorf("demoted tool message not redacted: %+v", got)
	}
}
