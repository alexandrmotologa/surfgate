package search

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// DuckDuckGoSearcher implements search scraping DuckDuckGo Lite.
type DuckDuckGoSearcher struct {
	baseURL    string
	httpClient *http.Client
}

// NewDuckDuckGoSearcher creates a new DuckDuckGo Lite search client.
func NewDuckDuckGoSearcher(client *http.Client) *DuckDuckGoSearcher {
	if client == nil {
		client = &http.Client{
			Timeout: 5 * time.Second,
		}
	}
	return &DuckDuckGoSearcher{
		baseURL:    "https://lite.duckduckgo.com/lite/",
		httpClient: client,
	}
}

// Name returns the searcher identifier.
func (d *DuckDuckGoSearcher) Name() string {
	return "duckduckgo"
}

// Search executes a query against DuckDuckGo Lite and parses result items.
func (d *DuckDuckGoSearcher) Search(ctx context.Context, query string, opts SearchOptions) ([]SearchResult, error) {
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("empty search query")
	}

	form := url.Values{}
	form.Set("q", query)
	if opts.Language != "" {
		form.Set("kl", opts.Language)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.baseURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to create duckduckgo request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("duckduckgo request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodySnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("duckduckgo returned status %d: %s", resp.StatusCode, string(bodySnippet))
	}

	doc, err := html.Parse(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to parse duckduckgo html: %w", err)
	}

	return d.parseLiteHTML(doc, opts.MaxResults)
}

// parseLiteHTML extracts search items from DuckDuckGo Lite's table layout.
func (d *DuckDuckGoSearcher) parseLiteHTML(root *html.Node, maxResults int) ([]SearchResult, error) {
	if maxResults <= 0 {
		maxResults = 5
	}

	var results []SearchResult
	var currentResult *SearchResult

	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			classVal := getAttr(n, "class")

			// Check for result link (either <a> with class result-link or <td> with class result-link)
			if strings.Contains(classVal, "result-link") {
				var linkNode *html.Node
				if n.Data == "a" {
					linkNode = n
				} else {
					linkNode = findChildTag(n, "a")
				}

				if linkNode != nil {
					href := getAttr(linkNode, "href")
					cleanedURL := unwrapDDGURL(href)
					title := strings.TrimSpace(extractNodeText(linkNode))

					if cleanedURL != "" && title != "" {
						if currentResult != nil && currentResult.URL != "" {
							results = append(results, *currentResult)
							if len(results) >= maxResults {
								return
							}
						}
						currentResult = &SearchResult{
							Title:  title,
							URL:    cleanedURL,
							Source: "duckduckgo",
						}
					}
				}
			} else if strings.Contains(classVal, "result-snippet") {
				if currentResult != nil {
					snippet := strings.TrimSpace(extractNodeText(n))
					currentResult.Snippet = snippet
				}
			}
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
			if len(results) >= maxResults {
				return
			}
		}
	}

	walk(root)

	if currentResult != nil && currentResult.URL != "" && len(results) < maxResults {
		results = append(results, *currentResult)
	}

	return results, nil
}

// unwrapDDGURL resolves DDG click-tracker redirects to canonical target URLs.
func unwrapDDGURL(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}

	if strings.HasPrefix(rawURL, "//") {
		rawURL = "https:" + rawURL
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}

	if strings.Contains(parsed.Host, "duckduckgo.com") && parsed.Path == "/l/" {
		uddg := parsed.Query().Get("uddg")
		if uddg != "" {
			decoded, err := url.QueryUnescape(uddg)
			if err == nil && decoded != "" {
				return decoded
			}
			return uddg
		}
	}

	return rawURL
}

func getAttr(n *html.Node, attrKey string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, attrKey) {
			return a.Val
		}
	}
	return ""
}

func findChildTag(n *html.Node, tag string) *html.Node {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && c.Data == tag {
			return c
		}
		if found := findChildTag(c, tag); found != nil {
			return found
		}
	}
	return nil
}

func extractNodeText(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var sb strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		sb.WriteString(extractNodeText(c))
	}
	return sb.String()
}
