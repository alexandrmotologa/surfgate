package proxy

import (
	"time"

	"github.com/alexandrmotologa/surfgate/pkg/ranker"
	"github.com/alexandrmotologa/surfgate/pkg/search"
)

// ChatMessage represents a single message in an OpenAI chat completion conversation.
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	Name    string `json:"name,omitempty"`
}

// ChatCompletionRequest represents an incoming OpenAI /v1/chat/completions payload.
type ChatCompletionRequest struct {
	Model       string        `json:"model"`
	Messages    []ChatMessage `json:"messages"`
	Stream      bool          `json:"stream,omitempty"`
	Temperature *float64      `json:"temperature,omitempty"`
	TopP        *float64      `json:"top_p,omitempty"`
	MaxTokens   *int          `json:"max_tokens,omitempty"`
	N           *int          `json:"n,omitempty"`
	User        string        `json:"user,omitempty"`
}

// ChatCompletionResponse represents standard non-streaming response.
type ChatCompletionResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Index        int         `json:"index"`
		Message      ChatMessage `json:"message"`
		FinishReason string      `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage,omitempty"`
}

// LatencyWaterfall breaks down the execution time of each pipeline phase.
type LatencyWaterfall struct {
	SearchDispatchMs float64 `json:"search_dispatch_ms"`
	PageFetchMs      float64 `json:"page_fetch_ms"`
	DOMParseMs       float64 `json:"dom_parse_ms"`
	BM25RankMs       float64 `json:"bm25_rank_ms"`
	TotalInternalMs  float64 `json:"total_internal_ms"`
	UpstreamTTFTMs   float64 `json:"upstream_ttft_ms,omitempty"`
	TotalRequestMs   float64 `json:"total_request_ms"`
}

// TokenSavingsTelemetry tracks compression efficiency and estimated dollar savings.
type TokenSavingsTelemetry struct {
	RawWebBytes           int     `json:"raw_web_bytes"`
	CleanMarkdownBytes     int     `json:"clean_markdown_bytes"`
	RawWebTokens          int     `json:"raw_web_tokens"`
	CleanTokens           int     `json:"clean_tokens"`
	TokensSaved           int     `json:"tokens_saved"`
	CompressionRatio      float64 `json:"compression_ratio"`
	EstimatedCostSavedUSD float64 `json:"estimated_cost_saved_usd"`
}

// GroundedRequestLog records telemetry of an executed grounding query for the Cockpit.
type GroundedRequestLog struct {
	ID              string                `json:"id"`
	Timestamp       time.Time             `json:"timestamp"`
	Query           string                `json:"query"`
	Trigger         string                `json:"trigger"`
	SearchSource    string                `json:"search_source"`
	PromptInjection string                `json:"prompt_injection,omitempty"`
	SearchResults   []search.SearchResult `json:"search_results"`
	Citations       []ranker.Citation     `json:"citations"`
	Waterfall       LatencyWaterfall      `json:"waterfall"`
	TokenSavings    TokenSavingsTelemetry `json:"token_savings"`
	StreamMode      bool                  `json:"stream_mode"`
	Success         bool                  `json:"success"`
	ErrorMessage    string                `json:"error_message,omitempty"`
}
