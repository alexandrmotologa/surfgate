package extractor

import (
	"bytes"
	"fmt"
	"strings"

	"golang.org/x/net/html"
)

// DOMParser parses HTML documents and locates substantive content containers.
type DOMParser struct{}

// NewDOMParser creates a new DOM parser instance.
func NewDOMParser() *DOMParser {
	return &DOMParser{}
}

// ExtractedContent represents the isolated article body and metadata.
type ExtractedContent struct {
	Title       string
	RootNode    *html.Node
	WordCount   int
	RawHTMLSize int
}

// Parse locates the primary content container and strips boilerplate.
func (p *DOMParser) Parse(htmlBytes []byte) (*ExtractedContent, error) {
	if len(htmlBytes) == 0 {
		return nil, fmt.Errorf("empty html payload")
	}

	doc, err := html.Parse(bytes.NewReader(htmlBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to parse html: %w", err)
	}

	title := extractTitle(doc)

	// Step 1: Strip out all blacklisted tags across the entire document
	pruneBlacklisted(doc)

	// Step 2: Find best content container node
	bestNode := findBestContentNode(doc)
	if bestNode == nil {
		bestNode = doc
	}

	// Compute word count of the extracted subtree
	metrics := CalculateNodeMetrics(bestNode)

	return &ExtractedContent{
		Title:       title,
		RootNode:    bestNode,
		WordCount:   metrics.WordCount,
		RawHTMLSize: len(htmlBytes),
	}, nil
}

// pruneBlacklisted removes blacklisted nodes from the tree in-place.
func pruneBlacklisted(n *html.Node) {
	if n == nil {
		return
	}

	var next *html.Node
	for c := n.FirstChild; c != nil; c = next {
		next = c.NextSibling
		if IsBlacklisted(c) {
			n.RemoveChild(c)
		} else {
			pruneBlacklisted(c)
		}
	}
}

// findBestContentNode locates the node with the highest content density.
func findBestContentNode(doc *html.Node) *html.Node {
	// 1. Try explicit semantic content wrappers first
	var semanticCandidates []*html.Node
	var findSemantics func(*html.Node)
	findSemantics = func(n *html.Node) {
		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			if tag == "article" || tag == "main" {
				semanticCandidates = append(semanticCandidates, n)
			} else {
				classVal := strings.ToLower(getAttr(n, "class"))
				idVal := strings.ToLower(getAttr(n, "id"))
				if strings.Contains(classVal, "article") || strings.Contains(classVal, "post-content") ||
					strings.Contains(classVal, "entry-content") || strings.Contains(classVal, "markdown-body") ||
					strings.Contains(idVal, "content") || strings.Contains(idVal, "article") {
					semanticCandidates = append(semanticCandidates, n)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			findSemantics(c)
		}
	}
	findSemantics(doc)

	if len(semanticCandidates) > 0 {
		var best *html.Node
		var bestScore float64
		for _, node := range semanticCandidates {
			m := CalculateNodeMetrics(node)
			score := m.Density * float64(m.WordCount)
			if score > bestScore && m.WordCount >= 30 {
				bestScore = score
				best = node
			}
		}
		if best != nil {
			return best
		}
	}

	// 2. Fall back to density scoring candidate block nodes (div, section, body)
	var bestBlock *html.Node
	var maxScore float64

	var evaluate func(*html.Node)
	evaluate = func(n *html.Node) {
		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			if tag == "div" || tag == "section" || tag == "body" {
				m := CalculateNodeMetrics(n)
				// Weight density by word volume
				score := m.Density * float64(m.WordCount)
				if score > maxScore && m.WordCount >= 30 {
					maxScore = score
					bestBlock = n
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			evaluate(c)
		}
	}
	evaluate(doc)

	if bestBlock != nil {
		return bestBlock
	}

	// If no block had >= 30 words, return body or root
	body := findChildTag(doc, "body")
	if body != nil {
		return body
	}
	return doc
}

// extractTitle finds the title from <title>, OpenGraph, or Twitter tags.
func extractTitle(doc *html.Node) string {
	var title string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if title != "" {
			return
		}
		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			if tag == "title" {
				title = strings.TrimSpace(extractNodeText(n))
				return
			}
			if tag == "meta" {
				property := strings.ToLower(getAttr(n, "property"))
				name := strings.ToLower(getAttr(n, "name"))
				content := strings.TrimSpace(getAttr(n, "content"))
				if (property == "og:title" || name == "twitter:title") && content != "" {
					title = content
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	// Clean pipe or dash suffixes (e.g., "Page Title - Some Website" -> "Page Title")
	if title != "" {
		for _, sep := range []string{" | ", " - ", " – ", " — "} {
			if idx := strings.Index(title, sep); idx > 0 {
				title = strings.TrimSpace(title[:idx])
				break
			}
		}
	}
	return title
}
