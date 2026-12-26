package providers

import (
	"fmt"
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
	"github.com/aandrew-me/tgpt/v2/src/providers/trustedrouter"
	"github.com/aandrew-me/tgpt/v2/src/structs"
	http "github.com/bogdanfinn/fhttp"
)

var AvailableProviders = []string{
	"anyapi", "aihorde", "aitopia", "atlascloud", "apiroute", "cheaperinference", "deepseek", "deepseek-web", "demonroute", "fx", "isou", "gemini", "groq", "kado", "kilocode", "koboldai", "litellm", "minimax", "morse", "obscurifyai", "ollama", "ollamacloud", "omniroute", "opencode", "openai", "openrouter", "pollinations", "powerbrain", "qai", "rapidmlx", "runcrate", "synap", "trustedrouter",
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

func SupportsTools(provider string) bool {
	if provider == "" {
		provider = "opencode"
	}
	switch provider {
	case "anyapi", "atlascloud", "apiroute", "cheaperinference", "deepseek", "demonroute", "gemini", "groq", "kado", "kilocode", "litellm", "minimax", "morse", "obscurifyai", "ollama", "ollamacloud", "omniroute", "opencode", "openai", "openrouter", "pollinations", "rapidmlx", "runcrate", "synap", "trustedrouter":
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

func NewRequest(input string, params structs.Params, extraOptions structs.ExtraOptions) (*http.Response, error) {
	provider := params.Provider
	if provider == "" {
		provider = "opencode"
	}
	if !IsValidProvider(provider) {
		return nil, fmt.Errorf("invalid provider %q", provider)
	}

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
	case "trustedrouter":
		return trustedrouter.NewRequest(input, params)
	default:
		return opencode.NewRequest(input, params)
	}

}
