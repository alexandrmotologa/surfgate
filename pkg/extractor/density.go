package extractor

import (
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

// Blacklisted tag names that never contain substantive article content.
var blacklistedTags = map[string]bool{
	"script":   true,
	"style":    true,
	"noscript": true,
	"iframe":   true,
	"svg":      true,
	"canvas":   true,
	"form":     true,
	"input":    true,
	"button":   true,
	"select":   true,
	"textarea": true,
	"nav":      true,
	"header":   true,
	"footer":   true,
	"aside":    true,
	"dialog":   true,
}

// Boilerplate class or ID substrings indicating ads, cookies, or nav chrome.
var boilerplateIndicators = []string{
	"cookie", "banner", "sidebar", "ad-", "ads-", "advertisement",
	"popup", "modal", "newsletter", "social-share", "breadcrumb",
	"disclaimer", "widget", "comment", "promo", "sponsor", "share-bar",
}

// NodeMetrics tracks text density and link ratios for DOM subtree scoring.
type NodeMetrics struct {
	TextLength  int
	TagLength   int
	WordCount   int
	LinkCount   int
	IsBoiler    bool
	Density     float64
	CTR         float64
}

// CalculateNodeMetrics computes CTR and Content Density for an HTML node.
func CalculateNodeMetrics(n *html.Node) NodeMetrics {
	var m NodeMetrics

	if n == nil {
		return m
	}

	if IsBlacklisted(n) {
		m.IsBoiler = true
	}

	var compute func(*html.Node)
	compute = func(curr *html.Node) {
		if curr.Type == html.TextNode {
			txt := curr.Data
			m.TextLength += len(txt)
			m.WordCount += countWords(txt)
		} else if curr.Type == html.ElementNode {
			m.TagLength += len(curr.Data) + 2
			for _, a := range curr.Attr {
				m.TagLength += len(a.Key) + len(a.Val) + 3
			}
			if curr.Data == "a" {
				m.LinkCount++
			}
			if !m.IsBoiler && isElementBoilerplate(curr) {
				m.IsBoiler = true
			}
		}

		for c := curr.FirstChild; c != nil; c = c.NextSibling {
			compute(c)
		}
	}

	compute(n)

	totalLength := m.TextLength + m.TagLength
	if totalLength > 0 {
		m.CTR = float64(m.TextLength) / float64(totalLength)
	}

	// Density = (Words / (Links + 1)) * (1.0 - lambda * isBoiler)
	lambdaBoiler := 0.85
	boilerMultiplier := 1.0
	if m.IsBoiler {
		boilerMultiplier = 1.0 - lambdaBoiler
	}

	m.Density = (float64(m.WordCount) / float64(m.LinkCount+1)) * boilerMultiplier
	return m
}

// IsBlacklisted returns true if the tag or attributes indicate pure boilerplate.
func IsBlacklisted(n *html.Node) bool {
	if n == nil {
		return false
	}
	if n.Type == html.CommentNode {
		return true
	}
	if n.Type == html.ElementNode {
		if blacklistedTags[strings.ToLower(n.Data)] {
			return true
		}
		return isElementBoilerplate(n)
	}
	return false
}

func isElementBoilerplate(n *html.Node) bool {
	for _, a := range n.Attr {
		key := strings.ToLower(a.Key)
		if key == "class" || key == "id" || key == "role" {
			val := strings.ToLower(a.Val)
			if key == "role" && (val == "navigation" || val == "banner" || val == "complementary") {
				return true
			}
			for _, pattern := range boilerplateIndicators {
				if strings.Contains(val, pattern) {
					return true
				}
			}
		}
	}
	return false
}

func countWords(s string) int {
	words := 0
	inWord := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			inWord = false
		} else if !inWord {
			inWord = true
			words++
		}
	}
	return words
}
