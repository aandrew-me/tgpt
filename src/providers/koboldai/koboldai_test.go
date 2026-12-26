package koboldai

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aandrew-me/tgpt/v2/src/structs"
	"github.com/stretchr/testify/assert"
)

func TestRequest(t *testing.T) {
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		t.Setenv(key, "")
	}
	const event = "data: {\"token\":\"two\"}"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		var body map[string]any
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "What is 1+1", body["prompt"])
		_, _ = io.WriteString(w, event)
	}))
	defer server.Close()
	resp, err := NewRequest("What is 1+1", structs.Params{Provider: "koboldai", Url: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "two", GetMainText(string(body)))
}

func TestRequestBodyUsesSamplingOptions(t *testing.T) {
	var decoded map[string]any
	body := newRequestBody("hi", structs.Params{Temperature: "0.2", Top_p: "0.9"})
	assert.NoError(t, json.Unmarshal([]byte(body), &decoded))
	assert.Equal(t, 0.2, decoded["temperature"])
	assert.Equal(t, 0.9, decoded["top_p"])
}

func TestRequestBodyDefaultsSamplingOptions(t *testing.T) {
	var decoded map[string]any
	body := newRequestBody("hi", structs.Params{Temperature: "warm"})
	assert.NoError(t, json.Unmarshal([]byte(body), &decoded))
	assert.Equal(t, 0.5, decoded["temperature"])
	assert.Equal(t, 0.5, decoded["top_p"])
}
