# surfgate: Architecture and Engineering Master Plan
High-Speed Self-Hosted Real-Time Web Search & Citation Grounding Proxy for LLMs
Target: Ultra-Low-Latency Go Proxy (< 20MB RAM, < 35ms processing) with Embedded Web Cockpit

---

## 1. Problem Statement and Scope

### 1.1 Enterprise Search Grounding and Data Privacy
Retrieval-Augmented Generation (RAG) and autonomous agents increasingly require up-to-date real-time public web grounding. However, existing commercial solutions introduce major bottlenecks:
1. **Data Leakage & Compliance Risks**: Cloud search grounding APIs (e.g., Perplexity Enterprise, Tavily, Exa) require sending raw enterprise queries and sensitive user prompts to external SaaS endpoints, violating strict GDPR, HIPAA, and internal data privacy mandates.
2. **Excessive Recurring Costs**: Commercial search APIs charge \$5 to \$15 per 1,000 queries. At multi-agent enterprise scales, search costs frequently surpass the LLM inference costs themselves.
3. **Severe Context Window Bloat**: Scraping raw web pages typically yields 80% to 95% irrelevant boilerplate (navigation menus, cookie consent banners, marketing ads, tracking scripts, CSS). Ingesting raw HTML quickly consumes tens of thousands of expensive LLM tokens.
4. **Latency Bottlenecks**: Headless browser automation (Puppeteer, Playwright) requires 1.5 to 3.5 seconds per page render, destroying conversational responsiveness in live voice or chat applications.

### 1.2 The surfgate Solution
`surfgate` is a self-hosted, high-concurrency search grounding engine and reverse proxy written in pure Go:
- **Zero-Dependency Fast HTML-to-Markdown Engine**: Parses HTML DOM streams directly in Go using an optimized Readability heuristic, stripping scripts, styling, ads, and navigation elements in $< 5\text{ms}$ on standard CPU cores.
- **Pluggable Search Aggregation**: Supports local private SearXNG instances, DuckDuckGo Lite, Brave Search, or custom internal enterprise Elasticsearch/OpenSearch indices.
- **Density-Weighted Citation Chunking**: Segments clean text into semantic paragraphs, scores them against the user query, and formats the top snippets with strict markdown citation anchors (`[^1]`, `[^2]`).
- **OpenAI-Compatible Drop-In Proxy**: Transparently intercepts `/v1/chat/completions` calls. When an incoming query triggers a web grounding condition, `surfgate` fetches, cleans, and injects grounded context into the prompt before streaming the upstream response to the client.
- **Embedded Web Cockpit**: A sleek dashboard on port 8686 featuring an interactive query playground, token savings calculator, latency waterfall, and source citation inspector.

---

## 2. System Architecture

```
+-------------------------------------------------------------+
|                      Client Application                     |
|      (LangChain, LlamaIndex, OpenAI SDK, OpenWebUI)         |
+-------------------------------------------------------------+
                               |
               HTTP Request (REST / /v1/chat)
                               v
+-------------------------------------------------------------+
|                       surfgate Proxy                        |
|                                                             |
|  +--------------------+        +-------------------------+  |
|  | Query Router &     |------->| Web Intent Classifier   |  |
|  | Request Parser     |        | (Regex + Semantic Gating|  |
|  +--------------------+        +-------------------------+  |
|                                             |               |
|                                             v               |
|  +-------------------------------------------------------+  |
|  |              Search Orchestration Layer               |  |
|  |  - Parallel Search Dispatch (SearXNG / DDG / Brave)   |  |
|  |  - Async HTTP Fetcher Pool (Keep-Alive, Brotli/Gzip)  |  |
|  +-------------------------------------------------------+  |
|                                             |               |
|                                             v               |
|  +-------------------------------------------------------+  |
|  |        Pure Go HTML Readability & Boilerplate Stripper |  |
|  |  - DOM Traversal with Content Density Scoring         |  |
|  |  - Removes <nav>, <header>, <footer>, <aside>, <script>|  |
|  |  - Markdown Formatter with Table & Link Preservation  |  |
|  +-------------------------------------------------------+  |
|                                             |               |
|                                             v               |
|  +-------------------------------------------------------+  |
|  |             Citation Grounding & Ranking              |  |
|  |  - BM25 + Query Term Coverage Scoring                 |  |
|  |  - Top-K Snippet Selection (Token Budget Enforcement) |  |
|  |  - Injects Footnote Anchors: [^1] -> https://...      |  |
|  +-------------------------------------------------------+  |
|                                             |               |
|               +-----------------------------+               |
|               |                                             |
|   Direct REST /search API                       /v1/chat    |
|               v                                             v
|   +-----------------------+              +-----------------------+
|   | Grounded JSON Output  |              | Upstream LLM Dispatch |
|   | {query, results, ...} |              | (Context Injected)    |
|   +-----------------------+              +-----------------------+
|               |                                     |       |
+---------------|-------------------------------------|-------+
                |                                     |
                v                                     v
+-----------------------------------+  +----------------------+
|        Client Receives            |  | Embedded Cockpit     |
|   Clean Grounded Response /       |  | (Port 8686)          |
|   Streaming Grounded Tokens       |  | - Live Query Tester  |
+-----------------------------------+  | - Token Economy View |
                                       | - Latency Waterfall  |
                                       +----------------------+
```

