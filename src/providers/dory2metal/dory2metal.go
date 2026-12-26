package dory2metal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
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

func NewRequest(input string, params structs.Params) (*http.Response, error) {
	client, err := client.NewClient()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	model := "dory2-4b"
	if params.ApiModel != "" {
		model = params.ApiModel
	} else if envModel := os.Getenv("DORY2_METAL_MODEL"); envModel != "" {
		model = envModel
	}

	apiKey := params.ApiKey
	if apiKey == "" {
		apiKey = os.Getenv("DORY2_METAL_API_KEY")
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
		log.Fatal("Failed to build user request")
	}

	req, err := http.NewRequest("POST", endpoint(params), bytes.NewBuffer(jsonRequest))
	if err != nil {
		log.Fatal("Some error has occured.\nError:", err)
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
		url = os.Getenv("DORY2_METAL_URL")
	}
	if url == "" {
		if baseUrl := os.Getenv("DORY2_METAL_BASE_URL"); baseUrl != "" {
			url = strings.TrimSuffix(baseUrl, "/") + "/chat/completions"
		}
	}
	if url == "" {
		url = "http://localhost:8427/v1/chat/completions"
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
