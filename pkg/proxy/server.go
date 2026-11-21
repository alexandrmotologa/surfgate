package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/alexandrmotologa/surfgate/pkg/extractor"
	"github.com/alexandrmotologa/surfgate/pkg/ranker"
	"github.com/alexandrmotologa/surfgate/pkg/search"
)

// ServerConfig holds parameters for the reverse proxy.
type ServerConfig struct {
	ListenAddr    string
	UpstreamURL   string
	SearchBackend string
	MaxSources    int
	MaxTokens     int
	SearchTimeout time.Duration
	ForceSearch   bool
	APIKey        string
}

// GlobalProxyStats accumulates lifetime metrics.
type GlobalProxyStats struct {
	TotalRequests    int64   `json:"total_requests"`
	GroundedRequests int64   `json:"grounded_requests"`
	TokensSaved      int64   `json:"tokens_saved"`
	RawBytesIngested int64   `json:"raw_bytes_ingested"`
	CleanBytesOutput int64   `json:"clean_bytes_output"`
	TotalInternalMs  float64 `json:"total_internal_ms"`
}

// ProxyServer coordinates search grounding and proxies LLM requests.
type ProxyServer struct {
	cfg            ServerConfig
	upstreamTarget *url.URL
	searcher       search.Searcher
	extractor      *extractor.Engine
	chunker        *ranker.Chunker
	ranker         *ranker.BM25Ranker
	citationEngine *ranker.CitationEngine
	classifier     *QueryClassifier
	streamer       *StreamForwarder
	httpClient     *http.Client
	reverseProxy   *httputil.ReverseProxy

	historyMu      sync.RWMutex
	history        []GroundedRequestLog
	maxHistory     int

	statsMu        sync.Mutex
	stats          GlobalProxyStats
	startTime      time.Time
}

// NewProxyServer creates and initializes the grounding proxy server.
func NewProxyServer(cfg ServerConfig, searcher search.Searcher, ext *extractor.Engine) (*ProxyServer, error) {
	if cfg.MaxSources <= 0 {
		cfg.MaxSources = 5
	}
	if cfg.MaxTokens <= 0 {
		cfg.MaxTokens = 1500
	}
	if cfg.SearchTimeout <= 0 {
		cfg.SearchTimeout = 2500 * time.Millisecond
	}

	var upstream *url.URL
	var err error
	if cfg.UpstreamURL != "" {
		upstream, err = url.Parse(cfg.UpstreamURL)
		if err != nil {
			return nil, fmt.Errorf("invalid upstream url: %w", err)
		}
	}

	if ext == nil {
		ext = extractor.NewEngine(cfg.SearchTimeout, 1000)
	}

	chunker := ranker.NewChunker(ranker.DefaultChunkerOptions())
	bm25 := ranker.NewBM25Ranker()
	citationEngine := ranker.NewCitationEngine(cfg.MaxTokens, cfg.MaxSources)
	classifier := NewQueryClassifier(cfg.ForceSearch)

	ps := &ProxyServer{
		cfg:            cfg,
		upstreamTarget: upstream,
		searcher:       searcher,
		extractor:      ext,
		chunker:        chunker,
		ranker:         bm25,
		citationEngine: citationEngine,
		classifier:     classifier,
		streamer:       &StreamForwarder{},
		httpClient: &http.Client{
			Timeout: 120 * time.Second,
		},
		maxHistory: 100,
		startTime:  time.Now(),
	}

	if upstream != nil {
		ps.reverseProxy = httputil.NewSingleHostReverseProxy(upstream)
	}

	return ps, nil
}

// Router returns an http.Handler implementing all API and proxy routes.
func (s *ProxyServer) Router() http.Handler {
	mux := http.NewServeMux()

	// OpenAI-compatible routes
	mux.HandleFunc("/v1/chat/completions", s.handleChatCompletions)
	mux.HandleFunc("/v1/models", s.handlePassthrough)
	mux.HandleFunc("/v1/embeddings", s.handlePassthrough)

	// Standalone search grounding endpoints
	mux.HandleFunc("/api/ground", s.handleDirectGrounding)
	mux.HandleFunc("/api/search", s.handleDirectSearch)
	mux.HandleFunc("/api/telemetry", s.handleTelemetry)
	mux.HandleFunc("/api/health", s.handleHealth)
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/metrics", s.handlePrometheusMetrics)

	return s.corsMiddleware(mux)
}

