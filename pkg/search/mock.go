package search

import (
	"context"
	"strings"
)

// MockSearcher returns canned search results for testing and verification.
type MockSearcher struct {
	Results []SearchResult
	Err     error
}

// NewMockSearcher creates a new mock searcher.
func NewMockSearcher(results []SearchResult) *MockSearcher {
	return &MockSearcher{
		Results: results,
	}
}

// Name returns the searcher identifier.
func (m *MockSearcher) Name() string {
	return "mock"
}

// Search returns pre-configured mock results.
func (m *MockSearcher) Search(ctx context.Context, query string, opts SearchOptions) ([]SearchResult, error) {
	if m.Err != nil {
		return nil, m.Err
	}

	maxCount := opts.MaxResults
	if maxCount <= 0 {
		maxCount = 5
	}

	var filtered []SearchResult
	lowerQuery := strings.ToLower(query)

	for _, r := range m.Results {
		if strings.Contains(strings.ToLower(r.Title), lowerQuery) ||
			strings.Contains(strings.ToLower(r.Snippet), lowerQuery) ||
			query == "*" || len(filtered) < maxCount {
			filtered = append(filtered, r)
		}
		if len(filtered) >= maxCount {
			break
		}
	}

	if len(filtered) == 0 && len(m.Results) > 0 {
		end := len(m.Results)
		if end > maxCount {
			end = maxCount
		}
		filtered = append(filtered, m.Results[:end]...)
	}

	return filtered, nil
}
