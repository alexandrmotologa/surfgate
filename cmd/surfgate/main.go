package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/alexandrmotologa/surfgate/pkg/cockpit"
	"github.com/alexandrmotologa/surfgate/pkg/config"
	"github.com/alexandrmotologa/surfgate/pkg/extractor"
	"github.com/alexandrmotologa/surfgate/pkg/proxy"
	"github.com/alexandrmotologa/surfgate/pkg/search"
)

var (
	version = "1.0.0"
	commit  = "main"
	date    = "2026-11-21"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]
	switch command {
	case "proxy":
		runProxy(os.Args[2:])
	case "query":
		runQuery(os.Args[2:])
	case "extract":
		runExtract(os.Args[2:])
	case "cockpit":
		runCockpit(os.Args[2:])
	case "version", "--version", "-v":
		fmt.Printf("surfgate v%s (%s, %s)\n", version, commit, date)
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", command)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`surfgate - Self-hosted search and citation grounding reverse proxy

Usage:
  surfgate <command> [flags]

Commands:
  proxy     Start the OpenAI-compatible grounding proxy server
  query     Search the web and extract clean grounded markdown
  extract   Inspect DOM content cleaner on a target URL
  cockpit   Launch the embedded web cockpit directly
  version   Display version and build information

Run 'surfgate <command> --help' for details on each subcommand.`)
}

func runProxy(args []string) {
	fs := flag.NewFlagSet("proxy", flag.ExitOnError)
	configFile := fs.String("config", "", "Path to surfgate.yaml config file")
	listenAddr := fs.String("listen", ":8600", "Listen address for OpenAI-compatible reverse proxy")
	upstreamURL := fs.String("upstream", "", "Upstream LLM base URL (e.g. https://api.openai.com/v1 or http://localhost:11434/v1)")
	searchBackend := fs.String("search-backend", "duckduckgo", "Search engine: duckduckgo, searxng, brave, cascade, or mock")
	searxngURL := fs.String("searxng-url", "http://localhost:8080", "SearXNG instance URL")
	braveKey := fs.String("brave-key", "", "Brave Search API key")
	maxSources := fs.Int("max-sources", 5, "Maximum web sources to ingest per query")
	maxTokens := fs.Int("max-tokens", 1500, "Maximum token budget for grounded context")
	forceSearch := fs.Bool("force-search", false, "Force web grounding on all requests without gating")
	enableCockpit := fs.Bool("cockpit", true, "Enable embedded web cockpit on secondary port")
	cockpitPort := fs.String("cockpit-port", ":8686", "Port for embedded web cockpit")
	_ = fs.Parse(args)

	cfg, err := config.LoadConfig(*configFile)
	if err != nil {
		log.Printf("Warning: failed to parse config file: %v, using defaults", err)
	}

	// Flag overrides
	if isFlagPassed(fs, "listen") {
		cfg.Proxy.ListenAddr = *listenAddr
	}
	if isFlagPassed(fs, "upstream") {
		cfg.Proxy.UpstreamURL = *upstreamURL
	}
	if isFlagPassed(fs, "search-backend") {
		cfg.Proxy.SearchBackend = *searchBackend
	}
	if isFlagPassed(fs, "searxng-url") {
		cfg.Search.SearXNGURL = *searxngURL
	}
	if isFlagPassed(fs, "brave-key") {
		cfg.Search.BraveKey = *braveKey
	}
	if isFlagPassed(fs, "max-sources") {
		cfg.Proxy.MaxSources = *maxSources
	}
	if isFlagPassed(fs, "max-tokens") {
		cfg.Proxy.MaxTokens = *maxTokens
	}
	if isFlagPassed(fs, "force-search") {
		cfg.Proxy.ForceSearch = *forceSearch
	}
	if isFlagPassed(fs, "cockpit") {
		cfg.Cockpit.Enabled = *enableCockpit
	}
	if isFlagPassed(fs, "cockpit-port") {
		cfg.Cockpit.ListenAddr = *cockpitPort
	}

	searcher := buildSearcher(cfg.Proxy.SearchBackend, cfg.Search.SearXNGURL, cfg.Search.BraveKey)
	extEngine := extractor.NewEngine(cfg.Proxy.SearchTimeout, cfg.Cache.MaxEntries)

	serverCfg := proxy.ServerConfig{
		ListenAddr:    cfg.Proxy.ListenAddr,
		UpstreamURL:   cfg.Proxy.UpstreamURL,
		SearchBackend: cfg.Proxy.SearchBackend,
		MaxSources:    cfg.Proxy.MaxSources,
		MaxTokens:     cfg.Proxy.MaxTokens,
		SearchTimeout: cfg.Proxy.SearchTimeout,
		ForceSearch:   cfg.Proxy.ForceSearch,
	}

	proxyServer, err := proxy.NewProxyServer(serverCfg, searcher, extEngine)
	if err != nil {
		log.Fatalf("Failed to initialize proxy server: %v", err)
	}

	// Start Cockpit if enabled
	if cfg.Cockpit.Enabled {
		cockpitServer := cockpit.NewServer(cfg.Cockpit.ListenAddr, proxyServer)
		go func() {
			log.Printf("Cockpit web dashboard active on http://localhost%s", cfg.Cockpit.ListenAddr)
			if err := cockpitServer.Start(); err != nil && err != http.ErrServerClosed {
				log.Printf("Cockpit error: %v", err)
			}
		}()
	}

	httpServer := &http.Server{
		Addr:    cfg.Proxy.ListenAddr,
		Handler: proxyServer.Router(),
	}

	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("surfgate proxy listening on %s (upstream: %s, search: %s)",
			cfg.Proxy.ListenAddr,
			displayUpstream(cfg.Proxy.UpstreamURL),
			searcher.Name(),
		)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server failed: %v", err)
		}
	}()

	<-stopChan
	log.Println("Shutting down surfgate gracefully...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
	log.Println("Shutdown complete.")
}

func runQuery(args []string) {
	if len(args) == 0 {
		fmt.Println("Usage: surfgate query <search-terms> [--backend duckduckgo] [--format markdown|json] [--out file.md]")
		os.Exit(1)
	}

	fs := flag.NewFlagSet("query", flag.ExitOnError)
	backend := fs.String("backend", "duckduckgo", "Search backend: duckduckgo, searxng, brave, mock")
	searxngURL := fs.String("searxng-url", "http://localhost:8080", "SearXNG URL")
	braveKey := fs.String("brave-key", "", "Brave Search API key")
	format := fs.String("format", "markdown", "Output format: markdown, json, or prompt")
	maxSources := fs.Int("max-sources", 3, "Max sources to search")
	outFile := fs.String("out", "", "Output destination file")
	_ = fs.Parse(args[1:])

	queryText := args[0]
	searcher := buildSearcher(*backend, *searxngURL, *braveKey)
	extEngine := extractor.NewEngine(3*time.Second, 100)

	serverCfg := proxy.ServerConfig{
		MaxSources:    *maxSources,
		MaxTokens:     1500,
		SearchTimeout: 3 * time.Second,
	}

	ps, err := proxy.NewProxyServer(serverCfg, searcher, extEngine)
	if err != nil {
		log.Fatalf("Initialization error: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	gCtx, logEntry, err := ps.ExecuteGrounding(ctx, queryText, "cli_query")
	if err != nil {
		log.Fatalf("Query failed: %v", err)
	}

	var output string
	if *format == "json" {
		data, _ := json.MarshalIndent(map[string]interface{}{
			"query":         queryText,
			"waterfall":     logEntry.Waterfall,
			"token_savings": logEntry.TokenSavings,
			"citations":     gCtx.CitationsList,
			"prompt":        gCtx.PromptInjection,
		}, "", "  ")
		output = string(data)
	} else if *format == "prompt" {
		output = gCtx.PromptInjection
	} else {
		// Markdown report
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("# Search Grounding Report: %s\n\n", queryText))
		sb.WriteString(fmt.Sprintf("**Engine:** %s | **Internal Latency:** %.2f ms | **Tokens Saved:** %d (%.1f%%)\n\n",
			logEntry.SearchSource,
			logEntry.Waterfall.TotalInternalMs,
			logEntry.TokenSavings.TokensSaved,
			(1.0-logEntry.TokenSavings.CompressionRatio)*100,
		))
		sb.WriteString("## Verified Citations\n\n")
		for _, c := range gCtx.CitationsList {
			sb.WriteString(fmt.Sprintf("%s [%s](%s)\n> %s\n\n", c.Anchor, c.Title, c.URL, c.Snippet))
		}
		sb.WriteString("## Prompt Injection\n\n```markdown\n")
		sb.WriteString(gCtx.PromptInjection)
		sb.WriteString("```\n")
		output = sb.String()
	}

	if *outFile != "" {
		if err := os.WriteFile(*outFile, []byte(output), 0644); err != nil {
			log.Fatalf("Failed to write output to %s: %v", *outFile, err)
		}
		fmt.Printf("Wrote report to %s\n", *outFile)
	} else {
		fmt.Println(output)
	}
}

