package extractor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDOMStripperAndMarkdown(t *testing.T) {
	sampleHTML := `<!DOCTYPE html>
	<html>
	<head>
		<title>Next-Gen Battery Technology | TechNews</title>
		<style>body { background: #fff; } .ad { display: block; }</style>
		<script>console.log("analytics tracking");</script>
	</head>
	<body>
		<header>
			<nav>
				<a href="/">Home</a>
				<a href="/about">About Us</a>
				<a href="/login">Login</a>
			</nav>
		</header>
		<div class="cookie-banner">
			<p>We use cookies to improve your experience. <button>Accept All</button></p>
		</div>
		<div class="sidebar ad-container">
			<h3>Sponsored Links</h3>
			<a href="https://example-ad.com">Buy Cheap Gadgets Now!</a>
		</div>
		<main>
			<article>
				<h1>Solid-State Batteries Enter Mass Production</h1>
				<p>Researchers have confirmed that <strong>solid-state lithium cells</strong> have achieved commercial viability. Energy density exceeds 500 Wh/kg in continuous lab cycle tests.</p>
				<h2>Key Specifications</h2>
				<table>
					<tr>
						<th>Parameter</th>
						<th>Lithium-Ion</th>
						<th>Solid-State</th>
					</tr>
					<tr>
						<td>Energy Density</td>
						<td>260 Wh/kg</td>
						<td>520 Wh/kg</td>
					</tr>
					<tr>
						<td>Cycle Life</td>
						<td>1,200 cycles</td>
						<td>5,000 cycles</td>
					</tr>
				</table>
				<p>Further details are published on <a href="https://nature.com/articles/sample?utm_source=twitter&utm_medium=social">Nature Energy</a>.</p>
				<ul>
					<li>High thermal stability up to 180 degrees Celsius</li>
					<li>Fast charging to 80% capacity within 12 minutes</li>
				</ul>
			</article>
		</main>
		<footer>
			<p>Copyright 2026 TechNews Inc. All rights reserved. <a href="/privacy">Privacy Policy</a></p>
		</footer>
	</body>
	</html>`

	engine := NewEngine(2*time.Second, 100)
	doc, err := engine.ExtractHTML([]byte(sampleHTML), "https://technews.com/battery-tech")
	if err != nil {
		t.Fatalf("unexpected extract error: %v", err)
	}

	if doc.Title != "Next-Gen Battery Technology" {
		t.Errorf("expected cleaned title 'Next-Gen Battery Technology', got '%s'", doc.Title)
	}

	// Verify boilerplate tags were removed
	if strings.Contains(doc.Markdown, "Sponsored Links") {
		t.Errorf("expected ad container to be stripped from markdown")
	}
	if strings.Contains(doc.Markdown, "Accept All") {
		t.Errorf("expected cookie banner to be stripped from markdown")
	}
	if strings.Contains(doc.Markdown, "analytics tracking") {
		t.Errorf("expected script content to be stripped from markdown")
	}
	if strings.Contains(doc.Markdown, "Copyright 2026") {
		t.Errorf("expected footer to be stripped from markdown")
	}

	// Verify article content preserved
	if !strings.Contains(doc.Markdown, "# Solid-State Batteries Enter Mass Production") {
		t.Errorf("expected h1 heading preserved in markdown")
	}
	if !strings.Contains(doc.Markdown, "**solid-state lithium cells**") {
		t.Errorf("expected bold text preserved in markdown")
	}
	if !strings.Contains(doc.Markdown, "| Parameter | Lithium-Ion | Solid-State |") {
		t.Errorf("expected table header preserved in markdown")
	}
	if !strings.Contains(doc.Markdown, "[Nature Energy](https://nature.com/articles/sample)") {
		t.Errorf("expected link preserved and tracking parameters stripped, got markdown:\n%s", doc.Markdown)
	}
	if !strings.Contains(doc.Markdown, "- High thermal stability") {
		t.Errorf("expected list bullet preserved in markdown")
	}

	// Verify compression ratio
	if doc.CleanByteSize >= doc.RawByteSize {
		t.Errorf("expected clean byte size (%d) to be smaller than raw size (%d)", doc.CleanByteSize, doc.RawByteSize)
	}
}

