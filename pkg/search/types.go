package search

import (
	"context"
	"time"
)

// SearchResult represents a single grounded search result item.
type SearchResult struct {
	Title         string  `json:"title"`
	URL           string  `json:"url"`
	Snippet       string  `json:"snippet"`
	Source        string  `json:"source"`
	Score         float64 `json:"score,omitempty"`
	PublishedDate string  `json:"published_date,omitempty"`
}

// SearchOptions holds parameters controlling the search query execution.
type SearchOptions struct {
	MaxResults int           `json:"max_results"`
	Timeout    time.Duration `json:"timeout"`
	Language   string        `json:"language,omitempty"`
	Category   string        `json:"category,omitempty"`
	SafeSearch int           `json:"safe_search,omitempty"`
}

// DefaultSearchOptions returns sensible default options.
func DefaultSearchOptions() SearchOptions {
	return SearchOptions{
		MaxResults: 5,
		Timeout:    3 * time.Second,
		Language:   "en",
		Category:   "general",
		SafeSearch: 1,
	}
}

// Searcher is the core interface implemented by all search backends.
type Searcher interface {
	Name() string
	Search(ctx context.Context, query string, opts SearchOptions) ([]SearchResult, error)
}
