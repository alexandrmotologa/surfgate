package extractor

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var multipleNewlinesRegex = regexp.MustCompile(`\n{3,}`)

// MarkdownConverter converts an HTML subtree into formatted Markdown.
type MarkdownConverter struct {
	baseURL *url.URL
}

// NewMarkdownConverter creates a converter with an optional base URL for resolving relative links.
func NewMarkdownConverter(rawBaseURL string) *MarkdownConverter {
	var parsed *url.URL
	if rawBaseURL != "" {
		parsed, _ = url.Parse(rawBaseURL)
	}
	return &MarkdownConverter{baseURL: parsed}
}

// Convert converts the DOM node to Markdown text.
func (c *MarkdownConverter) Convert(node *html.Node) string {
	if node == nil {
		return ""
	}

	var sb strings.Builder
	c.renderNode(&sb, node, false)

	result := sb.String()
	// Clean line trailing whitespace and normalize repeated newlines
	var lines []string
	for _, l := range strings.Split(result, "\n") {
		lines = append(lines, strings.TrimRight(l, " \t\r"))
	}
	result = strings.Join(lines, "\n")
	result = multipleNewlinesRegex.ReplaceAllString(result, "\n\n")
	return strings.TrimSpace(result)
}

func (c *MarkdownConverter) renderNode(sb *strings.Builder, n *html.Node, insidePre bool) {
	if n == nil {
		return
	}

	switch n.Type {
	case html.TextNode:
		text := n.Data
		if insidePre {
			sb.WriteString(text)
		} else {
			// Collapse redundant spaces/tabs/newlines in text nodes
			clean := collapseWhitespace(text)
			sb.WriteString(clean)
		}

	case html.ElementNode:
		tag := strings.ToLower(n.Data)
		switch tag {
		case "h1":
			sb.WriteString("\n\n# ")
			c.renderChildren(sb, n, insidePre)
			sb.WriteString("\n\n")
		case "h2":
			sb.WriteString("\n\n## ")
			c.renderChildren(sb, n, insidePre)
			sb.WriteString("\n\n")
		case "h3":
			sb.WriteString("\n\n### ")
			c.renderChildren(sb, n, insidePre)
			sb.WriteString("\n\n")
		case "h4", "h5", "h6":
			sb.WriteString("\n\n#### ")
			c.renderChildren(sb, n, insidePre)
			sb.WriteString("\n\n")
		case "p":
			sb.WriteString("\n\n")
			c.renderChildren(sb, n, insidePre)
			sb.WriteString("\n\n")
		case "blockquote":
			var bq strings.Builder
			c.renderChildren(&bq, n, insidePre)
			lines := strings.Split(strings.TrimSpace(bq.String()), "\n")
			sb.WriteString("\n\n")
			for _, line := range lines {
				sb.WriteString("> " + line + "\n")
			}
			sb.WriteString("\n")
		case "pre":
			lang := ""
			codeChild := findChildTag(n, "code")
			if codeChild != nil {
				classVal := getAttr(codeChild, "class")
				if strings.HasPrefix(classVal, "language-") {
					lang = strings.TrimPrefix(classVal, "language-")
				}
			}
			sb.WriteString("\n\n```" + lang + "\n")
			c.renderChildren(sb, n, true)
			sb.WriteString("\n```\n\n")
		case "code":
			if insidePre {
				c.renderChildren(sb, n, true)
			} else {
				sb.WriteString("`")
				c.renderChildren(sb, n, false)
				sb.WriteString("`")
			}
		case "strong", "b":
			sb.WriteString("**")
			c.renderChildren(sb, n, insidePre)
			sb.WriteString("**")
		case "em", "i":
			sb.WriteString("*")
			c.renderChildren(sb, n, insidePre)
			sb.WriteString("*")
		case "a":
			href := strings.TrimSpace(getAttr(n, "href"))
			resolved := c.resolveURL(href)
			resolved = CleanTrackingParams(resolved)

			var linkText strings.Builder
			c.renderChildren(&linkText, n, insidePre)
			text := strings.TrimSpace(linkText.String())

			if resolved != "" && text != "" && !strings.HasPrefix(resolved, "javascript:") {
				sb.WriteString(fmt.Sprintf("[%s](%s)", text, resolved))
			} else {
				sb.WriteString(text)
			}
		case "ul":
			sb.WriteString("\n\n")
			c.renderList(sb, n, false)
			sb.WriteString("\n\n")
		case "ol":
			sb.WriteString("\n\n")
			c.renderList(sb, n, true)
			sb.WriteString("\n\n")
		case "table":
			sb.WriteString("\n\n")
			c.renderTable(sb, n)
			sb.WriteString("\n\n")
		case "br":
			sb.WriteString("\n")
		case "hr":
			sb.WriteString("\n\n---\n\n")
		default:
			c.renderChildren(sb, n, insidePre)
		}
	default:
		c.renderChildren(sb, n, insidePre)
	}
}