func runExtract(args []string) {
	if len(args) == 0 {
		fmt.Println("Usage: surfgate extract <url> [--clean] [--stats] [--out file.md]")
		os.Exit(1)
	}

	fs := flag.NewFlagSet("extract", flag.ExitOnError)
	stats := fs.Bool("stats", true, "Show extraction statistics and compression ratio")
	outFile := fs.String("out", "", "Save clean markdown to file")
	_ = fs.Parse(args[1:])

	targetURL := args[0]
	extEngine := extractor.NewEngine(5*time.Second, 10)

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	doc, err := extEngine.Extract(ctx, targetURL, extractor.DefaultFetchOptions())
	if err != nil {
		log.Fatalf("Extraction failed: %v", err)
	}

	if *stats {
		ratio := 1.0 - (float64(doc.CleanByteSize) / float64(doc.RawByteSize))
		fmt.Printf("--- Extraction Telemetry ---\n")
		fmt.Printf("Title:          %s\n", doc.Title)
		fmt.Printf("Canonical URL:  %s\n", doc.CanonicalURL)
		fmt.Printf("Raw Wire Bytes: %d bytes (%.1f KB)\n", doc.RawByteSize, float64(doc.RawByteSize)/1024.0)
		fmt.Printf("Clean Markdown: %d bytes (%.1f KB)\n", doc.CleanByteSize, float64(doc.CleanByteSize)/1024.0)
		fmt.Printf("Compression:    %.1f%% reduction\n", ratio*100)
		fmt.Printf("Word Count:     %d words\n", doc.WordCount)
		fmt.Printf("Estimated Tkn:  %d tokens\n", doc.EstimatedTokens)
		fmt.Printf("Fetch Time:     %v\n", doc.FetchDuration)
		fmt.Printf("DOM Parse Time: %v\n", doc.ParseDuration)
		fmt.Printf("----------------------------\n\n")
	}

	if *outFile != "" {
		if err := os.WriteFile(*outFile, []byte(doc.Markdown), 0644); err != nil {
			log.Fatalf("Failed to save output to %s: %v", *outFile, err)
		}
		fmt.Printf("Saved markdown to %s\n", *outFile)
	} else {
		fmt.Println(doc.Markdown)
	}
}

