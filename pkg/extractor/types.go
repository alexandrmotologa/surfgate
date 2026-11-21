package extractor

import (
	"time"
)

// CleanDocument holds the extracted and sanitized content of a web page.
type CleanDocument struct {
	URL           string        `json:"url"`
	CanonicalURL  string        `json:"canonical_url"`
	Title         string        `json:"title"`
	Markdown      string        `json:"markdown"`
	RawByteSize   int           `json:"raw_byte_size"`
	CleanByteSize int           `json:"clean_byte_size"`
	WordCount     int           `json:"word_count"`
	EstimatedTokens int         `json:"estimated_tokens"`
	FetchDuration time.Duration `json:"fetch_duration"`
	ParseDuration time.Duration `json:"parse_duration"`
	FetchedAt     time.Time     `json:"fetched_at"`
}

// FetchOptions contains configuration for page fetching and extraction.
type FetchOptions struct {
	Timeout         time.Duration
	MaxBodyBytes    int64
	UserAgent       string
	FollowRedirects bool
	StripBoilerplate bool
}

// DefaultFetchOptions returns standard production fetch options.
func DefaultFetchOptions() FetchOptions {
	return FetchOptions{
		Timeout:         3 * time.Second,
		MaxBodyBytes:    2 * 1024 * 1024, // 2MB max
		UserAgent:       "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 Safari/537.36",
		FollowRedirects: true,
		StripBoilerplate: true,
	}
}
