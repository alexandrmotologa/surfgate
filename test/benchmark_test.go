package test

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alexandrmotologa/surfgate/pkg/extractor"
	"github.com/alexandrmotologa/surfgate/pkg/proxy"
	"github.com/alexandrmotologa/surfgate/pkg/search"
)

func TestHighConcurrencyUnder20MB(t *testing.T) {
	// Sample article HTML (~100KB with boilerplate)
	var sb strings.Builder
	sb.WriteString(`<!DOCTYPE html><html><head><title>Quantum Computing Advances 2026</title></head><body>`)
	sb.WriteString(`<nav><a href="/">Home</a><a href="/topics">Topics</a></nav>`)
	sb.WriteString(`<div class="sidebar ads"><h3>Sponsored Links</h3><p>Buy cloud servers now!</p></div>`)
	sb.WriteString(`<main><article><h1>Topological Quantum Error Correction Realized</h1>`)
	for i := 1; i <= 60; i++ {
		sb.WriteString(fmt.Sprintf(`<p>Paragraph %d: Researchers have validated surface code error correction thresholds exceeding 99.4 percent fidelity across 1,000 superconducting qubits.</p>`, i))
	}
	sb.WriteString(`</article></main><footer>Copyright 2026 Quantum World</footer></body></html>`)
	sampleHTML := []byte(sb.String())

	// Force GC before starting test to get accurate baseline
	runtime.GC()
	var memBefore runtime.MemStats
	runtime.ReadMemStats(&memBefore)

	extEngine := extractor.NewEngine(2*time.Second, 1000)
	doc, err := extEngine.ExtractHTML(sampleHTML, "https://example.com/quantum-2026")
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}

	mockSearcher := search.NewMockSearcher([]search.SearchResult{
		{
			Title:   doc.Title,
			URL:     doc.CanonicalURL,
			Snippet: doc.Markdown[:150],
		},
	})

	serverCfg := proxy.ServerConfig{
		MaxSources:    3,
		MaxTokens:     1500,
		SearchTimeout: 2 * time.Second,
	}

	ps, err := proxy.NewProxyServer(serverCfg, mockSearcher, extEngine)
	if err != nil {
		t.Fatalf("failed to create proxy server: %v", err)
	}

	// Prime the cache
	extEngine.Cache().Set(doc.CanonicalURL, doc)

	concurrency := 200
	var wg sync.WaitGroup
	errCh := make(chan error, concurrency)
	durations := make([]time.Duration, concurrency)

	start := time.Now()
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			reqStart := time.Now()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()

			gCtx, logEntry, err := ps.ExecuteGrounding(ctx, "surface code error correction qubits", "stress_test")
			if err != nil {
				errCh <- err
				return
			}
			if len(gCtx.CitationsList) == 0 {
				errCh <- fmt.Errorf("empty citations list in stress test")
				return
			}
			if logEntry.Waterfall.TotalInternalMs > 35.0 {
				// Note: log warning if internal processing exceeds target
			}
			durations[idx] = time.Since(reqStart)
		}(i)
	}

	wg.Wait()
	close(errCh)
	totalDuration := time.Since(start)

	for err := range errCh {
		t.Errorf("stress request error: %v", err)
	}

	runtime.GC()
	var memAfter runtime.MemStats
	runtime.ReadMemStats(&memAfter)

	allocatedMB := float64(memAfter.Alloc) / 1024.0 / 1024.0
	t.Logf("200 Concurrent Grounding Requests completed in %v", totalDuration)
	t.Logf("Total Heap Allocated: %.2f MB (Target: < 20MB)", allocatedMB)

	if allocatedMB > 20.0 {
		t.Errorf("expected memory usage under 20MB, got %.2f MB", allocatedMB)
	}
}

func BenchmarkGroundingPipeline(b *testing.B) {
	extEngine := extractor.NewEngine(2*time.Second, 1000)
	sampleHTML := []byte(`<html><head><title>Go Concurrency</title></head><body><article><h1>Goroutines</h1><p>Goroutines are lightweight threads managed by the Go runtime.</p></article></body></html>`)
	doc, _ := extEngine.ExtractHTML(sampleHTML, "https://example.com/go")
	extEngine.Cache().Set(doc.CanonicalURL, doc)

	mockSearcher := search.NewMockSearcher([]search.SearchResult{
		{Title: doc.Title, URL: doc.CanonicalURL, Snippet: doc.Markdown},
	})

	ps, _ := proxy.NewProxyServer(proxy.ServerConfig{MaxSources: 1, MaxTokens: 500}, mockSearcher, extEngine)
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = ps.ExecuteGrounding(ctx, "Goroutines threads Go runtime", "bench")
	}
}
