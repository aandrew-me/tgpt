package providers

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aandrew-me/tgpt/v2/src/providers/openai"
	"github.com/aandrew-me/tgpt/v2/src/structs"
	"github.com/google/uuid"
)

func TestSupportsTools(t *testing.T) {
	supported := []string{"openai", "opencode", "gemini", "groq", "kado", "kilocode", "deepseek", "ollama", "ollamacloud", "litellm", "minimax", "omniroute", "openrouter", "anyapi", "atlascloud", "apiroute", "cheaperinference", "demonroute", "dory2metal", "obscurifyai", "pollinations", "rapidmlx", "runcrate", "trustedrouter", "morse", ""}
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
