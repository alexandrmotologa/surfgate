package ranker

import (
	"strings"
	"testing"

	"github.com/alexandrmotologa/surfgate/pkg/extractor"
)

func TestChunker(t *testing.T) {
	doc := &extractor.CleanDocument{
		CanonicalURL: "https://example.com/test",
		Title:        "Test Article",
		Markdown: `Paragraph one contains some initial introductory information about engineering systems and reverse proxy architectures.

Paragraph two discusses memory footprint and internal processing latency in pure Go applications without headless browser overhead.

Paragraph three elaborates on BM25 term weighting algorithms and citation anchoring for retrieval augmented generation.`,
	}

	chunker := NewChunker(ChunkerOptions{
		TargetWordCount: 20,
		MinWordCount:    5,
		MaxWordCount:    50,
	})

	chunks := chunker.ChunkDocument(doc)
	if len(chunks) == 0 {
		t.Fatalf("expected non-empty chunks")
	}

	for _, c := range chunks {
		if c.SourceURL != "https://example.com/test" {
			t.Errorf("expected source URL preserved")
		}
		if len(c.Terms) == 0 {
			t.Errorf("expected tokenized terms in chunk")
		}
	}
}

func TestBM25AndCitations(t *testing.T) {
	chunk1 := &Chunk{
		ID:          "chunk-1",
		SourceURL:   "https://golang.org",
		SourceTitle: "Go Language",
		Text:        "Go provides efficient concurrency primitives like goroutines and channels for high-throughput networking.",
		WordCount:   12,
		TokenCount:  15,
	}
	chunk1.Terms, chunk1.TermFreq = Tokenize(chunk1.Text)

	chunk2 := &Chunk{
		ID:          "chunk-2",
		SourceURL:   "https://python.org",
		SourceTitle: "Python Language",
		Text:        "Python is an interpreted scripting language widely used for machine learning and data analysis.",
		WordCount:   14,
		TokenCount:  18,
	}
	chunk2.Terms, chunk2.TermFreq = Tokenize(chunk2.Text)

	ranker := NewBM25Ranker()
	ranked := ranker.Rank("goroutines concurrency networking", []*Chunk{chunk1, chunk2})

	if len(ranked) == 0 {
		t.Fatalf("expected scored chunks")
	}
	if ranked[0].Chunk.ID != "chunk-1" {
		t.Errorf("expected chunk-1 to rank highest for go query, got %s", ranked[0].Chunk.ID)
	}

	citationEngine := NewCitationEngine(500, 2)
	grounded := citationEngine.Assemble("goroutines concurrency networking", ranked)

	if len(grounded.RankedChunks) == 0 {
		t.Fatalf("expected assembled chunks in grounded context")
	}
	if len(grounded.CitationsList) != 1 {
		t.Errorf("expected 1 citation, got %d", len(grounded.CitationsList))
	}
	if !strings.Contains(grounded.PromptInjection, "[^1]") {
		t.Errorf("expected footnote anchor [^1] in prompt injection")
	}
	if !strings.Contains(grounded.PromptInjection, "https://golang.org") {
		t.Errorf("expected url in prompt injection")
	}

	// Test XML Format
	xmlGrounded := citationEngine.AssembleWithBudget("goroutines", ranked, 500, FormatXML)
	if !strings.Contains(xmlGrounded.PromptInjection, "<grounding_context>") {
		t.Errorf("expected <grounding_context> in XML format")
	}
	if !strings.Contains(xmlGrounded.PromptInjection, "<source id=\"1\"") {
		t.Errorf("expected source tag in XML format")
	}

	// Test Inline Format
	inlineGrounded := citationEngine.AssembleWithBudget("goroutines", ranked, 500, FormatInline)
	if !strings.Contains(inlineGrounded.PromptInjection, "[Go Language](https://golang.org)") {
		t.Errorf("expected inline markdown link in prompt injection")
	}
}

func BenchmarkBM25(b *testing.B) {
	var chunks []*Chunk
	sampleTexts := []string{
		"High performance reverse proxy in Go with ultra-low latency and minimal memory footprint.",
		"Deep learning architectures, transformer models, and context window compression.",
		"Database indexing, B-trees, log-structured merge trees, and transaction isolation levels.",
		"Real-time search grounding, citation verification, and factual prompt augmentation.",
	}

	for i := 0; i < 100; i++ {
		text := sampleTexts[i%len(sampleTexts)]
		c := &Chunk{
			ID:          "chunk",
			SourceURL:   "https://example.com",
			SourceTitle: "Title",
			Text:        text,
		}
		c.Terms, c.TermFreq = Tokenize(text)
		chunks = append(chunks, c)
	}

	ranker := NewBM25Ranker()
	query := "reverse proxy Go latency"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = ranker.Rank(query, chunks)
	}
}
