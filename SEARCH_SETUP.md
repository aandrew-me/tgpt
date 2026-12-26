# Web Search Setup for TGPT

The search functionality provides three modes:
- `-f` (find) - One-shot search with query optimization and confirmation
- `-if` (interactive find) - Interactive search session
- `-ia` (interactive alias) - Interactive shell mode with aliases and functions

Web search supports multiple providers, listed below from most free (no API key, no extra binary) to least free (API key plus local content extraction). Pick one with `--search-provider <name>` or `SEARCH_PROVIDER`. Exa is the default, so `tgpt -f "your question"` works with no setup at all.

## Providers at a Glance (most free → least free)

| # | Provider | API key | `is-fast` | Free tier / cost |
|---|----------|---------|-----------|------------------|
| 1 | **Keenable** | No (optional) | Not needed | Keyless free (rate-limited per IP); optional key lifts limit to 100,000 free requests/month |
| 2 | **Parallel** | No | Not needed | Anonymous free tier, no sign-up; excerpts returned directly |
| 3 | **WebRouter** | No | Not needed | Keyless free; needs [uv](https://docs.astral.sh/uv/) installed (runs the open-source WebRouter CLI through `uvx`) |
| 4 | **Exa** (default) | No (optional) | Not needed | Keyless free tier; optional `EXA_API_KEY` gives $10 free credits/month |
| 5 | **Sofya** | Yes | Not needed | 2 credits/search (~$0.005); free monthly credits for GitHub accounts a year or older |
| 6 | **SpecStream** | Yes | Not needed | $2 free credit on sign-up; $5 per 1,000 searches of up to 10 results |
| 7 | **Context.dev** | Yes | Not needed | 1,000 free credits/month; 1 credit per 10 web results, rounded up (standard pricing) |
| 8 | **Serply** | Yes | For page content | 2,500 free credits (30 days); paid packs from $0.75–$2 per 1,000 searches |
| 9 | **serpingapi** | Yes | For page content | 1,000 free searches (one-time); paid plans from $25/month |
| 10 | **SearchApi** | Yes | For page content | 100 free requests on sign-up; paid plans from $40/month |
| 11 | **Google Custom Search** | Yes (key + engine ID) | For page content | 100 free queries/day; $5 per 1,000 queries after |

`is-fast` is **not** required for Keenable, Parallel, WebRouter, Exa, Sofya, SpecStream, or Context.dev: they return page content, excerpts, or descriptions directly. It is only used by Google Custom Search, serpingapi, Serply, and SearchApi to fetch page content, and even there search still works without it (results are passed with snippets only).

## Keenable (no API key needed)

[Keenable](https://keenable.ai) is a web search index built for AI agents. It works **without an API key** (rate limited per IP) and needs neither a search engine ID nor the `is-fast` binary: each result comes with a long page excerpt, which is passed to the model directly.

```bash
export SEARCH_PROVIDER="keenable"   # or pass --search-provider keenable
tgpt -f "latest Go release notes"
```

An API key is optional and lifts the per-IP limit (100,000 free requests a month):

```bash
export KEENABLE_API_KEY="your_keenable_key"
```

Site filters are sent as Keenable's `site` field. Keenable is also available as a built-in tool (`-t web_search_keenable`). API reference: [https://docs.keenable.ai/api-reference/search](https://docs.keenable.ai/api-reference/search)

## Parallel (no API key needed)

[Parallel](https://docs.parallel.ai/integrations/mcp/search-mcp) uses anonymous Search MCP. No API key or `is-fast` binary is required; source URLs and page excerpts are returned directly to the model. Anonymous search uses the server-managed Fast default and is subject to free-tier limits.

```bash
tgpt -f --search-provider parallel "Go release notes on go.dev"
# Or select it for find mode through the environment:
export SEARCH_PROVIDER=parallel
# Agent tool mode (requires an inference provider that supports tools):
tgpt -t web_search_parallel "Find the latest Go release notes on go.dev"
```

Site filters use `site:domain` in the search query. The requested result count is applied locally because anonymous Search MCP does not expose a result-limit parameter. The built-in `web_search_parallel` tool accepts `query`, optional `site_filter` (a bare domain), and optional `num_results` (default 5, maximum 20). It does not register Parallel's other MCP tools or fetch pages separately.

Exa remains the default. `--search-provider` takes precedence over `SEARCH_PROVIDER`; selecting another provider or excluding this tool from an explicit `-t` list makes no Parallel requests. As with other built-in tools, `-t` without a list enables all tools, including Parallel. One-shot `-f` skips confirmation; interactive `-if` retains it. Parallel errors are surfaced without switching providers. The normal find and agent commands still require model inference access.

## WebRouter (no API key needed)

[WebRouter](https://github.com/Nimbleway/webrouter) is an open-source search router (Apache-2.0). tgpt runs its CLI through `uvx` as a separate process, so it needs [uv](https://docs.astral.sh/uv/) installed but no API key and no `is-fast` binary: results come back with page text, which is passed to the model directly. The first search takes a few seconds longer while `uvx` downloads WebRouter.

```bash
export SEARCH_PROVIDER="webrouter"   # or pass --search-provider webrouter
tgpt -f "latest Go release notes"
# Agent tool mode:
tgpt -t web_search_webrouter "Find the latest Go release notes on go.dev"
```

The search stays keyless: tgpt starts WebRouter with a short list of environment variables (PATH, HOME, temp and locale settings, uv cache settings) and leaves out every API key you have exported. When selected, queries go to WebRouter's keyless backends (Nimble first, then other keyless providers). Site filters are passed as `--include-domain`. tgpt's proxy setting (`HTTP_PROXY`, `HTTPS_PROXY` or `ALL_PROXY`) is passed on when it is an `http://` or `https://` proxy; WebRouter can't use a SOCKS proxy and returns an error instead.

## Exa (default, no API key needed)

Exa is the default provider and needs no setup. It uses Exa's hosted MCP endpoint, requires no API key or `is-fast` binary, and returns results with page content directly to the model. An API key is optional: set `EXA_API_KEY` for higher rate limits and paid usage. Exa's free Starter plan includes $10 of credits per month (about 2,500 Lite searches).

```bash
# Default: no configuration required
tgpt -f "latest Go release notes"

# Optional: higher limits / paid usage
export EXA_API_KEY="your_exa_key"
```

Site filters use `site:domain` in the search query. Exa is also available as a built-in tool (`-t web_search_exa`). Pricing: [https://exa.ai/pricing](https://exa.ai/pricing)

## Sofya (API key required)

[Sofya](https://sofya.co) is a web search API for AI agents. It needs a single API key and no `is-fast` binary: searches use `basic` depth, which returns the page text of each result, and that text is passed to the model directly. Each search costs 2 credits. Credits are pay as you go, and GitHub accounts a year or older get free monthly credits.

1. Create an account at [https://sofya.co](https://sofya.co) and copy an API key from the dashboard
2. Set the key and select the provider:

```bash
export SOFYA_API_KEY="your_sofya_key"
export SEARCH_PROVIDER="sofya"   # or pass --search-provider sofya
```

Site filters are sent as Sofya's `include_domains` field. Sofya is also available as a built-in tool (`-t web_search_sofya`). API reference: [https://sofya.co/docs](https://sofya.co/docs)

## SpecStream (API key required)

[SpecStream](https://specstream.ai/search-api) is a web search API that returns a source URL and snippet with each result, and the publish date when the page has one. It needs a single API key and no `is-fast` binary: searches ask for page passages, and that text is passed to the model directly. A search of up to 10 results costs $0.005, and new accounts get $2 of free credit.

1. Create an API key under Agents & API in your workspace at [https://specstream.ai](https://specstream.ai)
2. Set the key and select the provider:

```bash
export SPECSTREAM_API_KEY="your_specstream_key"
export SEARCH_PROVIDER="specstream"   # or pass --search-provider specstream
```

Site filters are sent as part of the query (`site:reddit.com ...`). SpecStream is also available as a built-in tool (`-t web_search_specstream`). API reference: [https://specstream.ai/search-api](https://specstream.ai/search-api)

## Context.dev (API key required)

Select `contextdev` to search directly with your [Context.dev API key](https://docs.context.dev/authentication), separately from keyless WebRouter. Setting the key alone does not change the Exa default.

```bash
export CONTEXT_DEV_API_KEY="your_context_dev_key"
tgpt -f --search-provider contextdev "Go release history on go.dev"
```

Use `--search-provider contextdev` or `SEARCH_PROVIDER=contextdev` with `-f` or `-if`. The flag takes precedence. In `-if`, review and confirm the proposed search before it runs.

Searches accept up to 500 query characters and request up to 10 matches. A site filter can be a domain such as `go.dev` or an HTTP(S) URL such as `https://go.dev/doc/`, which becomes `go.dev`. Credentials, ports and IP addresses are not supported in site filters.

These are standard list prices, and your plan and billing settings apply. Context.dev charges 1 credit per 10 web results, rounded up, and a search with no matches is free ([credit rules](https://docs.context.dev/account/credits.md#search-by-index), [search docs](https://docs.context.dev/search/web.md)). Free organizations receive 1,000 credits each month, and [paid plans](https://www.context.dev/pricing) list dollar prices. Burst Mode is opt-in: with it on, a synchronous request that starts above your normal concurrency limit costs twice its usual price.

The model receives source descriptions as untrusted evidence alongside the question, without page fetches, Highlights, or tool calls. Context.dev is not a built-in `-t` tool. Without a key, tgpt stops before calling the model; without usable links, it skips the answer request.

In `-if`, history and saved sessions keep your questions and the model's answers, not the raw Context.dev results. If a follow-up needs details missing from the answer, confirm a new search.

`--verbose` adds a provider status line without request or response details. Interactive confirmation still shows the query and filter. The separate `--log` flag still records questions and answers.

## Serply (API key required, `is-fast` for page content)

[Serply](https://serply.io) returns Google results from a single API key with no search engine ID. New accounts start with 2,500 free credits (valid for 30 days) and no card; purchased credits do not expire. Page content is fetched with `is-fast`.

1. Create an account at [https://serply.io](https://serply.io) and copy an API key from the dashboard
2. Set the key and select the provider:

```bash
export SERPLY_API_KEY="your_serply_key"
export SEARCH_PROVIDER="serply"   # or pass --search-provider serply
```

Site filters are sent as part of the query (`site:reddit.com ...`). API reference: [https://serply.io/docs](https://serply.io/docs)

## serpingapi (API key required, `is-fast` for page content)

[serpingapi](https://serpingapi.com) returns Google results from a single API key (no search engine ID). A free plan with 1,000 searches (one-time) is available and does not require a card; paid plans start at $25/month. Page content is fetched with `is-fast`.

1. Create an account at [https://serpingapi.com](https://serpingapi.com) and copy an API key from the dashboard
2. Set the key and select the provider:

```bash
export SERPINGAPI_API_KEY="your_serpingapi_key"
export SEARCH_PROVIDER="serpingapi"   # or pass --search-provider serpingapi
```

Site filters are sent as part of the query (`site:reddit.com ...`). API reference: [https://serpingapi.com/docs](https://serpingapi.com/docs)

## SearchApi (API key required, `is-fast` for page content)

[SearchApi](https://www.searchapi.io) is a Google SERP API. It returns Google organic results (title, link, snippet and the publish date when Google shows one) from a single API key with no search engine ID. New accounts get 100 free requests on sign-up and no card is needed; paid plans start at $40/month. Page content is fetched with `is-fast`.

1. Create an account at [https://www.searchapi.io](https://www.searchapi.io) and copy the API key from the dashboard
2. Set the key and select the provider:

```bash
export SEARCHAPI_API_KEY="your_searchapi_key"
export SEARCH_PROVIDER="searchapi"   # or pass --search-provider searchapi
```

Site filters are sent as part of the query (`site:reddit.com ...`). The key is sent as a bearer token, never in the URL. SearchApi is also available as a built-in tool (`-t web_search_searchapi`). API reference: [https://www.searchapi.io/docs/google](https://www.searchapi.io/docs/google)

## Google Custom Search (API key + engine ID required, `is-fast` for page content)

Google Custom Search is the most setup-heavy option: it requires a Cloud API key, a search engine ID, and `is-fast` for page content. It gives 100 free queries per day, then $5 per 1,000 queries. It integrates Google Custom Search API with AI-powered content synthesis and query optimization. (Google's Custom Search JSON API is scheduled to be retired on January 1, 2027.)

### Required Environment Variables

### 1. Google Custom Search API Key
```bash
export TGPT_GOOGLE_API_KEY="your_google_api_key_here"
```

### 2. Google Custom Search Engine ID
```bash
export TGPT_GOOGLE_SEARCH_ENGINE_ID="your_search_engine_id_here"
```

### Setup Instructions

#### Step 1: Get Google Custom Search API Key
1. Go to the [Google Cloud Console](https://console.cloud.google.com/)
2. Create a new project or select an existing one
3. Enable the "Custom Search API"
4. Go to "Credentials" and create an API key
5. Copy the API key

#### Step 2: Create Custom Search Engine
1. Go to [Google Custom Search Engine](https://cse.google.com/cse/)
2. Click "Add" to create a new search engine
3. Enter `*` in "Sites to search" to search the entire web
4. Create the search engine
5. Copy the Search Engine ID from the setup page

#### Step 3: Set Environment Variables
Add these lines to your shell profile (`.bashrc`, `.zshrc`, etc.):

```bash
export TGPT_GOOGLE_API_KEY="your_actual_api_key"
export TGPT_GOOGLE_SEARCH_ENGINE_ID="your_actual_search_engine_id"
export SEARCH_PROVIDER="google"   # or pass --search-provider google
```

Then reload your shell or run `source ~/.bashrc` (or your shell config file).

## Optional: is-fast content extraction

`is-fast` is only used by the SERP-only providers (Google Custom Search, serpingapi, Serply, SearchApi) to fetch page content from result URLs. The other providers (Keenable, Parallel, Exa, Sofya, SpecStream, Context.dev) return page content, excerpts, or descriptions directly and do not need it. Without `is-fast`, the SERP-only providers still return results and snippets, but skip page content extraction with warnings.

Install it from [https://github.com/Magic-JD/is-fast](https://github.com/Magic-JD/is-fast):

```bash
# Verify installation
is-fast --help
```

### Why is-fast?
After testing multiple content extraction methods (see `tools/content-extraction-test/README.md`), `is-fast` was chosen because:
- **Best Quality**: Extracts 9,637 words vs alternatives (497-6,436 words)
- **Fast Performance**: 609ms extraction time
- **Superior Formatting**: Maintains proper text structure and readability
- **No API Costs**: Local binary vs paid API services

Alternative methods tested included Colly+Goquery, go-readability, Jina.ai, Tavily, Firecrawl, and ScrapingBee. Full comparison results are available in the testing directory.

## Usage Examples

### One-Shot Search (`-f`)
```bash
# Basic search with query optimization and confirmation
tgpt -f "weather in san francisco"
# Output: Execute search query: 'weather in san francisco 2024' [y/n]: y

# Technical query with automatic optimization  
tgpt -f "best practices go error handling"
# Output: Execute search query: 'best practices go error handling 2024' [y/n]: y

# Site-specific search (automatically detected)
tgpt -f "docker tutorial reddit"
# Output: Execute search query: 'docker tutorial' (site:reddit.com) [y/n]: y

# Verbose mode for debugging
tgpt -f --verbose "latest AI news"
# Shows detailed search process and content extraction
```

### Interactive Search (`-if`)
```bash
# Interactive search session
tgpt -if
# Interactive Find mode started. Press Ctrl + C or type exit to quit.
# You: What's the weather like today?
# Bot: Execute search query: 'current weather forecast [location]' [y/n]: y
```

### Interactive Alias Search (`-ia`)
```bash
# Interactive search session with shell aliases and functions
tgpt -ia
# Interactive Shell mode with aliases started. Press Ctrl + C or type exit to quit.
# You: What files are in my home directory?
# Bot: <search>list files in home directory</search>
# Bot: Execute shell command: `ls ~` ? [y/n]: y
```

## Features

### Search Query Optimization
- **Automatic Query Enhancement**: Optimizes search terms for better results (adds year, improves specificity)
- **Smart Parameter Extraction**: Automatically detects site filters (reddit.com, stackoverflow.com, github.com)
- **Result Count Optimization**: Adjusts number of results based on query type (more for news/discussions)

### User Control & Confirmation
- **Search Confirmation**: Shows optimized query before execution with [y/n] prompt
- **Transparency**: Displays all search parameters (query, site filter, result count)
- **User Cancellation**: Easy to cancel search before execution

### Content Processing
- **Provider Content**: Keenable, Parallel, Exa, Sofya, and SpecStream return page content or excerpts directly; Context.dev returns descriptions
- **Local Extraction**: is-fast is used only for SERP-only providers (Google, serpingapi, Serply, SearchApi)
- **Reddit URL Optimization**: Automatically converts to old.reddit.com for better parsing  
- **AI Synthesis**: Combines search results with markdown formatting
- **Verbose Mode**: Optional detailed debugging with --verbose flag
- **Interactive Alias Mode**: Execute shell commands with access to aliases and functions

## Architecture Flow

1. **User Input** → AI extracts search parameters (query, num_results, site_filter)
2. **Selected Search Provider** → Retrieves search results (and page content/excerpts when the provider supplies them)
3. **Content Extraction** → For SERP-only providers, fetches and parses content from result URLs using is-fast
4. **AI Synthesis** → Combines search results into comprehensive markdown answer

## Troubleshooting

### "missing required environment variables" error
- Keenable, Parallel, and Exa work without any API key
- For `--search-provider google`, make sure both `TGPT_GOOGLE_API_KEY` and `TGPT_GOOGLE_SEARCH_ENGINE_ID` are set
- For `--search-provider serpingapi`, make sure `SERPINGAPI_API_KEY` is set
- For `--search-provider serply`, make sure `SERPLY_API_KEY` is set
- For `--search-provider sofya`, make sure `SOFYA_API_KEY` is set
- For `--search-provider specstream`, make sure `SPECSTREAM_API_KEY` is set
- For `--search-provider searchapi`, make sure `SEARCHAPI_API_KEY` is set
- For `--search-provider contextdev`, make sure `CONTEXT_DEV_API_KEY` is set
- Verify the variables are exported: `echo $TGPT_GOOGLE_API_KEY`

### "search API returned status 403" error
- Check if your API key is valid
- Ensure the Custom Search API is enabled in Google Cloud Console
- Verify you haven't exceeded your daily quota

### "failed to extract content" warnings
- This is normal for some websites that block scraping
- The search will continue with other results
- Content extraction uses is-fast for SERP-only providers; provider-supplied content does not need it

### "is-fast extraction failed" error
- Ensure `is-fast` binary is installed and available in PATH (only needed for Google, serpingapi, Serply, and SearchApi page content)
- Check if the target website is accessible

## Rate Limits

- Keenable: no API key needed (rate limited per IP); optional key gives 100,000 free requests per month
- Parallel: anonymous free tier (lower rate limits)
- Exa: keyless free tier; optional key gives $10 free credits per month (~2,500 Lite searches)
- Sofya: 2 credits per search, pay as you go (free monthly credits for GitHub accounts a year or older)
- SpecStream: $5 per 1,000 searches of up to 10 results; $2 free credit on sign-up
- Context.dev: 1,000 free credits per month; 1 credit per 10 web results, rounded up (standard pricing); zero-match searches are free
- Serply: 2,500 free credits (valid 30 days), then purchased credits never expire
- serpingapi: 1,000 free searches (one-time), then paid plans
- SearchApi: 100 free requests on sign-up, then paid plans
- Google Custom Search API: 100 queries per day (free tier), then $5 per 1,000 queries
- Consider upgrading to a paid plan for higher limits if needed
- The tool defaults to 3 results per query to conserve quota
