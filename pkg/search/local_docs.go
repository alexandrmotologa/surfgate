package search

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// LocalDocsSearcher searches offline local markdown and text documentation.
type LocalDocsSearcher struct {
	dirPath string
	mu      sync.RWMutex
	files   []indexedFile
}

type indexedFile struct {
	path      string
	title     string
	content   string
	termFreq  map[string]int
	wordCount int
}

// NewLocalDocsSearcher creates an air-gapped search provider scanning a directory.
func NewLocalDocsSearcher(dirPath string) (*LocalDocsSearcher, error) {
	if dirPath == "" {
		dirPath = "."
	}
	abs, err := filepath.Abs(dirPath)
	if err != nil {
		return nil, fmt.Errorf("invalid directory path: %w", err)
	}

	searcher := &LocalDocsSearcher{dirPath: abs}
	if err := searcher.Reload(); err != nil {
		return nil, err
	}
	return searcher, nil
}

// Name returns searcher identifier.
func (l *LocalDocsSearcher) Name() string {
	return "local_docs"
}

// Reload re-indexes the target directory.
func (l *LocalDocsSearcher) Reload() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	var indexed []indexedFile
	err := filepath.Walk(l.dirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".md" && ext != ".markdown" && ext != ".txt" {
			return nil
		}

		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return nil
		}

		text := string(data)
		words := strings.Fields(strings.ToLower(text))
		freq := make(map[string]int)
		for _, w := range words {
			wClean := strings.Trim(w, ",.;:!?'\"()[]{}")
			if len(wClean) > 1 {
				freq[wClean]++
			}
		}

		title := filepath.Base(path)
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "# ") {
				title = strings.TrimPrefix(line, "# ")
				break
			}
		}

		indexed = append(indexed, indexedFile{
			path:      path,
			title:     title,
			content:   text,
			termFreq:  freq,
			wordCount: len(words),
		})
		return nil
	})

	if err != nil {
		return fmt.Errorf("failed scanning directory %s: %w", l.dirPath, err)
	}

	l.files = indexed
	return nil
}

// Search ranks indexed local files against query terms.
func (l *LocalDocsSearcher) Search(ctx context.Context, query string, opts SearchOptions) ([]SearchResult, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	if len(l.files) == 0 {
		return nil, nil
	}

	qTerms := strings.Fields(strings.ToLower(query))
	type scoredDoc struct {
		file  indexedFile
		score float64
	}

	var scored []scoredDoc
	for _, f := range l.files {
		matches := 0
		tfSum := 0
		for _, qt := range qTerms {
			qtClean := strings.Trim(qt, ",.;:!?'\"")
			if count, ok := f.termFreq[qtClean]; ok && count > 0 {
				matches++
				tfSum += count
			}
		}

		if matches > 0 {
			// Basic term score boosted by match density
			score := float64(tfSum) + (float64(matches)/float64(len(qTerms)))*10.0
			scored = append(scored, scoredDoc{file: f, score: score})
		}
	}

	maxCount := opts.MaxResults
	if maxCount <= 0 {
		maxCount = 5
	}

	var results []SearchResult
	for i, sd := range scored {
		if i >= maxCount {
			break
		}
		snippet := sd.file.content
		if len(snippet) > 250 {
			snippet = snippet[:247] + "..."
		}
		results = append(results, SearchResult{
			Title:   sd.file.title,
			URL:     "file://" + filepath.ToSlash(sd.file.path),
			Snippet: strings.TrimSpace(snippet),
			Source:  "local_docs",
			Score:   sd.score,
		})
	}

	return results, nil
}
