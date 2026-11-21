package cockpit

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alexandrmotologa/surfgate/pkg/extractor"
	"github.com/alexandrmotologa/surfgate/pkg/proxy"
	"github.com/alexandrmotologa/surfgate/pkg/search"
)

func TestCockpitServerEmbeddedAssets(t *testing.T) {
	mockSearcher := search.NewMockSearcher([]search.SearchResult{
		{Title: "Test", URL: "https://example.com", Snippet: "snippet"},
	})
	ext := extractor.NewEngine(2*time.Second, 100)
	cfg := proxy.ServerConfig{
		MaxSources: 2,
		MaxTokens:  500,
	}
	ps, err := proxy.NewProxyServer(cfg, mockSearcher, ext)
	if err != nil {
		t.Fatalf("failed to create proxy: %v", err)
	}

	cockpit := NewServer(":8686", ps)
	handler := cockpit.Handler()

	// 1. Test GET / (index.html)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for root, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "surfgate") {
		t.Errorf("expected surfgate brand in index.html, got: %s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "Search Grounding Console") {
		t.Errorf("expected console in index.html")
	}

	// 2. Test GET /style.css
	reqCSS := httptest.NewRequest(http.MethodGet, "/style.css", nil)
	wCSS := httptest.NewRecorder()
	handler.ServeHTTP(wCSS, reqCSS)

	if wCSS.Code != http.StatusOK {
		t.Fatalf("expected 200 for style.css, got %d", wCSS.Code)
	}
	if !strings.Contains(wCSS.Body.String(), "--accent-cyan") {
		t.Errorf("expected css custom properties in style.css")
	}

	// 3. Test GET /app.js
	reqJS := httptest.NewRequest(http.MethodGet, "/app.js", nil)
	wJS := httptest.NewRecorder()
	handler.ServeHTTP(wJS, reqJS)

	if wJS.Code != http.StatusOK {
		t.Fatalf("expected 200 for app.js, got %d", wJS.Code)
	}
	if !strings.Contains(wJS.Body.String(), "DOMContentLoaded") {
		t.Errorf("expected JS logic in app.js")
	}

	// 4. Test API routing through cockpit (e.g. GET /api/health)
	reqHealth := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	wHealth := httptest.NewRecorder()
	handler.ServeHTTP(wHealth, reqHealth)

	if wHealth.Code != http.StatusOK {
		t.Fatalf("expected 200 for /api/health through cockpit, got %d", wHealth.Code)
	}
	if !strings.Contains(wHealth.Body.String(), "healthy") {
		t.Errorf("expected healthy status in response, got: %s", wHealth.Body.String())
	}
}