---

## 3. Mathematical Formulation & Algorithmic Principles

### 3.1 Content Density Scoring for DOM Nodes
To extract the substantive article body without running a heavy browser headless engine, each DOM element node $e$ is assigned a Content-to-Tag Ratio (CTR) and Text Density Score:

$$\text{CTR}(e) = \frac{\text{Len}(\text{Text}(e))}{\text{Len}(\text{HTML}(e))}$$

$$\text{Density}(e) = \frac{\text{Words}(e)}{\text{Links}(e) + 1} \cdot \left(1.0 - \lambda_{\text{boiler}} \cdot \mathbf{1}_{\text{blacklisted}}(e)\right)$$

Where blacklisted tags include `nav`, `footer`, `header`, `aside`, `script`, `style`, `noscript`, and classes containing `ad-`, `cookie-`, `sidebar-`, `banner-`. Nodes with $\text{Density}(e) > \theta_{\text{content}}$ are retained and transformed into clean Markdown.

### 3.2 Snippet Relevance and Query Term Coverage
Extracted article paragraphs are chunked into windows $C = \{c_1, c_2, \dots, c_p\}$ of approximately 200 words. For a search query $Q$ with terms $\{q_1, q_2, \dots, q_m\}$, the relevance score of chunk $c$ is:

$$\text{Score}(c, Q) = \sum_{j=1}^m \text{IDF}(q_j) \cdot \frac{\text{TF}(q_j, c) \cdot (k_1 + 1)}{\text{TF}(q_j, c) + k_1 \cdot \left(1 - b + b \cdot \frac{|c|}{\text{avgdl}}\right)} + \gamma \cdot \text{Coverage}(c, Q)$$

$$\text{Coverage}(c, Q) = \frac{|\{q \in Q : q \in c\}|}{|Q|}$$

Chunks are ranked by $\text{Score}(c, Q)$ and the top $K$ chunks fitting within the user's allocated token budget (e.g., 1,500 tokens) are selected for prompt augmentation.

### 3.3 Citation Ingestion and Footnote Anchors
Selected snippets are normalized and indexed with numeric references:
```markdown
[1] "Snippet text from source A..." (Source: https://domain-a.com/article)
[2] "Snippet text from source B..." (Source: https://domain-b.com/docs)
```
The prompt injects instructions: *"Ground all factual claims using [1], [2] citation markers corresponding strictly to the provided reference sources."*

---

## 4. Component Design and Subsystems

### 4.1 Search Provider Backends (`pkg/search`)
- **SearXNG Provider**: Connects to any self-hosted or public SearXNG instance using JSON output (`format=json`).
- **DuckDuckGo Lite Provider**: High-speed HTML scraper for DuckDuckGo Lite without JavaScript requirements.
- **Brave Search API Provider**: Optional commercial API adapter for setups requiring enterprise web search scale.
- **Intranet / Custom OpenSearch Provider**: Configurable endpoint for internal enterprise wikis and Confluence instances.

### 4.2 Fast DOM Parser & Content Cleaner (`pkg/extractor`)
- Pure Go HTML parser based on `golang.org/x/net/html`.
- Extracts clean text, headings (`#`, `##`), bullet lists, and tables while discarding layout bloat.
- Eliminates tracking parameters (`utm_*`, `fbclid`, `gclid`) from canonical citation URLs.
- In-memory LRU cache stores parsed web documents with configurable TTL (default: 6 hours) to eliminate redundant external HTTP fetches.

### 4.3 Reverse Proxy & Grounding Middleware (`pkg/proxy`)
- Implements `http.Handler` compatible with standard OpenAI SDKs:
  - `POST /v1/chat/completions`
  - `POST /v1/embeddings` (passthrough)
  - `GET /v1/models` (passthrough)
- Query Interceptor: Detects when the user message requests current information (e.g., dates, news, "latest", "current price", or explicit search flag) or enforces search on every prompt.
- Executes concurrent web searches and content fetches with a strict timeout (e.g., 1,500ms max).
- Appends synthetic system/context message with grounded source snippets.