func TestDocumentCacheLRU(t *testing.T) {
	cache := NewDocumentCache(2, 100*time.Millisecond)

	doc1 := &CleanDocument{URL: "https://a.com", Markdown: "Doc A"}
	doc2 := &CleanDocument{URL: "https://b.com", Markdown: "Doc B"}
	doc3 := &CleanDocument{URL: "https://c.com", Markdown: "Doc C"}

	cache.Set("https://a.com", doc1)
	cache.Set("https://b.com", doc2)

	// Access doc1 to make doc2 the LRU
	if _, found := cache.Get("https://a.com"); !found {
		t.Fatalf("expected doc1 in cache")
	}

	// Adding doc3 should evict doc2
	cache.Set("https://c.com", doc3)

	if _, found := cache.Get("https://b.com"); found {
		t.Errorf("expected doc2 to be evicted as LRU")
	}
	if _, found := cache.Get("https://a.com"); !found {
		t.Errorf("expected doc1 still in cache")
	}
	if _, found := cache.Get("https://c.com"); !found {
		t.Errorf("expected doc3 in cache")
	}

	stats := cache.Stats()
	if stats.Hits != 3 {
		t.Errorf("expected 3 hits, got %d", stats.Hits)
	}
	if stats.Evictions != 1 {
		t.Errorf("expected 1 eviction, got %d", stats.Evictions)
	}

	// Test TTL expiration
	time.Sleep(120 * time.Millisecond)
	if _, found := cache.Get("https://a.com"); found {
		t.Errorf("expected doc1 to be expired after TTL")
	}
}

func TestTrackingParamCleaner(t *testing.T) {
	raw := "https://example.com/docs?utm_source=email&utm_medium=cpc&id=42&fbclid=XYZ123#section"
	cleaned := CleanTrackingParams(raw)
	expected := "https://example.com/docs?id=42#section"
	if cleaned != expected {
		t.Errorf("expected '%s', got '%s'", expected, cleaned)
	}
}

func TestLiveHTTPFetchAndDecompress(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><head><title>Test Live</title></head><body><main><p>Live web content test.</p></main></body></html>`))
	}))
	defer ts.Close()

	engine := NewEngine(2*time.Second, 10)
	doc, err := engine.Extract(context.Background(), ts.URL, DefaultFetchOptions())
	if err != nil {
		t.Fatalf("unexpected fetch error: %v", err)
	}

	if !strings.Contains(doc.Markdown, "Live web content test.") {
		t.Errorf("expected content in extracted doc markdown, got: %s", doc.Markdown)
	}
}

func BenchmarkDOMStripper(b *testing.B) {
	var builder strings.Builder
	builder.WriteString(`<!DOCTYPE html><html><head><title>Benchmark Test</title></head><body>`)
	builder.WriteString(`<header><nav><a href="/">Home</a><a href="/news">News</a></nav></header>`)
	builder.WriteString(`<div class="sidebar ads">Banner Ad Text Here</div>`)
	builder.WriteString(`<article><h1>Title of the Article</h1>`)
	for i := 0; i < 50; i++ {
		builder.WriteString(`<p>This is paragraph number of high quality text containing important knowledge for search systems and LLM context extraction.</p>`)
	}
	builder.WriteString(`</article><footer>Footer text and copyright</footer></body></html>`)
	data := []byte(builder.String())

	parser := NewDOMParser()
	converter := NewMarkdownConverter("https://example.com/test")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		parsed, err := parser.Parse(data)
		if err != nil {
			b.Fatal(err)
		}
		_ = converter.Convert(parsed.RootNode)
	}
}
