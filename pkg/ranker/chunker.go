package ranker

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/alexandrmotologa/surfgate/pkg/extractor"
)

var wordRegex = regexp.MustCompile(`[a-zA-Z0-9_\-\.]+`)

// ChunkerOptions configures paragraph segmentation.
type ChunkerOptions struct {
	TargetWordCount int
	MinWordCount    int
	MaxWordCount    int
}

// DefaultChunkerOptions returns standard 200-word window settings.
func DefaultChunkerOptions() ChunkerOptions {
	return ChunkerOptions{
		TargetWordCount: 200,
		MinWordCount:    40,
		MaxWordCount:    280,
	}
}

// Chunker segments documents into semantic paragraph chunks.
type Chunker struct {
	opts ChunkerOptions
}

// NewChunker creates a document chunker.
func NewChunker(opts ChunkerOptions) *Chunker {
	if opts.TargetWordCount <= 0 {
		opts = DefaultChunkerOptions()
	}
	return &Chunker{opts: opts}
}

// ChunkDocument splits a CleanDocument into indexed Chunks.
func (c *Chunker) ChunkDocument(doc *extractor.CleanDocument) []*Chunk {
	if doc == nil || strings.TrimSpace(doc.Markdown) == "" {
		return nil
	}

	paragraphs := strings.Split(doc.Markdown, "\n\n")
	var chunks []*Chunk
	var currentWords []string
	var currentText strings.Builder
	chunkIndex := 1

	flushChunk := func() {
		text := strings.TrimSpace(currentText.String())
		words := len(currentWords)
		if words >= c.opts.MinWordCount || words >= 5 {
			terms, termFreq := Tokenize(text)
			tokens := extractor.EstimateTokens(text)

			chunks = append(chunks, &Chunk{
				ID:          fmt.Sprintf("%s#chunk-%d", doc.CanonicalURL, chunkIndex),
				SourceURL:   doc.CanonicalURL,
				SourceTitle: doc.Title,
				Text:        text,
				WordCount:   words,
				TokenCount:  tokens,
				Terms:       terms,
				TermFreq:    termFreq,
			})
			chunkIndex++
		}
		currentWords = nil
		currentText.Reset()
	}

	for _, p := range paragraphs {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}

		pWords := strings.Fields(p)
		if len(currentWords)+len(pWords) > c.opts.MaxWordCount && len(currentWords) >= c.opts.MinWordCount {
			flushChunk()
		}

		// If a single paragraph is larger than MaxWordCount, split by sentence
		if len(pWords) > c.opts.MaxWordCount {
			sentences := splitSentences(p)
			for _, s := range sentences {
				sWords := strings.Fields(s)
				if len(currentWords)+len(sWords) > c.opts.MaxWordCount && len(currentWords) >= c.opts.MinWordCount {
					flushChunk()
				}
				if currentText.Len() > 0 {
					currentText.WriteString(" ")
				}
				currentText.WriteString(s)
				currentWords = append(currentWords, sWords...)
			}
			continue
		}

		if currentText.Len() > 0 {
			currentText.WriteString("\n\n")
		}
		currentText.WriteString(p)
		currentWords = append(currentWords, pWords...)

		if len(currentWords) >= c.opts.TargetWordCount {
			flushChunk()
		}
	}

	if len(currentWords) > 0 {
		flushChunk()
	}

	return chunks
}

func splitSentences(text string) []string {
	var sentences []string
	var current strings.Builder

	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		current.WriteRune(r)
		if (r == '.' || r == '!' || r == '?') && i+1 < len(runes) && unicode.IsSpace(runes[i+1]) {
			sentences = append(sentences, strings.TrimSpace(current.String()))
			current.Reset()
		}
	}
	if current.Len() > 0 {
		sentences = append(sentences, strings.TrimSpace(current.String()))
	}
	return sentences
}

// Tokenize converts text to lowercase normalized tokens and frequency map.
func Tokenize(text string) ([]string, map[string]int) {
	rawTokens := wordRegex.FindAllString(strings.ToLower(text), -1)
	freq := make(map[string]int)
	var tokens []string

	for _, t := range rawTokens {
		t = strings.Trim(t, ".-_")
		if len(t) < 2 {
			continue
		}
		tokens = append(tokens, t)
		freq[t]++
	}
	return tokens, freq
}
