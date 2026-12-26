package rapidmlx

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

type RequestBody struct {
	Model       string   `json:"model"`
	Stream      bool     `json:"stream"`
	Messages    []any    `json:"messages"`
	Temperature *float64 `json:"temperature,omitempty"`
	TopP        *float64 `json:"top_p,omitempty"`
	Tools       []any    `json:"tools,omitempty"`
}

var apiClient = client.ProviderClient()

func NewRequest(input string, params structs.Params) (*http.Response, error) {
	client, err := apiClient()
	if err != nil {
		return nil, fmt.Errorf("create client: %w", err)
	}

	model := "default"
	if params.ApiModel != "" {
		model = params.ApiModel
	} else if envModel := os.Getenv("RAPID_MLX_MODEL"); envModel != "" {
		model = envModel
	}

	apiKey := params.ApiKey
	if apiKey == "" {
		apiKey = os.Getenv("RAPID_MLX_API_KEY")
	}
	if apiKey == "" {
		apiKey = os.Getenv("AI_API_KEY")
	}

	messages := make([]any, 0, len(params.PrevMessages)+2)
	if params.SystemPrompt != "" {
		messages = append(messages, structs.DefaultMessage{
			Content: params.SystemPrompt,
			Role:    "system",
		})
	}

	requestInfo := RequestBody{
		Model:    model,
		Stream:   true,
		Messages: messages,
		Tools:    params.Tools,
	}
	requestInfo.Temperature, requestInfo.TopP = params.SamplingOptions()

	if len(params.PrevMessages) > 0 {
		requestInfo.Messages = append(requestInfo.Messages, params.PrevMessages...)
	}

	if input != "" {
		requestInfo.Messages = append(requestInfo.Messages, structs.DefaultMessage{
			Role:    "user",
			Content: input,
		})
	}

	jsonRequest, err := json.Marshal(requestInfo)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	req, err := http.NewRequest("POST", endpoint(params), bytes.NewBuffer(jsonRequest))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	return client.Do(req)
}

func endpoint(params structs.Params) string {
	url := params.Url
	if url == "" {
		url = os.Getenv("RAPID_MLX_URL")
	}
	if url == "" {
		if baseUrl := os.Getenv("RAPID_MLX_BASE_URL"); baseUrl != "" {
			url = strings.TrimSuffix(baseUrl, "/") + "/chat/completions"
		}
	}
	if url == "" {
		url = "http://localhost:8000/v1/chat/completions"
	}
	return url
}

func GetMainText(line string) (mainText string) {
	obj := "{}"
	if after, ok := strings.CutPrefix(line, "data: "); ok {
		obj = after
	}

	var d structs.CommonResponse
	if err := json.Unmarshal([]byte(obj), &d); err != nil {
		return ""
	}

	if len(d.Choices) > 0 {
		return d.Choices[0].Delta.Content
	}
	return ""
}