func (s *ProxyServer) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS, PUT, DELETE")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Surfgate-Search, X-Requested-With")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// handleChatCompletions handles OpenAI chat completion requests with search grounding.
func (s *ProxyServer) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	var req ChatCompletionRequest
	if err := json.Unmarshal(bodyBytes, &req); err != nil {
		http.Error(w, "Invalid JSON payload", http.StatusBadRequest)
		return
	}

	lastPrompt := extractLastUserPrompt(req.Messages)
	headerOverride := r.Header.Get("X-Surfgate-Search")
	classification := s.classifier.Classify(lastPrompt, headerOverride)

	// If search is not needed and upstream is configured, pass through directly
	if !classification.ShouldSearch {
		atomic.AddInt64(&s.stats.TotalRequests, 1)
		s.proxyToUpstream(w, r, bodyBytes)
		return
	}

	// Multi-turn contextual query resolution
	resolvedQuery := s.classifier.ResolveContextualQuery(req.Messages, classification.SearchQuery)
	classification.SearchQuery = resolvedQuery

	// Format header check
	formatHeader := ranker.CitationFormat(strings.ToLower(strings.TrimSpace(r.Header.Get("X-Surfgate-Format"))))
	if formatHeader != ranker.FormatXML && formatHeader != ranker.FormatInline {
		formatHeader = ranker.FormatFootnote
	}

	// Execute search grounding
	totalStart := time.Now()
	groundingCtx, logEntry, err := s.ExecuteGroundingWithOpts(r.Context(), classification.SearchQuery, classification.Trigger, GroundingOptions{
		Format:      formatHeader,
		TokenBudget: s.cfg.MaxTokens,
	})
	if err != nil {
		// Log error and fallback to ungrounded prompt
		logEntry.Success = false
		logEntry.ErrorMessage = err.Error()
		s.recordLog(logEntry)
		s.proxyToUpstream(w, r, bodyBytes)
		return
	}

	// Inject grounding context into prompt messages
	injectedMessages := s.injectGroundingContext(req.Messages, groundingCtx.PromptInjection)
	req.Messages = injectedMessages

	modifiedBody, err := json.Marshal(req)
	if err != nil {
		http.Error(w, "Failed to encode modified payload", http.StatusInternalServerError)
		return
	}

	// Update telemetry
	logEntry.StreamMode = req.Stream
	logEntry.Success = true

	// If no upstream is configured, return synthetic grounded response (useful for standalone testing)
	if s.upstreamTarget == nil {
		totalInternal := time.Since(totalStart)
		logEntry.Waterfall.TotalRequestMs = float64(totalInternal.Microseconds()) / 1000.0
		s.recordLog(logEntry)

		if req.Stream {
			_ = SendSyntheticStreamResponse(w, fmt.Sprintf("Grounded Response:\n\nBased on retrieved web sources for '%s':\n%s", classification.SearchQuery, groundingCtx.PromptInjection), req.Model)
		} else {
			resp := ChatCompletionResponse{
				ID:      fmt.Sprintf("chatcmpl-grounded-%d", time.Now().UnixNano()),
				Object:  "chat.completion",
				Created: time.Now().Unix(),
				Model:   req.Model,
			}
			resp.Choices = append(resp.Choices, struct {
				Index        int         `json:"index"`
				Message      ChatMessage `json:"message"`
				FinishReason string      `json:"finish_reason"`
			}{
				Index: 0,
				Message: ChatMessage{
					Role:    "assistant",
					Content: fmt.Sprintf("Grounded response based on verified web sources:\n\n%s", groundingCtx.PromptInjection),
				},
				FinishReason: "stop",
			})
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(resp)
		}
		return
	}

	// Forward modified prompt to upstream LLM
	upstreamURL := *s.upstreamTarget
	upstreamURL.Path = strings.TrimRight(upstreamURL.Path, "/") + "/chat/completions"

	upstreamReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, upstreamURL.String(), bytes.NewReader(modifiedBody))
	if err != nil {
		http.Error(w, "Failed to construct upstream request", http.StatusInternalServerError)
		return
	}

	// Copy original authorization and content headers
	upstreamReq.Header.Set("Content-Type", "application/json")
	if auth := r.Header.Get("Authorization"); auth != "" {
		upstreamReq.Header.Set("Authorization", auth)
	} else if s.cfg.APIKey != "" {
		upstreamReq.Header.Set("Authorization", "Bearer "+s.cfg.APIKey)
	}

	upstreamStart := time.Now()
	upstreamResp, err := s.httpClient.Do(upstreamReq)
	if err != nil {
		http.Error(w, fmt.Sprintf("Upstream LLM error: %v", err), http.StatusBadGateway)
		return
	}
	defer upstreamResp.Body.Close()

	if req.Stream {
		ttft, streamErr := s.streamer.ForwardSSE(r.Context(), w, upstreamResp, groundingCtx.CitationsList)
		totalDuration := time.Since(totalStart)
		logEntry.Waterfall.UpstreamTTFTMs = float64(ttft.Microseconds()) / 1000.0
		logEntry.Waterfall.TotalRequestMs = float64(totalDuration.Microseconds()) / 1000.0
		if streamErr != nil {
			logEntry.ErrorMessage = streamErr.Error()
		}
		s.recordLog(logEntry)
	} else {
		w.Header().Set("Content-Type", upstreamResp.Header.Get("Content-Type"))
		if len(groundingCtx.CitationsList) > 0 {
			if citData, err := json.Marshal(groundingCtx.CitationsList); err == nil {
				w.Header().Set("X-Surfgate-Citations", string(citData))
			}
		}
		w.WriteHeader(upstreamResp.StatusCode)
		_, _ = io.Copy(w, upstreamResp.Body)

		totalDuration := time.Since(totalStart)
		logEntry.Waterfall.UpstreamTTFTMs = float64(time.Since(upstreamStart).Microseconds()) / 1000.0
		logEntry.Waterfall.TotalRequestMs = float64(totalDuration.Microseconds()) / 1000.0
		s.recordLog(logEntry)
	}
}

