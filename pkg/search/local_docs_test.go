package search

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalDocsSearcher(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "surfgate_local_docs_test")
	if err != nil {
		t.Fatalf("failed creating temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	file1 := filepath.Join(tempDir, "concurrency.md")
	content1 := "# Go Concurrency Patterns\n\nGoroutines and channels provide safe message passing between concurrent tasks."
	_ = os.WriteFile(file1, []byte(content1), 0644)

	file2 := filepath.Join(tempDir, "database.md")
	content2 := "# SQL Indexing Optimization\n\nB-tree indexes dramatically reduce query latency for range queries."
	_ = os.WriteFile(file2, []byte(content2), 0644)

	searcher, err := NewLocalDocsSearcher(tempDir)
	if err != nil {
		t.Fatalf("failed to initialize local docs searcher: %v", err)
	}

	results, err := searcher.Search(context.Background(), "goroutines channels", SearchOptions{MaxResults: 5})
	if err != nil {
		t.Fatalf("unexpected search error: %v", err)
	}

	if len(results) == 0 {
		t.Fatalf("expected search results from local docs")
	}
	if results[0].Title != "Go Concurrency Patterns" {
		t.Errorf("expected top match to be Go Concurrency Patterns, got: %s", results[0].Title)
	}
}
