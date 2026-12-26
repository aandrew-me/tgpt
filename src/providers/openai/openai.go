package openai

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
	Model            string   `json:"model"`
	Stream           bool     `json:"stream"`
	Messages         []any    `json:"messages"`
	Temperature      *float64 `json:"temperature,omitempty"`
	TopP             *float64 `json:"top_p,omitempty"`
	Tools            []any    `json:"tools,omitempty"`
	SafetyIdentifier string   `json:"safety_identifier,omitempty"`
}

var apiClient = client.ProviderClient()

func NewRequest(input string, params structs.Params) (*http.Response, error) {
	model := "gpt-4.1"
	if params.ApiModel != "" {
		model = params.ApiModel
	} else if envModel := os.Getenv("CEREBRAS_MODEL"); envModel != "" {
		model = envModel
	} else if envModel := os.Getenv("OPENAI_MODEL"); envModel != "" {
		model = envModel
	}

	apiKey := ""
	if params.ApiKey != "" {
		apiKey = params.ApiKey
	} else if envKey := os.Getenv("CEREBRAS_API_KEY"); envKey != "" {
		apiKey = envKey
	} else if envKey := os.Getenv("OPENAI_API_KEY"); envKey != "" {
		apiKey = envKey
	} else if envKey := os.Getenv("AI_API_KEY"); envKey != "" {
		apiKey = envKey
	}

	url := params.Url
	if url == "" {
		if envUrl := os.Getenv("CEREBRAS_BASE_URL"); envUrl != "" {
			url = strings.TrimSuffix(envUrl, "/") + "/chat/completions"
		} else if envUrl := os.Getenv("OPENAI_URL"); envUrl != "" {
			url = envUrl
		}
	}

	if url == "" {
		url = "https://api.openai.com/v1/chat/completions"
	}

	params.Url, params.ApiModel, params.ApiKey = url, model, apiKey
	return ChatCompletion(input, params, "")
}

// ChatCompletion sends a streaming request with the resolved URL, model, and API key.
func ChatCompletion(input string, params structs.Params, safetyIdentifier string) (*http.Response, error) {
	client, err := apiClient()
	if err != nil {
		return nil, err
	}

	messages := make([]any, 0, len(params.PrevMessages)+2)
	if params.SystemPrompt != "" {
		messages = append(messages, structs.DefaultMessage{
			Content: params.SystemPrompt,
			Role:    "system",
		})
	}

	requestInfo := RequestBody{
		Model:            params.ApiModel,
		Stream:           true,
		Messages:         messages,
		Tools:            params.Tools,
		SafetyIdentifier: safetyIdentifier,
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
		return nil, fmt.Errorf("build chat request: %w", err)
	}

	req, err := http.NewRequest("POST", params.Url, bytes.NewBuffer(jsonRequest))

	if err != nil {
		return nil, fmt.Errorf("create chat request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	if params.ApiKey != "" {
		req.Header.Set("Authorization", "Bearer "+params.ApiKey)
	}

	return client.Do(req)
}

func GetMainText(line string) (mainText string) {
	var obj = "{}"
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
