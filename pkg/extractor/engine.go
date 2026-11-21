package extractor

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Engine combines fetching, caching, DOM parsing, and markdown generation.
type Engine struct {
	fetcher   *Fetcher
	parser    *DOMParser
	cache     *DocumentCache
}

// NewEngine creates a ready-to-use extraction engine.
func NewEngine(timeout time.Duration, cacheEntries int) *Engine {
	return &Engine{
		fetcher:   NewFetcher(timeout),
		parser:    NewDOMParser(),
		cache:     NewDocumentCache(cacheEntries, 6*time.Hour),
	}
}

// Extract fetches the page (or hits cache), cleans the HTML, and formats it to markdown.
func (e *Engine) Extract(ctx context.Context, targetURL string, opts FetchOptions) (*CleanDocument, error) {
	cleanURL := CleanTrackingParams(targetURL)

	// Check cache first
	if cached, found := e.cache.Get(cleanURL); found {
		return cached, nil
	}

	fetchRes, err := e.fetcher.Fetch(ctx, targetURL, opts)
	if err != nil {
		return nil, err
	}

	parseStart := time.Now()
	parsed, err := e.parser.Parse(fetchRes.Body)
	if err != nil {
		return nil, fmt.Errorf("extraction failed for %s: %w", targetURL, err)
	}

	converter := NewMarkdownConverter(fetchRes.FinalURL)
	md := converter.Convert(parsed.RootNode)
	parseDuration := time.Since(parseStart)

	cleanBytes := len(md)
	wordCount := countWords(md)
	estTokens := EstimateTokens(md)

	title := parsed.Title
	if title == "" {
		title = targetURL
	}

	doc := &CleanDocument{
		URL:             targetURL,
		CanonicalURL:    fetchRes.FinalURL,
		Title:           title,
		Markdown:        md,
		RawByteSize:     fetchRes.RawWireSize,
		CleanByteSize:   cleanBytes,
		WordCount:       wordCount,
		EstimatedTokens: estTokens,
		FetchDuration:   fetchRes.Duration,
		ParseDuration:   parseDuration,
		FetchedAt:       time.Now(),
	}

	e.cache.Set(cleanURL, doc)
	return doc, nil
}

// ExtractHTML parses pre-fetched or raw HTML bytes without performing network I/O.
func (e *Engine) ExtractHTML(htmlBytes []byte, sourceURL string) (*CleanDocument, error) {
	parseStart := time.Now()
	parsed, err := e.parser.Parse(htmlBytes)
	if err != nil {
		return nil, err
	}

	cleanURL := CleanTrackingParams(sourceURL)
	converter := NewMarkdownConverter(cleanURL)
	md := converter.Convert(parsed.RootNode)
	parseDuration := time.Since(parseStart)

	title := parsed.Title
	if title == "" {
		title = sourceURL
	}

	doc := &CleanDocument{
		URL:             sourceURL,
		CanonicalURL:    cleanURL,
		Title:           title,
		Markdown:        md,
		RawByteSize:     len(htmlBytes),
		CleanByteSize:   len(md),
		WordCount:       countWords(md),
		EstimatedTokens: EstimateTokens(md),
		ParseDuration:   parseDuration,
		FetchedAt:       time.Now(),
	}

	return doc, nil
}

// ExtractBatch concurrently fetches and cleans multiple URLs within a bounded worker pool.
func (e *Engine) ExtractBatch(ctx context.Context, urls []string, opts FetchOptions) []*CleanDocument {
	if len(urls) == 0 {
		return nil
	}

	results := make([]*CleanDocument, len(urls))
	var wg sync.WaitGroup

	// Maximum 8 concurrent fetches to conserve system sockets and memory
	semaphore := make(chan struct{}, 8)

	for i, u := range urls {
		wg.Add(1)
		go func(idx int, target string) {
			defer wg.Done()
			select {
			case semaphore <- struct{}{}:
				defer func() { <-semaphore }()
			case <-ctx.Done():
				return
			}

			doc, err := e.Extract(ctx, target, opts)
			if err == nil && doc != nil {
				results[idx] = doc
			}
		}(i, u)
	}

	wg.Wait()

	var validDocs []*CleanDocument
	for _, d := range results {
		if d != nil && len(d.Markdown) > 0 {
			validDocs = append(validDocs, d)
		}
	}

	return validDocs
}

// Cache returns the underlying document cache.
func (e *Engine) Cache() *DocumentCache {
	return e.cache
}
