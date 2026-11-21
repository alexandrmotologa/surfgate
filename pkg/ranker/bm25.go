package ranker

import (
	"math"
	"sort"
)

var defaultStopwords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "as": true, "at": true,
	"be": true, "but": true, "by": true, "for": true, "if": true, "in": true,
	"into": true, "is": true, "it": true, "no": true, "not": true, "of": true,
	"on": true, "or": true, "such": true, "that": true, "the": true, "their": true,
	"then": true, "there": true, "these": true, "they": true, "this": true, "to": true,
	"was": true, "will": true, "with": true, "what": true, "when": true, "where": true,
	"who": true, "why": true, "how": true,
}

// BM25Ranker scores and ranks text chunks against search queries.
type BM25Ranker struct {
	k1    float64
	b     float64
	gamma float64
}

// NewBM25Ranker creates a ranker with calibrated retrieval coefficients.
func NewBM25Ranker() *BM25Ranker {
	return &BM25Ranker{
		k1:    1.2,
		b:     0.75,
		gamma: 2.0,
	}
}

// Rank scores all candidate chunks and returns them in descending score order.
func (r *BM25Ranker) Rank(query string, chunks []*Chunk) []ScoredChunk {
	if len(chunks) == 0 {
		return nil
	}

	queryTokens, _ := Tokenize(query)
	// Filter query terms to eliminate non-informative stopwords
	var queryTerms []string
	for _, t := range queryTokens {
		if !defaultStopwords[t] {
			queryTerms = append(queryTerms, t)
		}
	}
	if len(queryTerms) == 0 {
		queryTerms = queryTokens
	}
	if len(queryTerms) == 0 {
		return nil
	}

	totalDocs := float64(len(chunks))
	var totalDocLength float64
	docFreq := make(map[string]int)

	for _, c := range chunks {
		totalDocLength += float64(len(c.Terms))
		seenInDoc := make(map[string]bool)
		for term := range c.TermFreq {
			if !seenInDoc[term] {
				seenInDoc[term] = true
				docFreq[term]++
			}
		}
	}

	avgDocLength := totalDocLength / totalDocs
	if avgDocLength == 0 {
		avgDocLength = 1.0
	}

	// Compute IDF for each query term
	idf := make(map[string]float64)
	for _, qTerm := range queryTerms {
		df := float64(docFreq[qTerm])
		// Smoothed probabilistic IDF
		idfVal := math.Log(((totalDocs - df + 0.5) / (df + 0.5)) + 1.0)
		if idfVal < 0 {
			idfVal = 0
		}
		idf[qTerm] = idfVal
	}

	// Score each chunk
	var scored []ScoredChunk
	uniqueQueryTerms := make(map[string]bool)
	for _, qt := range queryTerms {
		uniqueQueryTerms[qt] = true
	}
	totalUniqueQ := float64(len(uniqueQueryTerms))

	for _, chunk := range chunks {
		docLen := float64(len(chunk.Terms))
		var bm25Score float64
		matchedTerms := 0

		for qTerm := range uniqueQueryTerms {
			tf := float64(chunk.TermFreq[qTerm])
			if tf > 0 {
				matchedTerms++
				num := tf * (r.k1 + 1.0)
				denom := tf + r.k1*(1.0-r.b+r.b*(docLen/avgDocLength))
				bm25Score += idf[qTerm] * (num / denom)
			}
		}

		coverage := 0.0
		if totalUniqueQ > 0 {
			coverage = float64(matchedTerms) / totalUniqueQ
		}

		boost := chunk.DomainBoost
		if boost <= 0 {
			boost = 1.0
		}

		totalScore := (bm25Score + r.gamma*coverage) * boost

		if totalScore > 0 {
			scored = append(scored, ScoredChunk{
				Chunk:         chunk,
				BM25Score:     bm25Score,
				CoverageScore: coverage,
				TotalScore:    totalScore,
			})
		}
	}

	if len(scored) == 0 && len(chunks) > 0 {
		for i, chunk := range chunks {
			scored = append(scored, ScoredChunk{
				Chunk:         chunk,
				BM25Score:     0.1,
				CoverageScore: 0.1,
				TotalScore:    float64(len(chunks) - i),
			})
		}
	}

	sort.Slice(scored, func(i, j int) bool {
		return scored[i].TotalScore > scored[j].TotalScore
	})

	return scored
}
