# Websearch Fresh Parameter

## Objective
Allow Eva to get live (uncached) search results via chromedp when needed, avoiding stale data from Firecrawl's cache.

## Functional Requirements

1. **`fresh` parameter in `websearch` tool**
   - Add optional boolean parameter `fresh` (default `false`)
   - When `true`, the search must skip Firecrawl cache and use chromedp/Bing directly
   - The parameter description should guide the LLM to use it for news, weather, prices, etc.

2. **Search source decision**
   - If `fresh=false` (default) and Firecrawl key exists: use Firecrawl (cached)
   - If `fresh=true`: skip Firecrawl, use chromedp/Bing scraping
   - If Firecrawl returns 0 results: fallback to chromedp/Bing

3. **Keep existing fallback**
   - If no Firecrawl key, continue using chromedp/Bing (as today)
   - The Bing scraping logic (`b_algo` regex) remains unchanged

## Technical Requirements

1. **Tool definition** (`executor.go:302-315`)
   - Add `fresh` boolean property to `websearch` schema
   - Keep `query` as the only required field

2. **Handler** (`executor.go:864-916`)
   - Extract `fresh` from `arguments` (cover both `string` and `map[string]any`)
   - Pass `query` and `fresh` to `doWebSearch(query, fresh)`

3. **Function `doWebSearch`** (`executor.go:1516-1668`)
   - Change signature to `func (a *Agent) doWebSearch(query string, fresh bool)`
   - If `fresh=true`, go directly to chromedp block (`goto fallback`)
   - If Firecrawl returns empty, fall through to chromedp

4. **System prompt** (`executor.go:246`)
   - Update description: `Use "fresh": true for current/live results`

## Files to modify

1. `internal/agent/executor.go` — tool definition, handler, doWebSearch, system prompt

## Acceptance Criteria

1. **AC1** — `websearch` without `fresh` (or `fresh=false`) uses Firecrawl as before
2. **AC2** — `websearch` with `fresh=true` skips Firecrawl and returns results via chromedp/Bing
3. **AC3** — Fallback to chromedp when Firecrawl returns 0 results
4. **AC4** — Fallback to chromedp when Firecrawl fails (HTTP error/timeout)
5. **AC5** — Behavior unchanged when no Firecrawl key (always chromedp)
