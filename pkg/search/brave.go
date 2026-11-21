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

// BraveSearcher implements search via the Brave Search API.
type BraveSearcher struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

// NewBraveSearcher creates a new Brave Search API client.
func NewBraveSearcher(apiKey string, client *http.Client) *BraveSearcher {
	if client == nil {
		client = &http.Client{
			Timeout: 4 * time.Second,
		}
	}
	return &BraveSearcher{
		apiKey:     apiKey,
		baseURL:    "https://api.search.brave.com/res/v1/web/search",
		httpClient: client,
	}
}

// Name returns the searcher identifier.
func (b *BraveSearcher) Name() string {
	return "brave"
}

type braveAPIResponse struct {
	Web struct {
		Results []struct {
			Title       string `json:"title"`
			URL         string `json:"url"`
			Description string `json:"description"`
			PageAge     string `json:"page_age,omitempty"`
		} `json:"results"`
	} `json:"web"`
}

// Search executes a query against Brave Search API.
func (b *BraveSearcher) Search(ctx context.Context, query string, opts SearchOptions) ([]SearchResult, error) {
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("empty search query")
	}
	if b.apiKey == "" {
		return nil, fmt.Errorf("brave search api key is required")
	}

	searchURL, err := url.Parse(b.baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid brave base url: %w", err)
	}

	count := opts.MaxResults
	if count <= 0 {
		count = 5
	}
	if count > 20 {
		count = 20
	}

	params := url.Values{}
	params.Set("q", query)
	params.Set("count", fmt.Sprintf("%d", count))
	if opts.Language != "" {
		params.Set("search_lang", opts.Language)
	}
	if opts.SafeSearch == 0 {
		params.Set("safesearch", "off")
	} else {
		params.Set("safesearch", "moderate")
	}
	searchURL.RawQuery = params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, searchURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create brave request: %w", err)
	}
	req.Header.Set("X-Subscription-Token", b.apiKey)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "surfgate/1.0 (+https://github.com/alexandrmotologa/surfgate)")

	resp, err := b.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("brave search request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodySnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("brave search returned status %d: %s", resp.StatusCode, string(bodySnippet))
	}

	var br braveAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&br); err != nil {
		return nil, fmt.Errorf("failed to decode brave response: %w", err)
	}

	var results []SearchResult
	for _, item := range br.Web.Results {
		if strings.TrimSpace(item.URL) == "" {
			continue
		}
		results = append(results, SearchResult{
			Title:         strings.TrimSpace(item.Title),
			URL:           strings.TrimSpace(item.URL),
			Snippet:       strings.TrimSpace(item.Description),
			Source:        "brave",
			PublishedDate: item.PageAge,
		})
		if len(results) >= count {
			break
		}
	}

	return results, nil
}