func (c *MarkdownConverter) renderChildren(sb *strings.Builder, n *html.Node, insidePre bool) {
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		c.renderNode(sb, child, insidePre)
	}
}

func (c *MarkdownConverter) renderList(sb *strings.Builder, listNode *html.Node, ordered bool) {
	index := 1
	for item := listNode.FirstChild; item != nil; item = item.NextSibling {
		if item.Type == html.ElementNode && strings.ToLower(item.Data) == "li" {
			prefix := "- "
			if ordered {
				prefix = fmt.Sprintf("%d. ", index)
				index++
			}
			var itemText strings.Builder
			c.renderChildren(&itemText, item, false)
			cleanText := strings.TrimSpace(itemText.String())
			if cleanText != "" {
				sb.WriteString(prefix + cleanText + "\n")
			}
		}
	}
}

func (c *MarkdownConverter) renderTable(sb *strings.Builder, tableNode *html.Node) {
	var rows [][]string

	var collectRows func(*html.Node)
	collectRows = func(n *html.Node) {
		if n.Type == html.ElementNode && strings.ToLower(n.Data) == "tr" {
			var cells []string
			for cell := n.FirstChild; cell != nil; cell = cell.NextSibling {
				if cell.Type == html.ElementNode {
					tag := strings.ToLower(cell.Data)
					if tag == "th" || tag == "td" {
						var cellText strings.Builder
						c.renderChildren(&cellText, cell, false)
						val := strings.TrimSpace(cellText.String())
						val = strings.ReplaceAll(val, "|", "\\|")
						val = strings.ReplaceAll(val, "\n", " ")
						cells = append(cells, val)
					}
				}
			}
			if len(cells) > 0 {
				rows = append(rows, cells)
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			collectRows(child)
		}
	}
	collectRows(tableNode)

	if len(rows) == 0 {
		return
	}

	maxCols := 0
	for _, r := range rows {
		if len(r) > maxCols {
			maxCols = len(r)
		}
	}

	for i, r := range rows {
		for len(r) < maxCols {
			r = append(r, "")
		}
		sb.WriteString("| " + strings.Join(r, " | ") + " |\n")
		// Render header separator after first row
		if i == 0 {
			var seps []string
			for col := 0; col < maxCols; col++ {
				seps = append(seps, "---")
			}
			sb.WriteString("| " + strings.Join(seps, " | ") + " |\n")
		}
	}
}

func (c *MarkdownConverter) resolveURL(href string) string {
	if href == "" || c.baseURL == nil {
		return href
	}
	parsed, err := url.Parse(href)
	if err != nil {
		return href
	}
	return c.baseURL.ResolveReference(parsed).String()
}

func collapseWhitespace(s string) string {
	var sb strings.Builder
	inSpace := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if !inSpace {
				sb.WriteRune(' ')
				inSpace = true
			}
		} else {
			sb.WriteRune(r)
			inSpace = false
		}
	}
	return sb.String()
}

// EstimateTokens calculates approximate token counts for standard LLM tokenizers (roughly 1 token per 4 chars or 0.75 words).
func EstimateTokens(text string) int {
	if text == "" {
		return 0
	}
	// Blend character-based and word-based estimation
	charTokens := len(text) / 4
	wordTokens := int(float64(countWords(text)) * 1.33)
	if charTokens > wordTokens {
		return charTokens
	}
	return wordTokens
}
