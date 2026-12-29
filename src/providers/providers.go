package providers

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/aandrew-me/tgpt/v2/src/providers/aihorde"
	"github.com/aandrew-me/tgpt/v2/src/providers/aitopia"
	"github.com/aandrew-me/tgpt/v2/src/providers/anyapi"
	"github.com/aandrew-me/tgpt/v2/src/providers/apiroute"
	"github.com/aandrew-me/tgpt/v2/src/providers/atlascloud"
	"github.com/aandrew-me/tgpt/v2/src/providers/cheaperinference"
	"github.com/aandrew-me/tgpt/v2/src/providers/deepseek"
	"github.com/aandrew-me/tgpt/v2/src/providers/deepseekweb"
	"github.com/aandrew-me/tgpt/v2/src/providers/demonroute"
	"github.com/aandrew-me/tgpt/v2/src/providers/dory2metal"
	"github.com/aandrew-me/tgpt/v2/src/providers/fx"
	"github.com/aandrew-me/tgpt/v2/src/providers/gemini"
	"github.com/aandrew-me/tgpt/v2/src/providers/groq"
	"github.com/aandrew-me/tgpt/v2/src/providers/isou"
	"github.com/aandrew-me/tgpt/v2/src/providers/kado"
	"github.com/aandrew-me/tgpt/v2/src/providers/kilocode"
	"github.com/aandrew-me/tgpt/v2/src/providers/koboldai"
	"github.com/aandrew-me/tgpt/v2/src/providers/litellm"
	"github.com/aandrew-me/tgpt/v2/src/providers/minimax"
	"github.com/aandrew-me/tgpt/v2/src/providers/morse"
	"github.com/aandrew-me/tgpt/v2/src/providers/obscurifyai"
	"github.com/aandrew-me/tgpt/v2/src/providers/ollama"
	"github.com/aandrew-me/tgpt/v2/src/providers/omniroute"
	"github.com/aandrew-me/tgpt/v2/src/providers/openai"
	"github.com/aandrew-me/tgpt/v2/src/providers/opencode"
	"github.com/aandrew-me/tgpt/v2/src/providers/openrouter"
	"github.com/aandrew-me/tgpt/v2/src/providers/pollinations"
	"github.com/aandrew-me/tgpt/v2/src/providers/powerbrain"
	"github.com/aandrew-me/tgpt/v2/src/providers/qai"
	"github.com/aandrew-me/tgpt/v2/src/providers/rapidmlx"
	"github.com/aandrew-me/tgpt/v2/src/providers/runcrate"
	"github.com/aandrew-me/tgpt/v2/src/providers/synap"
	"github.com/aandrew-me/tgpt/v2/src/providers/traceengine"
	"github.com/aandrew-me/tgpt/v2/src/providers/trustedrouter"
	"github.com/aandrew-me/tgpt/v2/src/structs"
	http "github.com/bogdanfinn/fhttp"
)

var AvailableProviders = []string{
	"anyapi", "aihorde", "aitopia", "atlascloud", "apiroute", "cheaperinference", "deepseek", "deepseek-web", "demonroute", "dory2metal", "fx", "isou", "gemini", "groq", "kado", "kilocode", "koboldai", "litellm", "minimax", "morse", "obscurifyai", "ollama", "ollamacloud", "omniroute", "opencode", "openai", "openrouter", "pollinations", "powerbrain", "qai", "rapidmlx", "runcrate", "synap", "traceengine", "trustedrouter",
}

func IsValidProvider(name string) bool {
	for _, ap := range AvailableProviders {
		if name == ap {
			return true
		}
	}
	return false
}

// Rotation returns valid provider names once each, in configured order.
func Rotation(config string) []string {
	var list []string
	seen := make(map[string]bool)
	for _, name := range strings.Split(config, ",") {
		name = strings.TrimSpace(name)
		if name != "" && !seen[name] && IsValidProvider(name) {
			seen[name] = true
			list = append(list, name)
		}
	}
	return list
}

// ResolveProvider applies the default after rotation has selected an attempt.
func ResolveProvider(provider string) string {
	if provider == "" {
		return "opencode"
	}
	return provider
}

func SupportsTools(provider string) bool {
	switch ResolveProvider(provider) {
	case "anyapi", "atlascloud", "apiroute", "cheaperinference", "deepseek", "demonroute", "dory2metal", "gemini", "groq", "kado", "kilocode", "litellm", "minimax", "morse", "obscurifyai", "ollama", "ollamacloud", "omniroute", "opencode", "openai", "openrouter", "pollinations", "rapidmlx", "runcrate", "synap", "traceengine", "trustedrouter":
		return true
	default:
		return false
	}
}

