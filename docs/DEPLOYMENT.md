# surfgate Deployment Guide

surfgate compiles to a single, static binary with zero external runtime dependencies. The web cockpit assets are embedded directly into the executable via Go embed.

---

## 1. Quick Start with Docker Compose

The simplest way to run surfgate alongside a private SearXNG instance:

```bash
# Clone the repository
git clone https://github.com/alexandrmotologa/surfgate.git
cd surfgate

# Start services
docker compose up -d
```

Once running:
- OpenAI reverse proxy endpoint: `http://localhost:8600/v1`
- Embedded web cockpit: `http://localhost:8686`
- SearXNG private search instance: `http://localhost:8080`

---

## 2. Standalone Binary Deployment

### Build from Source

Requirements: Go 1.22 or newer.

```bash
# Build the binary
go build -ldflags="-s -w" -o surfgate ./cmd/surfgate

# Verify installation
./surfgate version
```

### Launch Proxy with Default DuckDuckGo Lite Backend

```bash
./surfgate proxy \
  --listen ":8600" \
  --upstream "https://api.openai.com/v1" \
  --search-backend "duckduckgo" \
  --cockpit \
  --cockpit-port ":8686"
```

### Launch with Local Ollama Instance

```bash
./surfgate proxy \
  --listen ":8600" \
  --upstream "http://localhost:11434/v1" \
  --search-backend "duckduckgo"
```

Configure your LLM client (e.g., OpenWebUI, LangChain, or Python OpenAI SDK) to point its base URL to `http://localhost:8600/v1`.

---

## 3. Systemd Service Configuration (Linux)

Create `/etc/systemd/system/surfgate.service`:

```ini
[Unit]
Description=surfgate Search Grounding Proxy
After=network.target

[Service]
Type=simple
User=surfgate
Group=surfgate
WorkingDirectory=/opt/surfgate
ExecStart=/usr/local/bin/surfgate proxy --config /etc/surfgate/surfgate.yaml
Restart=on-failure
RestartSec=5s
LimitNOFILE=65536

# Security hardening
ProtectSystem=strict
ProtectHome=true
NoNewPrivileges=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
```

Enable and start the service:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now surfgate
sudo systemctl status surfgate
```

---

## 4. Environment Variables Reference

| Variable | Default | Purpose |
| :--- | :--- | :--- |
| `SURFGATE_LISTEN` | `:8600` | Address and port for OpenAI reverse proxy |
| `SURFGATE_UPSTREAM` | `""` | Upstream LLM provider base URL |
| `SURFGATE_SEARCH_BACKEND` | `duckduckgo` | Search backend (`duckduckgo`, `searxng`, `brave`, `cascade`, `mock`) |
| `SURFGATE_SEARXNG_URL` | `http://localhost:8080` | Endpoint for private SearXNG instance |
| `SURFGATE_BRAVE_KEY` | `""` | Subscription token for Brave Search API |
| `SURFGATE_COCKPIT_LISTEN` | `:8686` | Port for embedded web dashboard |
| `SURFGATE_MAX_SOURCES` | `5` | Maximum number of search sources to ingest per query |
| `SURFGATE_MAX_TOKENS` | `1500` | Token budget ceiling for prompt context |
| `SURFGATE_FORCE_SEARCH` | `false` | Force web search grounding on every inbound request |
