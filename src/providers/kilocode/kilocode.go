package kilocode

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	http "github.com/bogdanfinn/fhttp"

	"github.com/aandrew-me/tgpt/v2/src/client"
	"github.com/aandrew-me/tgpt/v2/src/structs"
)

const (
	// kilo-auto/free is Kilo's auto router: it picks the best available free
	// model per request, so it is the sensible default.
	defaultModel = "kilo-auto/free"
	defaultURL   = "https://api.kilo.ai/api/gateway/chat/completions"
)

type RequestBody struct {
	Model    string `json:"model"`
	Stream   bool   `json:"stream"`
	Messages []any  `json:"messages"`
	Tools    []any  `json:"tools,omitempty"`

	Temperature *float64 `json:"temperature,omitempty"`
	TopP        *float64 `json:"top_p,omitempty"`
}

var apiClient = client.ProviderClient()

func newRequestBody(messages []any, params structs.Params) RequestBody {
	body := RequestBody{
		Model:    model(params),
		Stream:   true,
		Messages: messages,
		Tools:    params.Tools,
	}
	body.Temperature, body.TopP = params.SamplingOptions()
	return body
}

func model(params structs.Params) string {
	if params.ApiModel != "" {
		return params.ApiModel
	}
	if value := os.Getenv("KILOCODE_MODEL"); value != "" {
		return value
	}
	return defaultModel
}

func apiKey(params structs.Params) string {
	if params.ApiKey != "" {
		return params.ApiKey
	}
	if value := os.Getenv("KILOCODE_API_KEY"); value != "" {
		return value
	}
	if value := os.Getenv("KILO_API_KEY"); value != "" {
		return value
	}
	return os.Getenv("AI_API_KEY")
}

func endpoint(params structs.Params) string {
	if params.Url != "" {
		return params.Url
	}
	if value := os.Getenv("KILOCODE_URL"); value != "" {
		return value
	}
	if value := os.Getenv("KILOCODE_BASE_URL"); value != "" {
		return strings.TrimSuffix(value, "/") + "/chat/completions"
	}
	return defaultURL
}

func NewRequest(input string, params structs.Params) (*http.Response, error) {
	httpClient, err := apiClient()
	if err != nil {
		return nil, fmt.Errorf("create client: %w", err)
	}

	messages := make([]any, 0, len(params.PrevMessages)+2)
	if params.SystemPrompt != "" {
		messages = append(messages, structs.DefaultMessage{
			Content: params.SystemPrompt,
			Role:    "system",
		})
	}
	messages = append(messages, params.PrevMessages...)
	if input != "" {
		messages = append(messages, structs.DefaultMessage{
			Role:    "user",
			Content: input,
		})
	}

	requestInfo := newRequestBody(messages, params)
	jsonRequest, err := json.Marshal(requestInfo)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	req, err := http.NewRequest("POST", endpoint(params), bytes.NewBuffer(jsonRequest))
	if err != nil {
		return nil, fmt.Errorf("create Kilo Code request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	// Free models work anonymously; a key only raises the rate limit.
	if key := apiKey(params); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	return httpClient.Do(req)
}

func GetMainText(line string) string {
	obj, ok := strings.CutPrefix(line, "data: ")
	if !ok || obj == "[DONE]" {
		return ""
	}

	var response structs.CommonResponse
	if err := json.Unmarshal([]byte(obj), &response); err != nil {
		return ""
	}
	if len(response.Choices) == 0 {
		return ""
	}
	return response.Choices[0].Delta.Content
}
