package ranker

// Chunk represents a semantic segment of a document.
type Chunk struct {
	ID           string   `json:"id"`
	SourceURL    string   `json:"source_url"`
	SourceTitle  string   `json:"source_title"`
	Text         string   `json:"text"`
	WordCount    int      `json:"word_count"`
	TokenCount   int      `json:"token_count"`
	DomainBoost  float64  `json:"domain_boost,omitempty"`
	Terms        []string `json:"-"`
	TermFreq     map[string]int `json:"-"`
}

// ScoredChunk pairs a chunk with its relevance score and citation index.
type ScoredChunk struct {
	Chunk         *Chunk  `json:"chunk"`
	BM25Score     float64 `json:"bm25_score"`
	CoverageScore float64 `json:"coverage_score"`
	TotalScore    float64 `json:"total_score"`
	CitationIndex int     `json:"citation_index,omitempty"`
}

// GroundedContext contains the assembled citation blocks and prompt injection strings.
type GroundedContext struct {
	Query            string        `json:"query"`
	RankedChunks     []ScoredChunk `json:"ranked_chunks"`
	TotalTokens      int           `json:"total_tokens"`
	PromptInjection  string        `json:"prompt_injection"`
	CitationsList    []Citation    `json:"citations_list"`
}

// Citation holds metadata for an individual citation anchor.
type Citation struct {
	Index    int    `json:"index"`
	Anchor   string `json:"anchor"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Snippet  string `json:"snippet"`
}