func GetMainText(line string, provider string, input string) string {
	switch provider {
	case "aihorde":
		return aihorde.GetMainText(line)
	case "aitopia":
		return aitopia.GetMainText(line)
	case "anyapi":
		return anyapi.GetMainText(line)
	case "atlascloud":
		return atlascloud.GetMainText(line)
	case "apiroute":
		return apiroute.GetMainText(line)
	case "cheaperinference":
		return cheaperinference.GetMainText(line)
	case "deepseek":
		return deepseek.GetMainText(line)
	case "deepseek-web":
		return deepseekweb.GetMainText(line)
	case "demonroute":
		return demonroute.GetMainText(line)
	case "dory2metal":
		return dory2metal.GetMainText(line)
	case "fx":
		return fx.GetMainText(line)
	case "isou":
		return isou.GetMainText((line))
	case "gemini":
		return gemini.GetMainText(line)
	case "groq":
		return groq.GetMainText(line)
	case "kilocode":
		return kilocode.GetMainText(line)
	case "koboldai":
		return koboldai.GetMainText(line)
	case "litellm":
		return litellm.GetMainText(line)
	case "minimax":
		return minimax.GetMainText(line)
	case "morse":
		return morse.GetMainText(line)
	case "obscurifyai":
		return obscurifyai.GetMainText(line)
	case "ollama":
		return ollama.GetMainText(line)
	case "ollamacloud":
		return ollama.GetCloudMainText(line)
	case "omniroute":
		return omniroute.GetMainText(line)
	case "opencode":
		return opencode.GetMainText(line)
	case "openai", "kado":
		return openai.GetMainText(line)
	case "openrouter":
		return openrouter.GetMainText(line)
	case "pollinations":
		return pollinations.GetMainText(line)
	case "powerbrain":
		return powerbrain.GetMainText(line)
	case "qai":
		return qai.GetMainText(line)
	case "rapidmlx":
		return rapidmlx.GetMainText(line)
	case "runcrate":
		return runcrate.GetMainText(line)
	case "synap":
		return synap.GetMainText(line)
	case "traceengine":
		return traceengine.GetMainText(line)
	case "trustedrouter":
		return trustedrouter.GetMainText(line)
	default:
		return opencode.GetMainText(line)
	}
}

// GetError returns the error in a stream event, for the providers whose error events have their own format.
func GetError(line string, provider string) string {
	switch provider {
	case "deepseek-web":
		return deepseekweb.GetError(line)
	case "fx":
		return fx.GetError(line)
	case "qai":
		return qai.GetError(line)
	default:
		return ""
	}
}

// Replace the entire content-parts array so no original text or media survives.
func redactedContent(content any, placeholder string) any {
	switch content.(type) {
	case string, nil:
		return placeholder
	case []map[string]any:
		return []map[string]any{{"type": "text", "text": placeholder}}
	default:
		return []any{map[string]any{"type": "text", "text": placeholder}}
	}
}

func redactedCalls(calls []structs.ToolCall) []structs.ToolCall {
	copied := slices.Clone(calls)
	for i := range copied {
		copied[i].Function.Arguments = "{}"
	}
	return copied
}

// Normalize map-form calls to independent JSON objects before editing their
// nested functions. Never forward the original arguments on a decoding error.
func redactedMapCalls(value any) any {
	if calls, ok := value.([]structs.ToolCall); ok {
		return redactedCalls(calls)
	}
	data, err := json.Marshal(value)
	var calls []any
	if err != nil || json.Unmarshal(data, &calls) != nil {
		return nil
	}
	for _, entry := range calls {
		call, _ := entry.(map[string]any)
		if fn, ok := call["function"].(map[string]any); ok {
			fn["arguments"] = "{}"
		}
	}
	return calls
}

