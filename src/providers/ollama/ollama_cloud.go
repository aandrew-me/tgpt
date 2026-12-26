package ollama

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

var cloudClient = client.ProviderClient()

func NewCloudRequest(input string, params structs.Params) (*http.Response, error) {
	client, err := cloudClient()
	if err != nil {
		return nil, fmt.Errorf("create client: %w", err)
	}

	model := params.ApiModel
	if model == "" {
		model = os.Getenv("OLLAMA_MODEL")
	}
	if model == "" {
		model = "gpt-oss:120b"
	}

	apiKey := params.ApiKey
	if apiKey == "" {
		apiKey = os.Getenv("OLLAMA_API_KEY")
	}
	if apiKey == "" {
		apiKey = os.Getenv("AI_API_KEY")
	}

	jsonRequest, err := cloudRequestBody(input, params, model)

	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	req, err := http.NewRequest("POST", "https://ollama.com/v1/chat/completions", bytes.NewBuffer(jsonRequest))

	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	return client.Do(req)
}

func cloudRequestBody(input string, params structs.Params, model string) ([]byte, error) {
	messages := make([]any, 0, len(params.PrevMessages)+2)
	if params.SystemPrompt != "" {
		messages = append(messages, structs.DefaultMessage{
			Content: params.SystemPrompt,
			Role:    "system",
		})
	}

	requestInfo := struct {
		Model       string   `json:"model"`
		Stream      bool     `json:"stream"`
		Messages    []any    `json:"messages"`
		Temperature *float64 `json:"temperature,omitempty"`
		TopP        *float64 `json:"top_p,omitempty"`
		Tools       []any    `json:"tools,omitempty"`
	}{
		Model:    model,
		Stream:   true,
		Messages: messages,
		Tools:    params.Tools,
	}
	requestInfo.Temperature, requestInfo.TopP = params.SamplingOptions()

	if len(params.PrevMessages) > 0 {
		requestInfo.Messages = append(requestInfo.Messages, params.PrevMessages...)
	}

	requestInfo.Messages = append(requestInfo.Messages, structs.DefaultMessage{
		Role:    "user",
		Content: input,
	})

	return json.Marshal(requestInfo)
}

func GetCloudMainText(line string) (mainText string) {
	obj := "{}"
	if after, ok := strings.CutPrefix(line, "data: "); ok {
		obj = after
	}

	var d structs.CommonResponse
	if err := json.Unmarshal([]byte(obj), &d); err != nil {
		return ""
	}

	if len(d.Choices) > 0 {
		mainText = d.Choices[0].Delta.Content
		return mainText
	}
	return ""
}
