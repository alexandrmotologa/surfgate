package ranker

import (
	"fmt"
	"strings"
)

// CitationFormat defines the prompt grounding presentation syntax.
type CitationFormat string

const (
	FormatFootnote CitationFormat = "footnote"
	FormatXML      CitationFormat = "xml"
	FormatInline   CitationFormat = "inline"
)

// CitationEngine selects top snippets within a token budget and generates prompt injections.
type CitationEngine struct {
	maxTokens   int
	maxSnippets int
	format      CitationFormat
}

// NewCitationEngine constructs a citation engine with specified budget limits.
func NewCitationEngine(maxTokens, maxSnippets int) *CitationEngine {
	if maxTokens <= 0 {
		maxTokens = 1500
	}
	if maxSnippets <= 0 {
		maxSnippets = 5
	}
	return &CitationEngine{
		maxTokens:   maxTokens,
		maxSnippets: maxSnippets,
		format:      FormatFootnote,
	}
}

// SetFormat configures the default citation output style.
func (e *CitationEngine) SetFormat(f CitationFormat) {
	if f != "" {
		e.format = f
	}
}

// Assemble builds the GroundedContext containing citations and prompt injection block.
func (e *CitationEngine) Assemble(query string, scoredChunks []ScoredChunk) *GroundedContext {
	return e.AssembleWithBudget(query, scoredChunks, e.maxTokens, e.format)
}

// AssembleWithBudget packs snippets adapting dynamically to a custom token ceiling.
func (e *CitationEngine) AssembleWithBudget(query string, scoredChunks []ScoredChunk, tokenBudget int, format CitationFormat) *GroundedContext {
	if tokenBudget <= 0 {
		tokenBudget = e.maxTokens
	}
	if format == "" {
		format = e.format
	}

	var selected []ScoredChunk
	totalTokens := 0

	urlToIndex := make(map[string]int)
	var citations []Citation
	citationCounter := 1

	for _, sc := range scoredChunks {
		if len(selected) >= e.maxSnippets {
			break
		}
		if totalTokens+sc.Chunk.TokenCount > tokenBudget && len(selected) > 0 {
			continue
		}

		// Determine citation index
		idx, exists := urlToIndex[sc.Chunk.SourceURL]
		if !exists {
			idx = citationCounter
			urlToIndex[sc.Chunk.SourceURL] = idx
			citationCounter++

			// Create citation metadata
			snippet := sc.Chunk.Text
			if len(snippet) > 200 {
				snippet = snippet[:197] + "..."
			}

			anchor := fmt.Sprintf("[^%d]", idx)
			if format == FormatXML {
				anchor = fmt.Sprintf("<citation id=\"%d\"/>", idx)
			} else if format == FormatInline {
				anchor = fmt.Sprintf("[%s]", sc.Chunk.SourceTitle)
			}

			citations = append(citations, Citation{
				Index:   idx,
				Anchor:  anchor,
				Title:   sc.Chunk.SourceTitle,
				URL:     sc.Chunk.SourceURL,
				Snippet: snippet,
			})
		}

		sc.CitationIndex = idx
		selected = append(selected, sc)
		totalTokens += sc.Chunk.TokenCount
	}

	prompt := e.buildPromptInjection(query, selected, format)

	return &GroundedContext{
		Query:           query,
		RankedChunks:    selected,
		TotalTokens:     totalTokens,
		PromptInjection: prompt,
		CitationsList:   citations,
	}
}

func (e *CitationEngine) buildPromptInjection(query string, chunks []ScoredChunk, format CitationFormat) string {
	if len(chunks) == 0 {
		return ""
	}

	var sb strings.Builder

	switch format {
	case FormatXML:
		sb.WriteString("<grounding_context>\n")
		sb.WriteString(fmt.Sprintf("  <query>%s</query>\n", query))
		sb.WriteString("  <instructions>\n")
		sb.WriteString("    1. Base all claims strictly on the sources provided in this context.\n")
		sb.WriteString("    2. Cite factual claims using <citation id=\"N\"/> markers.\n")
		sb.WriteString("    3. If evidence is missing, state that clearly.\n")
		sb.WriteString("  </instructions>\n")
		sb.WriteString("  <sources>\n")
		for _, sc := range chunks {
			sb.WriteString(fmt.Sprintf("    <source id=\"%d\" url=\"%s\" title=\"%s\">\n", sc.CitationIndex, sc.Chunk.SourceURL, sc.Chunk.SourceTitle))
			sb.WriteString(fmt.Sprintf("      <content>%s</content>\n", strings.TrimSpace(sc.Chunk.Text)))
			sb.WriteString("    </source>\n")
		}
		sb.WriteString("  </sources>\n")
		sb.WriteString("</grounding_context>\n")

	case FormatInline:
		sb.WriteString("[VERIFIED WEB SEARCH GROUNDING]\n")
		sb.WriteString(fmt.Sprintf("Query: %s\n\n", query))
		sb.WriteString("Instructions: Cite all factual claims with inline markdown links [Source Title](URL).\n\n")
		sb.WriteString("REFERENCES:\n")
		for _, sc := range chunks {
			sb.WriteString(fmt.Sprintf("- [%s](%s): \"%s\"\n\n", sc.Chunk.SourceTitle, sc.Chunk.SourceURL, strings.TrimSpace(sc.Chunk.Text)))
		}

	default: // Footnote mode
		sb.WriteString("[VERIFIED WEB SEARCH GROUNDING]\n")
		sb.WriteString(fmt.Sprintf("Query: %s\n\n", query))
		sb.WriteString("Grounding instructions:\n")
		sb.WriteString("1. Base factual claims strictly on the reference excerpts provided below.\n")
		sb.WriteString("2. Cite every factual assertion using footnote markers [^1], [^2] corresponding to the reference index.\n")
		sb.WriteString("3. If the excerpts do not contain sufficient evidence, state clearly that information is unavailable.\n\n")
		sb.WriteString("---\nREFERENCES:\n\n")
		for _, sc := range chunks {
			sb.WriteString(fmt.Sprintf("[^%d] Title: %s\nURL: %s\nExcerpt:\n\"%s\"\n\n",
				sc.CitationIndex,
				sc.Chunk.SourceTitle,
				sc.Chunk.SourceURL,
				strings.TrimSpace(sc.Chunk.Text),
			))
		}
		sb.WriteString("---\n")
	}

	return sb.String()
}
