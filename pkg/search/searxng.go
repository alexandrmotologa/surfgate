package search

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SearXNGSearcher implements search via a SearXNG instance.
type SearXNGSearcher struct {
	baseURL    string
	httpClient *http.Client
}

// NewSearXNGSearcher creates a new SearXNG search client.
func NewSearXNGSearcher(baseURL string, client *http.Client) *SearXNGSearcher {
	if client == nil {
		client = &http.Client{
			Timeout: 4 * time.Second,
		}
	}
	cleanURL := strings.TrimRight(baseURL, "/")
	return &SearXNGSearcher{
		baseURL:    cleanURL,
		httpClient: client,
	}
}

// Name returns the searcher identifier.
func (s *SearXNGSearcher) Name() string {
	return "searxng"
}

type searxngResponse struct {
	Query           string `json:"query"`
	NumberOfResults int    `json:"number_of_results"`
	Results         []struct {
		Title         string `json:"title"`
		URL           string `json:"url"`
		Content       string `json:"content"`
		Engine        string `json:"engine"`
		PublishedDate string `json:"publishedDate"`
		Score         float64 `json:"score"`
	} `json:"results"`
}

// Search queries SearXNG and transforms results into normalized SearchResults.
func (s *SearXNGSearcher) Search(ctx context.Context, query string, opts SearchOptions) ([]SearchResult, error) {
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("empty search query")
	}

	searchURL, err := url.Parse(s.baseURL + "/search")
	if err != nil {
		return nil, fmt.Errorf("invalid searxng base url: %w", err)
	}

	params := url.Values{}
	params.Set("q", query)
	params.Set("format", "json")
	if opts.Language != "" {
		params.Set("language", opts.Language)
	}
	if opts.Category != "" {
		params.Set("categories", opts.Category)
	}
	if opts.SafeSearch >= 0 {
		params.Set("safesearch", fmt.Sprintf("%d", opts.SafeSearch))
	}
	searchURL.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, searchURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create searxng request: %w", err)
	}
	req.Header.Set("User-Agent", "surfgate/1.0 (+https://github.com/alexandrmotologa/surfgate)")
	req.Header.Set("Accept", "application/json")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("searxng request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodySnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("searxng returned status %d: %s", resp.StatusCode, string(bodySnippet))
	}

	var sr searxngResponse
	if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
		return nil, fmt.Errorf("failed to decode searxng response: %w", err)
	}

	maxCount := opts.MaxResults
	if maxCount <= 0 {
		maxCount = 5
	}

	var results []SearchResult
	for _, item := range sr.Results {
		if strings.TrimSpace(item.URL) == "" {
			continue
		}
		results = append(results, SearchResult{
			Title:         strings.TrimSpace(item.Title),
			URL:           strings.TrimSpace(item.URL),
			Snippet:       strings.TrimSpace(item.Content),
			Source:        "searxng:" + item.Engine,
			Score:         item.Score,
			PublishedDate: item.PublishedDate,
		})
		if len(results) >= maxCount {
			break
		}
	}

	return results, nil
}
