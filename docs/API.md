# surfgate API Reference

surfgate exposes standard OpenAI-compatible endpoints alongside dedicated grounding and telemetry routes.

---

## OpenAI Compatible Endpoints

### 1. Chat Completions

Interprets the user prompt, performs real-time search grounding when necessary, injects citation instructions, and forwards the augmented request to the upstream model.

- **Method:** `POST`
- **Path:** `/v1/chat/completions`
- **Headers:**
  - `Content-Type: application/json`
  - `Authorization: Bearer <upstream-api-key>` (optional, forwarded if set)
  - `X-Surfgate-Search: auto | always | never` (optional control header)

#### Request Body Example

```json
{
  "model": "gpt-4o",
  "messages": [
    {
      "role": "user",
      "content": "What is the commercial status of solid-state batteries in 2026?"
    }
  ],
  "stream": true,
  "temperature": 0.2
}
```

#### Grounded Streaming SSE Response

When `stream: true`, surfgate pipes Server-Sent Events with zero buffering:

```
data: {"id":"chatcmpl-123","object":"chat.completion.chunk","created":1774201000,"model":"gpt-4o","choices":[{"index":0,"delta":{"content":"According to verified lab test results [^1], solid-state cells have achieved commercial production."},"finish_reason":null}]}

data: [DONE]
```

---

## Standalone Grounding Endpoints

### 2. Direct Grounding Console

Runs the complete search, DOM extraction, and BM25 ranking pipeline without invoking an upstream language model. Returns the structured citations, prompt injection block, and latency waterfall.

- **Method:** `POST`
- **Path:** `/api/ground`
- **Headers:** `Content-Type: application/json`

#### Request Payload

```json
{
  "query": "solid-state batteries commercial status 2026"
}
```

#### Response Payload

```json
{
  "query": "solid-state batteries commercial status 2026",
  "prompt_injection": "[VERIFIED WEB SEARCH GROUNDING]\n...",
  "citations": [
    {
      "index": 1,
      "anchor": "[^1]",
      "title": "Solid-State Batteries Enter Mass Production",
      "url": "https://nature.com/articles/sample",
      "snippet": "Researchers have confirmed that solid-state lithium cells have achieved commercial viability..."
    }
  ],
  "total_tokens": 420,
  "waterfall": {
    "search_dispatch_ms": 320.5,
    "page_fetch_ms": 180.2,
    "dom_parse_ms": 0.85,
    "bm25_rank_ms": 0.42,
    "total_internal_ms": 1.27,
    "total_request_ms": 502.1
  },
  "token_savings": {
    "raw_web_bytes": 145200,
    "clean_markdown_bytes": 4820,
    "raw_web_tokens": 36300,
    "clean_tokens": 1205,
    "tokens_saved": 35095,
    "compression_ratio": 0.033,
    "estimated_cost_saved_usd": 0.1754
  }
}
```

---

### 3. Direct Search Provider Query

Executes search across the configured backend and returns normalized result items.

- **Method:** `GET`
- **Path:** `/api/search?q=<query>`

#### Response Example

```json
[
  {
    "title": "Go 1.27 Release Highlights",
    "url": "https://go.dev/blog/go1.27",
    "snippet": "Go 1.27 introduces faster runtime scheduling and memory optimizations.",
    "source": "duckduckgo"
  }
]
```

---

### 4. Telemetry and Runtime Stats

Returns aggregated lifetime metrics, active Go runtime allocations, cache performance, and recent request logs for the cockpit dashboard.

- **Method:** `GET`
- **Path:** `/api/telemetry`

#### Response Example

```json
{
  "uptime_seconds": 12450.8,
  "memory_mb": 1.24,
  "system_ram_mb": 14.8,
  "goroutines": 8,
  "global_stats": {
    "total_requests": 340,
    "grounded_requests": 290,
    "tokens_saved": 8420000,
    "raw_bytes_ingested": 35200000,
    "clean_bytes_output": 1280000
  },
  "cache_stats": {
    "hits": 180,
    "misses": 110,
    "item_count": 94,
    "max_items": 1000
  }
}
```

---

### 5. Health Check

- **Method:** `GET`
- **Path:** `/health` or `/api/health`

#### Response Example

```json
{
  "status": "healthy",
  "version": "1.0.0",
  "search_backend": "duckduckgo",
  "allocated_mb": 1.15,
  "goroutines": 6,
  "uptime_seconds": 12450.8
}
```
