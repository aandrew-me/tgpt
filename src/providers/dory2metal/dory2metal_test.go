package dory2metal

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aandrew-me/tgpt/v2/src/structs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetMainText(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "valid streaming chunk",
			input:    `data: {"id":"chatcmpl-123","choices":[{"delta":{"content":"Hello"}}]}`,
			expected: "Hello",
		},
		{
			name:     "empty choices",
			input:    `data: {"id":"chatcmpl-123","choices":[]}`,
			expected: "",
		},
		{
			name:     "done signal",
			input:    `data: [DONE]`,
			expected: "",
		},
		{
			name:     "empty line",
			input:    "",
			expected: "",
		},
		{
			name:     "malformed json",
			input:    `data: {invalid json}`,
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetMainText(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestEndpoint(t *testing.T) {
	t.Setenv("DORY2_METAL_URL", "")
	t.Setenv("DORY2_METAL_BASE_URL", "")

	params := structs.Params{}
	assert.Equal(t, "http://localhost:8427/v1/chat/completions", endpoint(params))

	t.Setenv("DORY2_METAL_BASE_URL", "http://localhost:9000/v1/")
	assert.Equal(t, "http://localhost:9000/v1/chat/completions", endpoint(params))

	t.Setenv("DORY2_METAL_URL", "http://localhost:9001/custom")
	assert.Equal(t, "http://localhost:9001/custom", endpoint(params))

	params.Url = "http://localhost:9002/override"
	assert.Equal(t, "http://localhost:9002/override", endpoint(params))
}

func clearProxyEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(name, "")
	}
}

func TestNewRequestBodyFormat(t *testing.T) {
	clearProxyEnv(t)

	tests := []struct {
		name          string
		envModel      string
		envKey        string
		globalKey     string
		flagModel     string
		flagKey       string
		model         string
		authorization []string
	}{
		{
			name:  "default model and no authorization",
			model: "dory2-4b",
		},
		{
			name:          "global key fallback",
			globalKey:     "global-key",
			model:         "dory2-4b",
			authorization: []string{"Bearer global-key"},
		},
		{
			name:          "provider environment",
			envModel:      "env-model",
			envKey:        "env-key",
			globalKey:     "global-key",
			model:         "env-model",
			authorization: []string{"Bearer env-key"},
		},
		{
			name:          "flags override environment",
			envModel:      "env-model",
			envKey:        "env-key",
			globalKey:     "global-key",
			flagModel:     "flag-model",
			flagKey:       "flag-key",
			model:         "flag-model",
			authorization: []string{"Bearer flag-key"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DORY2_METAL_MODEL", tt.envModel)
			t.Setenv("DORY2_METAL_API_KEY", tt.envKey)
			t.Setenv("AI_API_KEY", tt.globalKey)

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, "/v1/chat/completions", r.URL.Path)
				assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
				assert.Equal(t, tt.authorization, r.Header.Values("Authorization"))

				var body RequestBody
				if assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
					assert.Equal(t, tt.model, body.Model)
					assert.True(t, body.Stream)
					assert.Equal(t, []any{
						map[string]any{"role": "system", "content": "You are a helpful assistant"},
						map[string]any{"role": "user", "content": "Hello"},
					}, body.Messages)
				}

				w.WriteHeader(http.StatusOK)
			}))
			defer server.Close()

			resp, err := NewRequest("Hello", structs.Params{
				Provider:     "dory2metal",
				Url:          server.URL + "/v1/chat/completions",
				ApiModel:     tt.flagModel,
				ApiKey:       tt.flagKey,
				SystemPrompt: "You are a helpful assistant",
			})
			require.NoError(t, err)
			defer resp.Body.Close()
			assert.Equal(t, http.StatusOK, resp.StatusCode)
		})
	}
}

func TestNewRequestReturnsErrorForInvalidURL(t *testing.T) {
	clearProxyEnv(t)

	resp, err := NewRequest("Hello", structs.Params{Url: "http://localhost:8427/%zz"})
	require.ErrorContains(t, err, "%zz")
	assert.Nil(t, resp)
}

func TestNewRequestProxy(t *testing.T) {
	clearProxyEnv(t)

	answer := func(status int) *httptest.Server {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
		}))
		t.Cleanup(server.Close)
		return server
	}
	proxy, local := answer(http.StatusBadGateway), answer(http.StatusOK)
	t.Setenv("HTTP_PROXY", proxy.URL)

	resp, err := NewRequest("Hello", structs.Params{Url: local.URL})
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	resp, err = NewRequest("Hello", structs.Params{Url: "http://dory.example/v1/chat/completions"})
	assert.Nil(t, resp)
	assert.ErrorContains(t, err, "502", "the proxy's answer")
}

func TestIsLoopback(t *testing.T) {
	for url, want := range map[string]bool{
		"http://localhost:8427/v1":       true,
		"http://LOCALHOST:8427/v1":       true,
		"http://localhost.:8427/v1":      true,
		"http://127.0.0.1:8427/v1":       true,
		"http://[::1]:8427/v1":           true,
		"http://[::1%25lo0]:8427/v1":     true,
		"http://192.168.1.10:8427":       false,
		"http://[fe80::1%25en0]:8427/v1": false,
		"https://dory.example/v1":        false,
		"http://localhost.example/":      false,
		"http://localhost:8427/%zz":      false,
	} {
		assert.Equal(t, want, isLoopback(url), url)
	}
}
