# surfgate Architecture

surfgate is a self-hosted search and citation grounding reverse proxy written in pure Go. It acts as an intermediary between AI client applications and upstream large language models, automatically intercepting informational queries, performing web search, stripping web page boilerplate, and injecting verified factual citations directly into prompts.

---

## System Overview

```
[ Client Application ] (OpenAI SDK, LangChain, OpenWebUI)
         |
         | HTTP POST /v1/chat/completions
         v
+-------------------------------------------------------------+
|                       surfgate Proxy                        |
|                                                             |
|  +---------------------+       +-------------------------+  |
|  | Query Interceptor   |------>| Intent Classifier       |  |
|  | & Request Parser    |       | (Recency & Gating Rules)|  |
|  +---------------------+       +-------------------------+  |
|                                             |               |
|                                             v               |
|  +-------------------------------------------------------+  |
|  | Search Orchestration Layer                            |  |
|  | - Parallel / Failover Backends (DDG, SearXNG, Brave)  |  |
|  | - Concurrent HTTP Client Pool (Keep-Alive, Brotli)    |  |
|  +-------------------------------------------------------+  |
|                                             |               |
|                                             v               |
|  +-------------------------------------------------------+  |
|  | Pure Go HTML Readability & Boilerplate Stripper       |  |
|  | - Content Density & CTR Scoring                       |  |
|  | - Blacklist Pruning (<nav>, <header>, <footer>, ads)  |  |
|  | - Markdown Generator (Preserves Tables, Code, Links)  |  |
|  +-------------------------------------------------------+  |
|                                             |               |
|                                             v               |
|  +-------------------------------------------------------+  |
|  | Citation Grounding & BM25 Relevance Ranker            |  |
|  | - 200-Word Window Semantic Paragraph Chunker          |  |
|  | - BM25 Term Weighting + Query Term Coverage Scoring   |  |
|  | - Footnote Anchor Generator ([^1], [^2])              |  |
|  +-------------------------------------------------------+  |
|                                             |               |
|                     +-----------------------+               |
|                     |                                       |
|    Direct REST API  |                     /v1/chat          |
|    /api/ground      v                     v                 |
|    +----------------------+      +-----------------------+  |
|    | Grounded JSON Output |      | Upstream LLM Dispatch |  |
|    +----------------------+      | (Context Injected)    |  |
|                                  +-----------------------+  |
|                                             |               |
+---------------------------------------------|---------------+
                                              v
                              +-------------------------------+
                              | Client Receives               |
                              | - Streamed SSE Grounded Tokens|
                              | - Numbered Citations [^1]     |
                              +-------------------------------+
```

---

## Core Pipeline Subsystems

### 1. Intent Classification and Gating (`pkg/proxy/interceptor.go`)

Every incoming `/v1/chat/completions` request is inspected before forwarding. The classifier checks three criteria in order:
1. **Header Overrides**: `X-Surfgate-Search: always` forces grounding, while `X-Surfgate-Search: never` bypasses search with zero latency penalty.
2. **Prompt Directives**: Prefixes such as `!search ` or `/search ` force grounding on specific user queries.
3. **Recency and Factual Pattern Heuristics**: Regular expression detectors identify temporal signals (e.g., years, "latest", "news", "today", "price", "release", "update") and factual interrogatives ("who is", "what happened to").

Non-informational requests (such as local code generation or conversational greetings) pass through directly to the upstream model without search invocation.

### 2. Search Backend Orchestration (`pkg/search`)

The search layer implements a unified `Searcher` interface supporting pluggable backends:
- **DuckDuckGo Lite**: High-speed HTML scraper requiring zero JavaScript execution or API keys.
- **SearXNG**: Privacy-focused meta-search engine integration using JSON format output.
- **Brave Search API**: Commercial web search index for enterprise deployments.
- **Cascade Searcher**: Supports multi-provider failover and parallel deduplication across search engines.

### 3. Pure Go DOM Parser and Boilerplate Stripper (`pkg/extractor`)

Unlike headless browser scrapers (Puppeteer, Playwright) that require 1.5 to 3.5 seconds per page, surfgate parses HTML streams directly in Go using `golang.org/x/net/html`.

#### Content-to-Tag Ratio (CTR)

$$\text{CTR}(e) = \frac{\text{Len}(\text{Text}(e))}{\text{Len}(\text{HTML}(e))}$$

#### Text Density Score

$$\text{Density}(e) = \frac{\text{Words}(e)}{\text{Links}(e) + 1} \cdot \left(1.0 - \lambda_{\text{boiler}} \cdot \mathbf{1}_{\text{blacklisted}}(e)\right)$$

Where blacklisted tags include `nav`, `footer`, `header`, `aside`, `script`, `style`, `noscript`, and classes containing `ad-`, `cookie`, `sidebar`, and `banner`. Elements with high content density are converted into clean GitHub Flavored Markdown, retaining headings, lists, tables, and links while stripping tracking query parameters.

### 4. Semantic Chunking and BM25 Ranking (`pkg/ranker`)

Extracted documents are split into semantic paragraph chunks of approximately 200 words. Candidate chunks are evaluated against the search query using Robertson-Spärck Jones BM25 with query term coverage boosting:

$$\text{Score}(c, Q) = \sum_{j=1}^m \text{IDF}(q_j) \cdot \frac{\text{TF}(q_j, c) \cdot (k_1 + 1)}{\text{TF}(q_j, c) + k_1 \cdot \left(1 - b + b \cdot \frac{|c|}{\text{avgdl}}\right)} + \gamma \cdot \text{Coverage}(c, Q)$$

$$\text{Coverage}(c, Q) = \frac{|\{q \in Q : q \in c\}|}{|Q|}$$

Default parameters:
- $k_1 = 1.2$
- $b = 0.75$
- $\gamma = 2.0$

The highest-scoring chunks fitting within the token budget (default 1,500 tokens) are selected and assigned sequential footnote numbers (`[^1]`, `[^2]`).

### 5. In-Memory LRU Document Cache (`pkg/extractor/cache.go`)

Parsed documents are stored in an in-memory thread-safe LRU cache with configurable TTL (default 6 hours). Repeat queries accessing the same source domains hit the memory cache in under 0.05 milliseconds, eliminating redundant external HTTP fetches.

### 6. Embedded Web Cockpit (`pkg/cockpit`)

A self-contained web cockpit is served on port 8686 via Go `embed.FS`. The interface provides:
- Live grounding console with instant preview of raw search results, cleaned markdown, and generated citations.
- Latency waterfall chart showing exact timings for search dispatch, page fetch, DOM parsing, and ranking.
- Token savings telemetry comparing raw HTML bytes against extracted markdown.
- Go runtime memory and goroutine monitor verifying heap usage remains within the 20MB budget.