// Unowned answers and calls in older sessions may quote a withheld result
// from any earlier turn.
func messagesForProvider(messages []any, provider string) []any {
	const redacted = "[Tool result withheld from this provider]"
	const redactedAnswer = "[Tool-assisted answer withheld from this provider]"
	var filtered []any
	clone := func() {
		if filtered == nil {
			filtered = slices.Clone(messages)
		}
	}
	withholdUntagged := false
	withholdAssistant := func(origin string) bool {
		if origin == "" {
			return withholdUntagged
		}
		return origin != provider
	}
	redaction := func(role, origin string) string {
		switch {
		case role == "tool" && (origin == "" || origin != provider):
			withholdUntagged = true
			return redacted
		case role == "assistant" && withholdAssistant(origin):
			return redactedAnswer
		}
		return ""
	}
	filterCall := func(msg structs.AssistantToolCallMessage) structs.AssistantToolCallMessage {
		if withholdAssistant(msg.Provider) {
			if msg.Content != nil {
				msg.Content = redactedContent(msg.Content, redactedAnswer)
			}
			msg.ToolCalls = redactedCalls(msg.ToolCalls)
		}
		msg.Provider = ""
		return msg
	}
	for i, entry := range messages {
		switch msg := entry.(type) {
		case structs.ToolMessage:
			clone()
			if replacement := redaction("tool", msg.Provider); replacement != "" {
				msg.Content = replacement
			}
			msg.Provider = ""
			filtered[i] = msg
		case *structs.ToolMessage:
			if msg == nil {
				continue
			}
			clone()
			copied := *msg
			if replacement := redaction("tool", copied.Provider); replacement != "" {
				copied.Content = replacement
			}
			copied.Provider = ""
			filtered[i] = &copied
		case structs.AssistantToolCallMessage:
			if msg.Provider != "" || withholdUntagged {
				clone()
				filtered[i] = filterCall(msg)
			}
		case *structs.AssistantToolCallMessage:
			if msg != nil && (msg.Provider != "" || withholdUntagged) {
				clone()
				copied := filterCall(*msg)
				filtered[i] = &copied
			}
		case map[string]any:
			role, _ := msg["role"].(string)
			if id, _ := msg["tool_call_id"].(string); id != "" {
				role = "tool"
			}
			origin, _ := msg["tgpt_provider"].(string)
			replacement := redaction(role, origin)
			if role != "tool" && origin == "" && replacement == "" {
				continue
			}
			clone()
			copied := maps.Clone(msg)
			if role == "assistant" && replacement != "" && msg["tool_calls"] != nil {
				copied["tool_calls"] = redactedMapCalls(msg["tool_calls"])
			}
			if replacement != "" && (role == "tool" || msg["content"] != nil) {
				copied["content"] = redactedContent(msg["content"], replacement)
			}
			delete(copied, "tgpt_provider")
			filtered[i] = copied
		case structs.DefaultMessage:
			if replacement := redaction(msg.Role, msg.Provider); replacement != "" || msg.Provider != "" {
				clone()
				if replacement != "" {
					msg.Content = replacement
				}
				msg.Provider = ""
				filtered[i] = msg
			}
		case *structs.DefaultMessage:
			if msg == nil {
				continue
			}
			if replacement := redaction(msg.Role, msg.Provider); replacement != "" || msg.Provider != "" {
				clone()
				copied := *msg
				if replacement != "" {
					copied.Content = replacement
				}
				copied.Provider = ""
				filtered[i] = &copied
			}
		}
	}
	if filtered == nil {
		return messages
	}
	return filtered
}

func NewRequest(input string, params structs.Params, extraOptions structs.ExtraOptions) (*http.Response, error) {
	provider := ResolveProvider(params.Provider)
	if !IsValidProvider(provider) {
		return nil, fmt.Errorf("invalid provider %q", provider)
	}
	params.PrevMessages = messagesForProvider(params.PrevMessages, provider)

	switch provider {
	case "aihorde":
		return aihorde.NewRequest(input, params)
	case "aitopia":
		return aitopia.NewRequest(input, params)
	case "anyapi":
		return anyapi.NewRequest(input, params)
	case "atlascloud":
		return atlascloud.NewRequest(input, params)
	case "apiroute":
		return apiroute.NewRequest(input, params)
	case "cheaperinference":
		return cheaperinference.NewRequest(input, params)
	case "deepseek":
		return deepseek.NewRequest(input, params)
	case "deepseek-web":
		return deepseekweb.NewRequest(input, params)
	case "demonroute":
		return demonroute.NewRequest(input, params)
	case "dory2metal":
		return dory2metal.NewRequest(input, params)
	case "fx":
		return fx.NewRequest(input, params)
	case "gemini":
		return gemini.NewRequest(input, params)
	case "groq":
		return groq.NewRequest(input, params)
	case "isou":
		return isou.NewRequest(input, params)
	case "kado":
		return kado.NewRequest(input, params)
	case "kilocode":
		return kilocode.NewRequest(input, params)
	case "koboldai":
		return koboldai.NewRequest(input, params)
	case "litellm":
		return litellm.NewRequest(input, params)
	case "minimax":
		return minimax.NewRequest(input, params)
	case "morse":
		return morse.NewRequest(input, params)
	case "obscurifyai":
		return obscurifyai.NewRequest(input, params)
	case "ollama":
		return ollama.NewRequest(input, params)
	case "ollamacloud":
		return ollama.NewCloudRequest(input, params)
	case "omniroute":
		return omniroute.NewRequest(input, params)
	case "opencode":
		return opencode.NewRequest(input, params)
	case "openai":
		return openai.NewRequest(input, params)
	case "openrouter":
		return openrouter.NewRequest(input, params)
	case "pollinations":
		return pollinations.NewRequest(input, params)
	case "powerbrain":
		return powerbrain.NewRequest(input, params)
	case "qai":
		return qai.NewRequest(input, params)
	case "rapidmlx":
		return rapidmlx.NewRequest(input, params)
	case "runcrate":
		return runcrate.NewRequest(input, params)
	case "synap":
		return synap.NewRequest(input, params)
	case "traceengine":
		return traceengine.NewRequest(input, params)
	case "trustedrouter":
		return trustedrouter.NewRequest(input, params)
	default:
		return opencode.NewRequest(input, params)
	}

}
