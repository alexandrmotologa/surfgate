package extractor

import (
	"strings"

	"golang.org/x/net/html"
)

// getAttr returns the value of the named attribute from the node, case-insensitively.
func getAttr(n *html.Node, attrKey string) string {
	if n == nil {
		return ""
	}
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, attrKey) {
			return a.Val
		}
	}
	return ""
}

// findChildTag returns the first direct or nested child matching the specified tag.
func findChildTag(n *html.Node, tag string) *html.Node {
	if n == nil {
		return nil
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && strings.EqualFold(c.Data, tag) {
			return c
		}
		if found := findChildTag(c, tag); found != nil {
			return found
		}
	}
	return nil
}

// extractNodeText extracts all concatenated text from the node and its subtree.
func extractNodeText(n *html.Node) string {
	if n == nil {
		return ""
	}
	if n.Type == html.TextNode {
		return n.Data
	}
	var sb strings.Builder
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		sb.WriteString(extractNodeText(c))
	}
	return sb.String()
}
