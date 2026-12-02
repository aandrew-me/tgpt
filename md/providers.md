### Currently available providers

- [AnyAPI](https://docs.anyapi.ai/) (Multi-model API, 100k free anytokens/day, supports chat and image gen, many providers including deepseek, google, openai)
- [Atlas Cloud](https://www.atlascloud.ai/) (OpenAI-compatible API, requires `ATLASCLOUD_API_KEY`, default model `qwen/qwen3.8-max`, supports `ATLASCLOUD_MODEL`, `ATLASCLOUD_URL`, and `ATLASCLOUD_BASE_URL`)
- [API Route](https://www.api-route.com/) (OpenAI-compatible gateway, requires `API_ROUTE_API_KEY`, default model `gpt-5.5`, supports `API_ROUTE_MODEL`, `API_ROUTE_URL`, and `API_ROUTE_BASE_URL`)
- [Cheaper Inference](https://cheaperinference.com/docs) (OpenAI-compatible gateway, requires `CHEAPERINFERENCE_API_KEY`, default model `gpt-5.6-luna`, supports `CHEAPERINFERENCE_MODEL`, `CHEAPERINFERENCE_URL`, and `CHEAPERINFERENCE_BASE_URL`)
- [Deepseek](https://www.deepseek.com/) (Requires API key)
- [Deepseek Web](https://chat.deepseek.com/) (Web API, requires user token from chat.deepseek.com via `DEEPSEEK_WEB_TOKEN` / `--key` and a JS runtime like `node`, `bun`, or `deno` in PATH to solve Proof-of-Work, supports optional `DEEPSEEK_WEB_THINKING=true` and `DEEPSEEK_WEB_SEARCH=true` env vars)
- [DemonRoute](https://demonroute.com) (OpenAI-compatible API, 567 models behind one key including uncensored open-weight builds, requires `DEMONROUTE_API_KEY`, default model `dr/mythomax-l2-13b`, supports `DEMONROUTE_MODEL`, `DEMONROUTE_URL`, and `DEMONROUTE_BASE_URL`)
- [Fx](https://fx.sh/) (Free, fx.sh gateway, default model `zai/glm-5.2`)
- [Aitopia](https://extensions.aitopia.ai/) (Free) (Uses gpt-4o-mini by default)
- [Groq](https://groq.com/) (Requires a free API Key. [Many models](https://console.groq.com/docs/models))
- [Isou](https://isou.chat/) (Free) (Deepseek-chat with SEARXNG)
- [KoboldAI](https://koboldai-koboldcpp-tiefighter.hf.space/) (Free) (koboldcpp/HF_SPACE_Tiefighter-13B)
- [LiteLLM](https://docs.litellm.ai/) (AI gateway proxy, access 100+ LLM providers via unified OpenAI-compatible API, default endpoint `http://localhost:4000/v1/chat/completions`, requires `--model` flag or `LITELLM_MODEL` env var)
- [MiniMax](https://platform.minimaxi.com/) (Requires API key, default model `MiniMax-M2.7`)
- [Morse](https://trymorse.ai/inference?src=gh-tgpt) (Private OpenAI-compatible API with zero data retention whose catalog includes uncensored open-weight models such as `z-ai/glm-5.3-uncensored` and `deepseek-ai/deepseek-v4.1-flash-uncensored` next to standard ones, listed at https://inference.trymorse.ai/v1/models, requires `MORSE_API_KEY`, default model `z-ai/glm-5.3-flash-uncensored`, supports `MORSE_MODEL`, `MORSE_URL`, and `MORSE_BASE_URL`)
- [Obscurify.ai](https://obscurify.ai/?utm_source=tgpt) (OpenAI-compatible API, 200+ models, account is a random account number with no email, requires `OBSCURIFY_API_KEY`, default model `deepseek/deepseek-v4-flash`, supports `OBSCURIFY_MODEL`, `OBSCURIFY_URL`, and `OBSCURIFY_BASE_URL`)
- [Ollama](https://www.ollama.com/) (Local models) (Supports many models)
- [OllamaCloud](https://ollama.com/) (Cloud API) (Requires OLLAMA_API_KEY, default model `gpt-oss:120b`)
- OmniRoute (OpenAI-compatible API router, default base URL `http://localhost:20128/v1`, default model `auto`, supports `OMNIROUTE_API_KEY`, `OMNIROUTE_MODEL`, `OMNIROUTE_URL`, `OMNIROUTE_BASE_URL` env vars)
- [OpenAI](https://platform.openai.com/docs/guides/text-generation/chat-completions-api) (All models, Requires API Key, supports custom endpoints)
- [OpenCode](https://opencode.ai) (Free, uses opencode.ai/zen API, default model deepseek-v4-flash-free, default API key `public`, supports OPENCODE_API_KEY / OPENCODE_MODEL / OPENCODE_URL env vars)
- [OpenRouter](https://openrouter.ai/) (OpenAI-compatible API, default model `openrouter/free`, supports `OPENROUTER_API_KEY`, `OPENROUTER_MODEL`, `OPENROUTER_URL`, and `OPENROUTER_BASE_URL` env vars)
- [Pollinations](https://pollinations.ai/) ([Many free models](https://text.pollinations.ai/models))
- [Gemini](https://gemini.google.com) (Require a free API keys, supports [many models](https://ai.google.dev/gemini-api/docs/models/gemini), default model `gemini-3.6-flash`)
- PowerBrain (Free)
- [Rapid-MLX](https://github.com/raullenchai/Rapid-MLX) (Local models on Apple Silicon, OpenAI-compatible, free, default base URL `http://localhost:8000/v1`, default model `default` (the loaded model), supports `RAPID_MLX_MODEL`, `RAPID_MLX_URL`, `RAPID_MLX_BASE_URL`, and optional `RAPID_MLX_API_KEY`)
- [Runcrate](https://www.runcrate.ai/?utm_source=tgpt&utm_medium=directory&utm_campaign=gpu_pricing) (OpenAI-compatible API for open models, open models are free with your GitHub account, requires `RUNCRATE_API_KEY`, default model `deepseek-ai/DeepSeek-V4.1-Flash`, supports `RUNCRATE_MODEL`, `RUNCRATE_URL`, and `RUNCRATE_BASE_URL`)
- [Synap](https://synap402.com/) (OpenAI-compatible API for open-weight models, free tier of 100,000 tokens/day on `qwen3-coder-30b` with Google sign-in, requires `SYNAP_API_KEY`, default model `qwen3-coder-30b`, supports `SYNAP_MODEL`, `SYNAP_URL`, and `SYNAP_BASE_URL`)
- [TrustedRouter](https://trustedrouter.com) (OpenAI-compatible gateway, vendor-prefixed model ids such as `anthropic/claude-sonnet-4.5` listed at https://api.trustedrouter.com/v1/models, requires `TRUSTEDROUTER_API_KEY`, default model `deepseek/deepseek-v4-flash`, supports `TRUSTEDROUTER_MODEL`, `TRUSTEDROUTER_URL`, and `TRUSTEDROUTER_BASE_URL`)

**Image Generation Models**: 
- AnyAPI (Requires API key, 100k anytokens/day)
- Pollinations (Free) ([Models](https://image.pollinations.ai/models))
- MagicStudio (Free)

### Adding new providers
If you want to add your own provider or any new provider, it needs to have some kind of free tier (free models / free tokens).