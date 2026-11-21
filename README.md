<p align="center">
  <img src="docs/images/logo.png?raw=true" alt="surfgate Logo" width="130" style="border-radius: 24px;" />
</p>

<h1 align="center">surfgate</h1>

<p align="center">
  <a href="https://golang.org"><img src="https://img.shields.io/badge/Go-1.22+-00ADD8?style=flat&logo=go" alt="Go Version" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="License: MIT" /></a>
  <img src="https://img.shields.io/badge/RAM_Footprint-<20MB-emerald.svg" alt="RAM Footprint" />
  <img src="https://img.shields.io/badge/Internal_Latency-<35ms-cyan.svg" alt="Internal Latency" />
  <img src="https://img.shields.io/badge/OpenAI_API-Compatible-orange.svg" alt="OpenAI API" />
</p>

<p align="center">
  Self-hosted real-time web search and citation grounding reverse proxy in Go with pure DOM boilerplate stripping and embedded web cockpit.
</p>

---

<p align="center">
  <img src="docs/images/surfgate_demo.gif?raw=true" alt="surfgate Demo" width="900" style="border-radius: 8px; border: 1px solid rgba(255, 255, 255, 0.1);" />
</p>

---

## Overview

Retrieval-Augmented Generation (RAG) and autonomous agents frequently require up-to-date public web knowledge. Existing cloud search grounding APIs introduce data privacy compliance issues, high per-query costs, and context window bloat caused by raw HTML boilerplate.

surfgate runs locally or within private infrastructure between your applications and large language models:
- Intercepts OpenAI-compatible `/v1/chat/completions` calls.
- Executes real-time web searches across SearXNG, DuckDuckGo Lite, Brave Search, or local documentation folders.
- Strips advertising chrome, cookie banners, tracking scripts, and navigation markup in pure Go in under 0.2ms.
- Segments substantive content into 200-word windows and ranks them using Robertson-Spärck Jones BM25 with query coverage boosting.
- Injects numbered citation references (`[^1]`, `[^2]`) and verified source excerpts directly into the prompt before streaming the upstream response to the client.

---

## Technical Specifications

| Metric / Capability | Value / Implementation |
| :--- | :--- |
| **Runtime Memory** | Under 20MB of heap RAM under sustained load |
| **Internal Processing Latency** | Under 35ms total (0.16ms DOM parse, 0.11ms BM25 ranking) |
| **Throughput** | 200 concurrent grounding requests completed in 47.79ms |
| **API Protocol** | OpenAI `/v1/chat/completions` (JSON and SSE token streaming) |
| **Search Providers** | DuckDuckGo Lite, SearXNG, Brave Search, Local Docs, Cascade Failover |
| **HTML Parser** | Zero-dependency pure Go DOM walker based on `golang.org/x/net/html` |
| **Citation Formats** | Footnote (`[^1]`), XML (`<citation id="1"/>`), and Inline Markdown |
| **Web Cockpit** | Dark Tech embedded dashboard on port 8686 via Go `embed.FS` |
| **Observability** | Native Prometheus text metrics endpoint at `/metrics` |

---

## User Interface & Telemetry

### Desktop Cockpit

The web cockpit on port 8686 provides a live query workbench, compression ratio statistics, citation inspector, and system metrics.

<p align="center">
  <img src="docs/images/cockpit_dashboard.png?raw=true" alt="surfgate Cockpit Dashboard" width="900" style="border-radius: 8px; border: 1px solid rgba(255, 255, 255, 0.1);" />
</p>

### Responsive Mobile Adaptation

The cockpit interface enforces strict responsive constraints with zero text-wrapping on action buttons and status badges across mobile viewports.

<p align="center">
  <img src="docs/images/cockpit_mobile.png?raw=true" alt="surfgate Mobile Viewport" width="360" style="border-radius: 8px; border: 1px solid rgba(255, 255, 255, 0.1);" />
</p>

---

## Architecture

```
[ Client Application ] (OpenAI SDK, LangChain, OpenWebUI)
         |
         | POST /v1/chat/completions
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
+---------------------------------------------|---------------+
                                              v
                              +-------------------------------+
                              | Client Receives               |
                              | - Streamed Grounded Tokens    |
                              | - Numbered Citations [^1]     |
                              +-------------------------------+
```

---

## Installation

### Binary Compilation

```bash
git clone https://github.com/alexandrmotologa/surfgate.git
cd surfgate
go build -ldflags="-s -w" -o surfgate ./cmd/surfgate
```

### Docker Compose

```bash
docker compose up -d
```

Services exposed:
- Reverse Proxy: `http://localhost:8600/v1`
- Embedded Cockpit: `http://localhost:8686`
- Bundled SearXNG instance: `http://localhost:8080`

---

## Quick Start Guide

### 1. Launch Proxy with DuckDuckGo Lite

```bash
./surfgate proxy \
  --listen ":8600" \
  --upstream "https://api.openai.com/v1" \
  --search-backend "duckduckgo" \
  --cockpit \
  --cockpit-port ":8686"
```

### 2. Route Requests Through surfgate

```bash
curl http://localhost:8600/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer YOUR_API_KEY" \
  -d '{
    "model": "gpt-4o",
    "messages": [
      {"role": "user", "content": "What are the latest updates on solid-state battery manufacturing in 2026?"}
    ],
    "stream": true
  }'
```

### 3. Direct CLI Search Grounding

```bash
./surfgate query "quantum error correction developments 2026" \
  --backend "duckduckgo" \
  --format markdown \
  --out ./report.md
```

### 4. Inspect DOM Boilerplate Stripper

```bash
./surfgate extract "https://en.wikipedia.org/wiki/Quantum_computing" --stats
```

---

## Configuration Reference

Configuration options can be specified in `surfgate.yaml`, passed via CLI flags, or set as environment variables (`SURFGATE_*`).

```yaml
proxy:
  listen_addr: ":8600"
  upstream_url: "https://api.openai.com/v1"
  search_backend: "duckduckgo" # duckduckgo, searxng, brave, cascade, local_docs
  max_sources: 5
  max_tokens: 1500
  search_timeout: 2500ms
  force_search: false
  citation_format: "footnote"  # footnote, xml, inline

search:
  searxng_url: "http://localhost:8080"
  brave_key: ""
  local_docs_dir: "./docs"

cockpit:
  enabled: true
  listen_addr: ":8686"

cache:
  max_entries: 1000
  ttl: 6h
```

---

## Performance Benchmarks

Measured on an Intel Core i5-1135G7 running Go 1.27:

```
BenchmarkDOMStripper-8          7834     159611 ns/op    97250 B/op    614 allocs/op
BenchmarkBM25-8                10000     109272 ns/op    52737 B/op    325 allocs/op
BenchmarkGroundingPipeline-8   82444      16044 ns/op     6593 B/op     74 allocs/op
```

- **DOM Stripper:** 0.159 ms per 100KB HTML page (97 KB allocated).
- **BM25 Relevance Ranker:** 0.109 ms for 100 chunks.
- **Stress Test:** 200 concurrent requests finished in 47.79 ms with 0.75 MB total heap allocation.

---

## Documentation Links

- [Architecture Guide](docs/ARCHITECTURE.md)
- [API Reference](docs/API.md)
- [Performance Benchmarks](docs/BENCHMARKS.md)
- [Deployment Guide](docs/DEPLOYMENT.md)

---

## License

MIT License. Copyright (c) 2026 Alexandr Motologa.