// GroundingOptions customizes grounding generation per request.
type GroundingOptions struct {
	Format      ranker.CitationFormat
	TokenBudget int
}

// ExecuteGrounding runs the search, extraction, and BM25 ranking pipeline with defaults.
func (s *ProxyServer) ExecuteGrounding(ctx context.Context, query string, trigger string) (*ranker.GroundedContext, GroundedRequestLog, error) {
	return s.ExecuteGroundingWithOpts(ctx, query, trigger, GroundingOptions{
		Format:      ranker.FormatFootnote,
		TokenBudget: s.cfg.MaxTokens,
	})
}

// ExecuteGroundingWithOpts executes grounding with custom format and token constraints.
func (s *ProxyServer) ExecuteGroundingWithOpts(ctx context.Context, query string, trigger string, gOpts GroundingOptions) (*ranker.GroundedContext, GroundedRequestLog, error) {
	var log GroundedRequestLog
	log.ID = fmt.Sprintf("req-%d", time.Now().UnixNano())
	log.Timestamp = time.Now()
	log.Query = query
	log.Trigger = trigger
	log.SearchSource = s.searcher.Name()

	totalInternalStart := time.Now()

	// 1. Search phase
	searchStart := time.Now()
	searchOpts := search.SearchOptions{
		MaxResults: s.cfg.MaxSources,
		Timeout:    s.cfg.SearchTimeout,
	}
	rawResults, err := s.searcher.Search(ctx, query, searchOpts)
	searchDuration := time.Since(searchStart)
	log.Waterfall.SearchDispatchMs = float64(searchDuration.Microseconds()) / 1000.0

	if err != nil {
		return nil, log, fmt.Errorf("search failed: %w", err)
	}

	// Apply Domain Trust Policy (boost authority domains & strip blacklisted spam)
	trustPolicy := search.DefaultDomainTrustPolicy()
	results := trustPolicy.FilterAndBoost(rawResults)
	log.SearchResults = results

	if len(results) == 0 {
		return nil, log, fmt.Errorf("no search results found for query")
	}

	// 2. Fetch & DOM extraction phase
	var urls []string
	for _, r := range results {
		urls = append(urls, r.URL)
	}

	fetchOpts := extractor.DefaultFetchOptions()
	fetchOpts.Timeout = s.cfg.SearchTimeout

	fetchStart := time.Now()
	cleanDocs := s.extractor.ExtractBatch(ctx, urls, fetchOpts)
	fetchDuration := time.Since(fetchStart)

	// Resilient fallback: if web pages were blocked or unreachable, ground using search snippets
	if len(cleanDocs) == 0 {
		for _, r := range results {
			if strings.TrimSpace(r.Snippet) != "" {
				cleanDocs = append(cleanDocs, &extractor.CleanDocument{
					URL:             r.URL,
					CanonicalURL:    r.URL,
					Title:           r.Title,
					Markdown:        r.Snippet,
					RawByteSize:     len(r.Snippet) * 4,
					CleanByteSize:   len(r.Snippet),
					WordCount:       len(strings.Fields(r.Snippet)),
					EstimatedTokens: extractor.EstimateTokens(r.Snippet),
					FetchedAt:       time.Now(),
				})
			}
		}
	}

	var totalParseDuration time.Duration
	var rawBytes, cleanBytes int
	for _, d := range cleanDocs {
		totalParseDuration += d.ParseDuration
		rawBytes += d.RawByteSize
		cleanBytes += d.CleanByteSize
	}

	log.Waterfall.PageFetchMs = float64((fetchDuration - totalParseDuration).Microseconds()) / 1000.0
	log.Waterfall.DOMParseMs = float64(totalParseDuration.Microseconds()) / 1000.0

	// 3. Chunking & BM25 ranking phase
	rankStart := time.Now()
	var allChunks []*ranker.Chunk
	for _, doc := range cleanDocs {
		chunks := s.chunker.ChunkDocument(doc)
		boost := trustPolicy.GetDomainBoost(doc.CanonicalURL)
		for _, c := range chunks {
			c.DomainBoost = boost
		}
		allChunks = append(allChunks, chunks...)
	}

	ranked := s.ranker.Rank(query, allChunks)

	budget := gOpts.TokenBudget
	if budget <= 0 {
		budget = s.cfg.MaxTokens
	}
	format := gOpts.Format
	if format == "" {
		format = ranker.FormatFootnote
	}

	groundingCtx := s.citationEngine.AssembleWithBudget(query, ranked, budget, format)
	rankDuration := time.Since(rankStart)
	log.Waterfall.BM25RankMs = float64(rankDuration.Microseconds()) / 1000.0

	totalInternalDuration := time.Since(totalInternalStart)
	log.Waterfall.TotalInternalMs = float64(totalInternalDuration.Microseconds()) / 1000.0
	log.PromptInjection = groundingCtx.PromptInjection

	// 4. Token savings calculations
	rawTokens := rawBytes / 4
	cleanTokens := cleanBytes / 4
	tokensSaved := rawTokens - cleanTokens
	if tokensSaved < 0 {
		tokensSaved = 0
	}
	ratio := 1.0
	if rawBytes > 0 {
		ratio = float64(cleanBytes) / float64(rawBytes)
	}
	// Estimated cost savings at $5 per 1M tokens (typical cloud search API vs clean extraction)
	costSavedUSD := (float64(tokensSaved) / 1000000.0) * 5.0

	log.TokenSavings = TokenSavingsTelemetry{
		RawWebBytes:           rawBytes,
		CleanMarkdownBytes:     cleanBytes,
		RawWebTokens:          rawTokens,
		CleanTokens:           cleanTokens,
		TokensSaved:           tokensSaved,
		CompressionRatio:      ratio,
		EstimatedCostSavedUSD: costSavedUSD,
	}
	log.Citations = groundingCtx.CitationsList

	// Update cumulative stats
	s.statsMu.Lock()
	s.stats.TotalRequests++
	s.stats.GroundedRequests++
	s.stats.TokensSaved += int64(tokensSaved)
	s.stats.RawBytesIngested += int64(rawBytes)
	s.stats.CleanBytesOutput += int64(cleanBytes)
	s.stats.TotalInternalMs += log.Waterfall.TotalInternalMs
	s.statsMu.Unlock()

	return groundingCtx, log, nil
}