func runCockpit(args []string) {
	fs := flag.NewFlagSet("cockpit", flag.ExitOnError)
	port := fs.String("port", ":8686", "Listen port for web cockpit")
	backend := fs.String("backend", "duckduckgo", "Search backend: duckduckgo, searxng, brave, mock")
	searxngURL := fs.String("searxng-url", "http://localhost:8080", "SearXNG instance URL")
	braveKey := fs.String("brave-key", "", "Brave Search API key")
	_ = fs.Parse(args)

	searcher := buildSearcher(*backend, *searxngURL, *braveKey)
	extEngine := extractor.NewEngine(3*time.Second, 1000)

	serverCfg := proxy.ServerConfig{
		MaxSources:    5,
		MaxTokens:     1500,
		SearchTimeout: 3 * time.Second,
	}

	ps, err := proxy.NewProxyServer(serverCfg, searcher, extEngine)
	if err != nil {
		log.Fatalf("Initialization error: %v", err)
	}

	cockpitServer := cockpit.NewServer(*port, ps)
	log.Printf("surfgate cockpit running on http://localhost%s", *port)
	if err := cockpitServer.Start(); err != nil {
		log.Fatalf("Cockpit server terminated: %v", err)
	}
}

func buildSearcher(backend, searxngURL, braveKey string) search.Searcher {
	switch strings.ToLower(backend) {
	case "searxng":
		return search.NewSearXNGSearcher(searxngURL, nil)
	case "brave":
		return search.NewBraveSearcher(braveKey, nil)
	case "local", "local_docs":
		s, err := search.NewLocalDocsSearcher("./docs")
		if err != nil {
			log.Printf("Warning: failed initializing local docs searcher: %v", err)
			return search.NewDuckDuckGoSearcher(nil)
		}
		return s
	case "cascade":
		primary := search.NewDuckDuckGoSearcher(nil)
		fallback := search.NewSearXNGSearcher(searxngURL, nil)
		return search.NewCascadeSearcher(search.StrategyFailover, primary, fallback)
	case "mock":
		return search.NewMockSearcher([]search.SearchResult{
			{Title: "Solid-State Batteries 2026 Commercial Update", URL: "https://example.com/articles/solid-state-2026", Snippet: "Solid-state lithium battery production hits commercial scale with 520 Wh/kg energy density."},
			{Title: "Room-Temperature Superconductivity Confirmed", URL: "https://example.com/news/superconductors-2026", Snippet: "Zero electrical resistance demonstrated at 295 Kelvin under ambient conditions."},
			{Title: "Concurrency and Networking Enhancements", URL: "https://example.com/tech/networking-updates", Snippet: "Runtime scheduler introduces zero-allocation HTTP parser primitives and lower latency."},
		})
	case "duckduckgo", "ddg":
		fallthrough
	default:
		return search.NewDuckDuckGoSearcher(nil)
	}
}

func displayUpstream(urlStr string) string {
	if urlStr == "" {
		return "standalone (mock completion)"
	}
	return urlStr
}

func isFlagPassed(fs *flag.FlagSet, name string) bool {
	found := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})
	return found
}
