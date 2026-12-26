### Provider Rotation

Built into tgpt. Tries multiple providers in order — if one fails, the next is tried automatically.

#### Usage

```bash
# Via --rotate flag
tgpt --rotate "anyapi,opencode,deepseek" "your prompt"

# Via env var
AI_ROTATE_PROVIDERS="anyapi,opencode,deepseek" tgpt "your prompt"
```

If all providers fail, the last error is shown and the program exits.

#### Model Aliases

Same model, different names across providers. Set `MODEL_ALIAS_<PROVIDER>` (uppercase) to map:

```bash
MODEL_ALIAS_ANYAPI="deepseek/deepseek-v4-flash" \
MODEL_ALIAS_OPENCODE="deepseek-v4-flash-free" \
tgpt --rotate "anyapi,opencode" "your prompt"
```

An explicit `--model` applies to every attempt. Without it, tgpt checks `MODEL_ALIAS_<PROVIDER>` during rotation before using the provider's default model.

#### Credentials and endpoints

`--key` and `--url` apply only to the primary provider. If you have not selected a primary provider, tgpt uses the first valid entry in the rotation. Configure fallback keys and endpoints with each provider's environment variables. Providers that support `AI_API_KEY` can still use that shared environment setting.

#### Model Mapping Reference

See [`deepseek.json`](./deepseek.json) for an alias example.

#### How It Works

1. `--rotate` flag or `AI_ROTATE_PROVIDERS` env var lists providers
2. Invalid/unregistered providers are silently skipped
3. Each provider is tried in order
4. On a request setup error, connection error, or HTTP 4xx/5xx, reports the error on stderr and tries the next provider
5. On success, writes the answer to stdout and any fallback notice to stderr
6. If all fail, exits with the last error
