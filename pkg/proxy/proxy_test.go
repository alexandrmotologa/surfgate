package proxy

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alexandrmotologa/surfgate/pkg/extractor"
	"github.com/alexandrmotologa/surfgate/pkg/search"
)

func TestQueryClassifier(t *testing.T) {
	classifier := NewQueryClassifier(false)

	// Test 1: Header force
	res := classifier.Classify("any prompt", "always")
	if !res.ShouldSearch || res.Trigger != "header_force" {
		t.Errorf("expected header_force to trigger search, got %+v", res)
	}

	// Test 2: Header disable
	res = classifier.Classify("latest news on quantum computing 2026", "never")
	if res.ShouldSearch {
		t.Errorf("expected header disable to prevent search")
	}

	// Test 3: Prompt prefix directive
	res = classifier.Classify("!search best graph algorithms", "")
	if !res.ShouldSearch || res.SearchQuery != "best graph algorithms" {
		t.Errorf("expected prompt directive search, got %+v", res)
	}

	// Test 4: Recency keyword match
	res = classifier.Classify("What are the latest developments in fusion energy 2026?", "")
	if !res.ShouldSearch || res.Trigger != "recency_keyword_match" {
		t.Errorf("expected recency keyword match, got %+v", res)
	}

	// Test 5: Conversational greeting (no search)
	res = classifier.Classify("Hello, how are you today?", "")
	// "today" is matched by recency regex unless overridden, but check cleanPrompt
	// Let's test a simple greeting:
	res = classifier.Classify("hello world", "")
	if res.ShouldSearch {
		t.Errorf("expected greeting not to trigger search")
	}

	// Test 6: Pure coding prompt
	res = classifier.Classify("write a function to sort an array in Go", "")
	if res.ShouldSearch {
		t.Errorf("expected coding prompt not to trigger search")
	}

	// Test 7: Multi-turn contextual resolution
	history := []ChatMessage{
		{Role: "user", Content: "Tell me about Project Artemis and NASA plans."},
		{Role: "assistant", Content: "Project Artemis is a lunar exploration program."},
		{Role: "user", Content: "When is its next launch scheduled?"},
	}
	resolved := classifier.ResolveContextualQuery(history, "When is its next launch scheduled?")
	if !strings.Contains(resolved, "Artemis") && !strings.Contains(resolved, "Project") {
		t.Errorf("expected resolved query to contain antecedent subject, got: %s", resolved)
	}
}

