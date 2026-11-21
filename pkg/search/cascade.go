package search

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
)

// CascadeStrategy defines how multiple providers are coordinated.
type CascadeStrategy string

const (
	StrategyFailover      CascadeStrategy = "failover"
	StrategyParallelMerge CascadeStrategy = "parallel_merge"
)

// CascadeSearcher orchestrates multiple search providers with failover or parallel merging.
type CascadeSearcher struct {
	primary   Searcher
	fallbacks []Searcher
	strategy  CascadeStrategy
}

// NewCascadeSearcher creates a new multi-provider searcher.
func NewCascadeSearcher(strategy CascadeStrategy, primary Searcher, fallbacks ...Searcher) *CascadeSearcher {
	if strategy == "" {
		strategy = StrategyFailover
	}
	return &CascadeSearcher{
		primary:   primary,
		fallbacks: fallbacks,
		strategy:  strategy,
	}
}

// Name returns the composite name.
func (c *CascadeSearcher) Name() string {
	names := []string{c.primary.Name()}
	for _, f := range c.fallbacks {
		names = append(names, f.Name())
	}
	return fmt.Sprintf("cascade(%s:%s)", c.strategy, strings.Join(names, ","))
}

// Search executes search using either failover or parallel merge strategy.
func (c *CascadeSearcher) Search(ctx context.Context, query string, opts SearchOptions) ([]SearchResult, error) {
	if c.strategy == StrategyParallelMerge {
		return c.searchParallelMerge(ctx, query, opts)
	}
	return c.searchFailover(ctx, query, opts)
}

func (c *CascadeSearcher) searchFailover(ctx context.Context, query string, opts SearchOptions) ([]SearchResult, error) {
	allSearchers := append([]Searcher{c.primary}, c.fallbacks...)
	var lastErr error

	for _, s := range allSearchers {
		if s == nil {
			continue
		}
		res, err := s.Search(ctx, query, opts)
		if err == nil && len(res) > 0 {
			return res, nil
		}
		if err != nil {
			lastErr = err
		}
	}

	if lastErr != nil {
		return nil, fmt.Errorf("all search backends failed, last error: %w", lastErr)
	}
	return nil, nil
}

func (c *CascadeSearcher) searchParallelMerge(ctx context.Context, query string, opts SearchOptions) ([]SearchResult, error) {
	allSearchers := append([]Searcher{c.primary}, c.fallbacks...)
	type providerResult struct {
		results []SearchResult
		err     error
	}

	ch := make(chan providerResult, len(allSearchers))
	var wg sync.WaitGroup

	for _, s := range allSearchers {
		if s == nil {
			continue
		}
		wg.Add(1)
		go func(engine Searcher) {
			defer wg.Done()
			res, err := engine.Search(ctx, query, opts)
			ch <- providerResult{results: res, err: err}
		}(s)
	}

	wg.Wait()
	close(ch)

	seenURLs := make(map[string]bool)
	var merged []SearchResult
	var lastErr error

	for pr := range ch {
		if pr.err != nil {
			lastErr = pr.err
			continue
		}
		for _, item := range pr.results {
			normURL := normalizeURLKey(item.URL)
			if !seenURLs[normURL] {
				seenURLs[normURL] = true
				merged = append(merged, item)
			}
		}
	}

	if len(merged) == 0 && lastErr != nil {
		return nil, fmt.Errorf("parallel search returned no results, error: %w", lastErr)
	}

	maxCount := opts.MaxResults
	if maxCount > 0 && len(merged) > maxCount {
		merged = merged[:maxCount]
	}

	return merged, nil
}

// normalizeURLKey trims protocol, www, and query tracking fragments for deduplication.
func normalizeURLKey(raw string) string {
	raw = strings.TrimSpace(strings.ToLower(raw))
	parsed, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	host := strings.TrimPrefix(parsed.Host, "www.")
	path := strings.TrimRight(parsed.Path, "/")
	return host + path
}
