package search

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSearXNGSearcher(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		if q == "" {
			http.Error(w, "missing query", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"query": "golang proxy",
			"number_of_results": 2,
			"results": [
				{
					"title": "Go Reverse Proxy Docs",
					"url": "https://golang.org/pkg/net/http/httputil/",
					"content": "Package httputil provides HTTP utility-functions including reverse proxy.",
					"engine": "google",
					"score": 0.95
				},
				{
					"title": "Building Low Latency Go Proxies",
					"url": "https://example.com/proxy",
					"content": "A guide to building memory-efficient proxies in Go.",
					"engine": "duckduckgo",
					"score": 0.88
				}
			]
		}`))
	}))
	defer ts.Close()

	searcher := NewSearXNGSearcher(ts.URL, ts.Client())
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	results, err := searcher.Search(ctx, "golang proxy", SearchOptions{MaxResults: 2})
	if err != nil {
		t.Fatalf("unexpected search error: %v", err)
	}

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	if results[0].Title != "Go Reverse Proxy Docs" {
		t.Errorf("expected first title 'Go Reverse Proxy Docs', got %s", results[0].Title)
	}
	if results[0].Source != "searxng:google" {
		t.Errorf("expected source searxng:google, got %s", results[0].Source)
	}
}

func TestDuckDuckGoLiteParsing(t *testing.T) {
	sampleHTML := `<!DOCTYPE html>
	<html>
	<body>
		<table>
			<tr>
				<td>1.</td>
				<td>
					<a class="result-link" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fgolang.org%2Fdoc%2F">Go Documentation</a>
				</td>
			</tr>
			<tr>
				<td></td>
				<td class="result-snippet">Official documentation and guides for the Go programming language.</td>
			</tr>
			<tr>
				<td>2.</td>
				<td>
					<a class="result-link" href="https://pkg.go.dev">Go Packages</a>
				</td>
			</tr>
			<tr>
				<td></td>
				<td class="result-snippet">Find and explore standard and third-party Go packages.</td>
			</tr>
		</table>
	</body>
	</html>`

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(sampleHTML))
	}))
	defer ts.Close()

	ddg := &DuckDuckGoSearcher{
		baseURL:    ts.URL,
		httpClient: ts.Client(),
	}

	results, err := ddg.Search(context.Background(), "go doc", SearchOptions{MaxResults: 2})
	if err != nil {
		t.Fatalf("unexpected error parsing ddg lite html: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	if results[0].URL != "https://golang.org/doc/" {
		t.Errorf("expected unwrapped url 'https://golang.org/doc/', got '%s'", results[0].URL)
	}
	if results[0].Snippet != "Official documentation and guides for the Go programming language." {
		t.Errorf("unexpected snippet: %s", results[0].Snippet)
	}
}

func TestCascadeSearcher(t *testing.T) {
	primaryMock := NewMockSearcher([]SearchResult{}) // empty
	fallbackMock := NewMockSearcher([]SearchResult{
		{Title: "Fallback Result", URL: "https://fallback.com", Snippet: "from fallback"},
	})

	cascade := NewCascadeSearcher(StrategyFailover, primaryMock, fallbackMock)
	results, err := cascade.Search(context.Background(), "test", SearchOptions{MaxResults: 5})
	if err != nil {
		t.Fatalf("unexpected cascade error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result from fallback, got %d", len(results))
	}
	if results[0].Title != "Fallback Result" {
		t.Errorf("expected fallback result title, got %s", results[0].Title)
	}
}