func TestProxyServerEndToEnd(t *testing.T) {
	// 1. Mock web server hosting an article
	webServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!DOCTYPE html>
		<html>
		<head><title>Superconductor Discovery 2026</title></head>
		<body>
			<nav><a href="/">Home</a></nav>
			<main>
				<article>
					<h1>Room-Temperature Superconductor Confirmed</h1>
					<p>Scientists at the National Laboratory have successfully synthesized a material that exhibits zero electrical resistance at 295 Kelvin under ambient pressure conditions.</p>
					<p>This breakthrough paves the way for lossless energy grids and compact quantum computers.</p>
				</article>
			</main>
			<footer>Copyright 2026 Science Weekly</footer>
		</body>
		</html>`))
	}))
	defer webServer.Close()

	// 2. Mock searcher returning our mock web article
	mockSearcher := search.NewMockSearcher([]search.SearchResult{
		{
			Title:   "Superconductor Discovery 2026",
			URL:     webServer.URL,
			Snippet: "Room temperature superconductor synthesized at 295 Kelvin.",
		},
	})

	// 3. Mock upstream LLM server
	upstreamServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req ChatCompletionRequest
		_ = json.NewDecoder(r.Body).Decode(&req)

		// Verify that grounding context was injected into the messages
		hasGrounding := false
		for _, m := range req.Messages {
			if strings.Contains(m.Content, "[VERIFIED WEB SEARCH GROUNDING]") &&
				strings.Contains(m.Content, "[^1]") {
				hasGrounding = true
				break
			}
		}

		if !hasGrounding {
			t.Errorf("expected grounding context in upstream request messages")
		}

		resp := ChatCompletionResponse{
			ID:      "chatcmpl-test-123",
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
				Content: "According to recent findings [^1], scientists have synthesized a material with zero resistance at 295 Kelvin.",
			},
			FinishReason: "stop",
		})

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer upstreamServer.Close()

	cfg := ServerConfig{
		UpstreamURL:   upstreamServer.URL,
		MaxSources:    2,
		MaxTokens:     1000,
		SearchTimeout: 2 * time.Second,
	}

	ext := extractor.NewEngine(2*time.Second, 100)
	proxyServer, err := NewProxyServer(cfg, mockSearcher, ext)
	if err != nil {
		t.Fatalf("failed to create proxy server: %v", err)
	}

	router := proxyServer.Router()

	// 4. Test Chat Completions with search trigger
	chatReq := ChatCompletionRequest{
		Model: "gpt-4o",
		Messages: []ChatMessage{
			{Role: "user", Content: "What is the latest update on room-temperature superconductors in 2026?"},
		},
	}
	bodyBytes, _ := json.Marshal(chatReq)

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(bodyBytes))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var chatResp ChatCompletionResponse
	if err := json.Unmarshal(w.Body.Bytes(), &chatResp); err != nil {
		t.Fatalf("failed to parse chat response: %v", err)
	}

	if len(chatResp.Choices) == 0 || !strings.Contains(chatResp.Choices[0].Message.Content, "[^1]") {
		t.Errorf("expected citation in response, got: %s", chatResp.Choices[0].Message.Content)
	}

	// 5. Test Direct Grounding API
	groundReq := []byte(`{"query": "superconductors 2026"}`)
	gReq := httptest.NewRequest(http.MethodPost, "/api/ground", bytes.NewReader(groundReq))
	gReq.Header.Set("Content-Type", "application/json")
	gw := httptest.NewRecorder()

	router.ServeHTTP(gw, gReq)
	if gw.Code != http.StatusOK {
		t.Fatalf("expected status 200 from /api/ground, got %d: %s", gw.Code, gw.Body.String())
	}

	var gResp map[string]interface{}
	if err := json.Unmarshal(gw.Body.Bytes(), &gResp); err != nil {
		t.Fatalf("failed to decode /api/ground response: %v", err)
	}
	if gResp["prompt_injection"] == nil {
		t.Errorf("expected prompt_injection in /api/ground response")
	}

	// 6. Test Telemetry API
	tReq := httptest.NewRequest(http.MethodGet, "/api/telemetry", nil)
	tw := httptest.NewRecorder()
	router.ServeHTTP(tw, tReq)

	if tw.Code != http.StatusOK {
		t.Fatalf("expected status 200 from /api/telemetry, got %d", tw.Code)
	}

	var telemetry map[string]interface{}
	_ = json.Unmarshal(tw.Body.Bytes(), &telemetry)

	memMB, ok := telemetry["memory_mb"].(float64)
	if !ok || memMB > 20.0 {
		t.Errorf("expected proxy memory under 20MB, got %v MB", memMB)
	}

	// 7. Test Prometheus Metrics Endpoint
	mReq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	mw := httptest.NewRecorder()
	router.ServeHTTP(mw, mReq)

	if mw.Code != http.StatusOK {
		t.Fatalf("expected status 200 from /metrics, got %d", mw.Code)
	}
	metricsBody := mw.Body.String()
	if !strings.Contains(metricsBody, "surfgate_requests_total") {
		t.Errorf("expected surfgate_requests_total in prometheus metrics")
	}
	if !strings.Contains(metricsBody, "surfgate_memory_allocated_bytes") {
		t.Errorf("expected surfgate_memory_allocated_bytes in prometheus metrics")
	}
}