### 4.4 Embedded Web Cockpit (`pkg/cockpit`)
- Serves interactive dashboard on port 8686.
- Features:
  - **Live Query Grounding Playground**: Type any query, see raw web search results, extracted clean markdown, and LLM grounded response with citations.
  - **Token Savings Telemetry**: Compares raw web page tokens vs. extracted clean tokens, showing real-time token and cost savings.
  - **Latency Breakdown Waterfall**: Visualizes search query time, page fetch time, DOM parsing time, and LLM time-to-first-token.

---

## 5. Command-Line Interface (CLI)

```bash
# Start surfgate as an OpenAI-compatible grounding reverse proxy
surfgate proxy \
  --listen ":8600" \
  --upstream "https://api.openai.com/v1" \
  --search-backend "searxng" \
  --searxng-url "http://localhost:8080" \
  --max-sources 5 \
  --max-tokens 2000 \
  --cockpit

# Direct CLI search and clean extraction
surfgate query "latest advancements in solid state battery tech 2026" \
  --backend "duckduckgo" \
  --format markdown \
  --out ./reports/battery_search.md

# Inspect content cleaner on any raw URL
surfgate extract "https://en.wikipedia.org/wiki/SpaceX_Starship" \
  --clean \
  --stats

# Launch Cockpit server directly
surfgate cockpit --port 8686
```

---

## 6. Directory Structure

```
B:\workgit\surfgate\
├── cmd/
│   └── surfgate/
│       └── main.go                  # Main entry point & subcommands
├── pkg/
│   ├── search/
│   │   ├── searcher.go              # Search provider interface
│   │   ├── searxng.go               # SearXNG API backend
│   │   ├── duckduckgo.go            # DuckDuckGo Lite backend
│   │   ├── brave.go                 # Brave Search API backend
│   │   └── types.go                 # Search result data structures
│   ├── extractor/
│   │   ├── fetcher.go               # Concurrent HTTP client with compression
│   │   ├── dom.go                   # Pure Go HTML parser & tree walker
│   │   ├── density.go               # Content-to-Tag ratio & boilerplate stripper
│   │   ├── markdown.go              # Clean markdown converter
│   │   └── cache.go                 # In-memory LRU document cache
│   ├── ranker/
│   │   ├── chunker.go               # Semantic paragraph chunking
│   │   ├── bm25.go                  # Query-snippet relevance scoring
│   │   └── citations.go             # Footnote anchor injector & URL normalizer
│   ├── proxy/
│   │   ├── server.go                # OpenAI-compatible HTTP reverse proxy
│   │   ├── interceptor.go           # Web intent classifier & prompt modifier
│   │   └── streaming.go             # SSE token stream forwarder
│   └── cockpit/
│       ├── server.go                # Embedded HTTP server
│       └── web/
│           ├── index.html           # Interactive grounding workbench
│           ├── app.js               # Live query tester & telemetry waterfall
│           └── style.css            # Dark tech clean UI styling
├── test/
│   ├── extractor_test.go            # Boilerplate stripping accuracy tests
│   └── proxy_test.go                # End-to-end proxy streaming tests
├── go.mod
├── go.sum
├── README.md
└── MASTER_PLAN.md
```

---

## 7. Implementation Roadmap

### Phase 1: Search Providers and Fast Fetcher
- Initialize Go module `github.com/mtlglabs/surfgate`.
- Implement `Searcher` interface with SearXNG and DuckDuckGo Lite adapters.
- Build high-speed HTTP fetcher with connection pooling, gzip/brotli decoding, and timeout controls.

### Phase 2: Pure Go HTML Stripper & Readability Engine
- Implement DOM tree traversal without external dependencies.
- Build tag blacklisting, link density calculation, and content node identification.
- Implement HTML-to-Markdown formatter preserving tables and bold headings.
- Verify memory allocation: $< 2\text{MB}$ per parsed page.

### Phase 3: Citation Ranking & Grounding Middleware
- Implement semantic chunking and BM25 snippet ranking.
- Implement footnote anchor injection (`[^1]`, `[^2]`).
- Build prompt augmentation middleware with token budget guardrails.

### Phase 4: OpenAI-Compatible Reverse Proxy
- Implement `/v1/chat/completions` endpoint with SSE streaming support.
- Implement automatic intent classifier to trigger web search on informational queries.
- Passthrough non-search queries with zero latency overhead.

### Phase 5: Embedded Web Cockpit
- Build dashboard on port 8686.
- Build live query tester with instant side-by-side view (Raw HTML vs Cleaned Markdown vs Grounded LLM Response).
- Build latency waterfall and token cost reduction metrics.

### Phase 6: Verification and Benchmarks
- Benchmark throughput: handle 200 concurrent search/grounding requests under 20MB RAM.
- Ensure total non-network processing overhead $< 35\text{ms}$.
- Integration testing with Ollama, vLLM, and OpenAI clients.