func (s *ProxyServer) injectGroundingContext(messages []ChatMessage, contextPrompt string) []ChatMessage {
	if contextPrompt == "" {
		return messages
	}

	var result []ChatMessage
	systemInjected := false

	for _, m := range messages {
		if !systemInjected && strings.EqualFold(m.Role, "system") {
			// Append grounding instructions to existing system message
			m.Content = m.Content + "\n\n" + contextPrompt
			systemInjected = true
		}
		result = append(result, m)
	}

	if !systemInjected {
		// Insert synthetic system message at beginning
		groundingMsg := ChatMessage{
			Role:    "system",
			Content: contextPrompt,
		}
		result = append([]ChatMessage{groundingMsg}, result...)
	}

	return result
}

func (s *ProxyServer) proxyToUpstream(w http.ResponseWriter, r *http.Request, body []byte) {
	if s.reverseProxy != nil {
		r.Body = io.NopCloser(bytes.NewReader(body))
		s.reverseProxy.ServeHTTP(w, r)
		return
	}
	// No upstream defined: return simple acknowledge
	w.Header().Set("Content-Type", "application/json")
	resp := map[string]interface{}{
		"id":      fmt.Sprintf("chatcmpl-mock-%d", time.Now().UnixNano()),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"choices": []map[string]interface{}{
			{
				"index": 0,
				"message": map[string]string{
					"role":    "assistant",
					"content": "No upstream LLM configured. surfgate passthrough operational.",
				},
				"finish_reason": "stop",
			},
		},
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *ProxyServer) handlePassthrough(w http.ResponseWriter, r *http.Request) {
	if s.reverseProxy != nil {
		s.reverseProxy.ServeHTTP(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"data": [{"id": "surfgate-grounded-v1", "object": "model"}]}`))
}

func (s *ProxyServer) handleDirectGrounding(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var payload struct {
		Query     string `json:"query"`
		Format    string `json:"format,omitempty"`
		MaxTokens int    `json:"max_tokens,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || strings.TrimSpace(payload.Query) == "" {
		http.Error(w, "Missing or invalid query in JSON body", http.StatusBadRequest)
		return
	}

	gOpts := GroundingOptions{
		Format:      ranker.CitationFormat(payload.Format),
		TokenBudget: payload.MaxTokens,
	}

	gCtx, logEntry, err := s.ExecuteGroundingWithOpts(r.Context(), payload.Query, "direct_api", gOpts)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	logEntry.Success = true
	s.recordLog(logEntry)

	response := map[string]interface{}{
		"query":            gCtx.Query,
		"prompt_injection": gCtx.PromptInjection,
		"citations":        gCtx.CitationsList,
		"total_tokens":     gCtx.TotalTokens,
		"waterfall":        logEntry.Waterfall,
		"token_savings":    logEntry.TokenSavings,
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

func (s *ProxyServer) handleDirectSearch(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query().Get("q")
	if query == "" {
		http.Error(w, "Missing 'q' query parameter", http.StatusBadRequest)
		return
	}

	results, err := s.searcher.Search(r.Context(), query, search.DefaultSearchOptions())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(results)
}

func (s *ProxyServer) handleTelemetry(w http.ResponseWriter, r *http.Request) {
	s.historyMu.RLock()
	historyCopy := make([]GroundedRequestLog, len(s.history))
	copy(historyCopy, s.history)
	s.historyMu.RUnlock()

	s.statsMu.Lock()
	statsCopy := s.stats
	s.statsMu.Unlock()

	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	response := map[string]interface{}{
		"uptime_seconds":  time.Since(s.startTime).Seconds(),
		"global_stats":    statsCopy,
		"recent_requests": historyCopy,
		"cache_stats":     s.extractor.Cache().Stats(),
		"memory_mb":       float64(m.Alloc) / 1024.0 / 1024.0,
		"system_ram_mb":   float64(m.Sys) / 1024.0 / 1024.0,
		"goroutines":      runtime.NumGoroutine(),
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

func (s *ProxyServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	memMB := float64(m.Alloc) / 1024.0 / 1024.0
	status := "healthy"
	if memMB > 50.0 {
		status = "degraded"
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":          status,
		"version":         "1.0.0",
		"search_backend":  s.searcher.Name(),
		"allocated_mb":    memMB,
		"goroutines":      runtime.NumGoroutine(),
		"uptime_seconds":  time.Since(s.startTime).Seconds(),
	})
}

func (s *ProxyServer) recordLog(entry GroundedRequestLog) {
	s.historyMu.Lock()
	defer s.historyMu.Unlock()

	s.history = append([]GroundedRequestLog{entry}, s.history...)
	if len(s.history) > s.maxHistory {
		s.history = s.history[:s.maxHistory]
	}
}

func extractLastUserPrompt(messages []ChatMessage) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if strings.EqualFold(messages[i].Role, "user") {
			return messages[i].Content
		}
	}
	return ""
}
