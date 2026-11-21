package extractor

import (
	"compress/flate"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/andybalholm/brotli"
)

// Fetcher performs pooled HTTP downloads with automatic Brotli/Gzip/Deflate decompression.
type Fetcher struct {
	client *http.Client
}

// NewFetcher constructs an optimized concurrent HTTP fetcher.
func NewFetcher(timeout time.Duration) *Fetcher {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}

	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   2 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   10,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   2 * time.Second,
		ResponseHeaderTimeout: timeout,
		DisableCompression:   true, // We manage decompression manually to track wire stats
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("stopped after 5 redirects")
			}
			return nil
		},
	}

	return &Fetcher{client: client}
}

// FetchResult contains the downloaded payload, status, and timing.
type FetchResult struct {
	FinalURL    string
	StatusCode  int
	Body        []byte
	RawWireSize int
	Duration    time.Duration
	ContentType string
}

// Fetch retrieves the URL with compression headers and decodes the stream.
func (f *Fetcher) Fetch(ctx context.Context, targetURL string, opts FetchOptions) (*FetchResult, error) {
	startTime := time.Now()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, fmt.Errorf("invalid target url: %w", err)
	}

	ua := opts.UserAgent
	if ua == "" {
		ua = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0.0.0 Safari/537.36"
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Encoding", "gzip, deflate, br")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch failed for %s: %w", targetURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upstream returned http status %d for %s", resp.StatusCode, targetURL)
	}

	maxBytes := opts.MaxBodyBytes
	if maxBytes <= 0 {
		maxBytes = 2 * 1024 * 1024
	}

	// Read limited wire data
	limitReader := io.LimitReader(resp.Body, maxBytes)
	wireBytes, err := io.ReadAll(limitReader)
	if err != nil {
		return nil, fmt.Errorf("failed reading response body: %w", err)
	}

	// Decompress according to Content-Encoding
	encoding := strings.ToLower(resp.Header.Get("Content-Encoding"))
	var decodedBytes []byte

	switch encoding {
	case "br":
		brReader := brotli.NewReader(strings.NewReader(string(wireBytes)))
		decodedBytes, err = io.ReadAll(io.LimitReader(brReader, maxBytes*2))
		if err != nil {
			decodedBytes = wireBytes
		}
	case "gzip":
		gzReader, gzErr := gzip.NewReader(strings.NewReader(string(wireBytes)))
		if gzErr == nil {
			decodedBytes, err = io.ReadAll(io.LimitReader(gzReader, maxBytes*2))
			gzReader.Close()
		}
		if err != nil || gzErr != nil {
			decodedBytes = wireBytes
		}
	case "deflate":
		flReader := flate.NewReader(strings.NewReader(string(wireBytes)))
		decodedBytes, err = io.ReadAll(io.LimitReader(flReader, maxBytes*2))
		flReader.Close()
		if err != nil {
			decodedBytes = wireBytes
		}
	default:
		decodedBytes = wireBytes
	}

	duration := time.Since(startTime)
	finalURL := CleanTrackingParams(resp.Request.URL.String())

	return &FetchResult{
		FinalURL:    finalURL,
		StatusCode:  resp.StatusCode,
		Body:        decodedBytes,
		RawWireSize: len(wireBytes),
		Duration:    duration,
		ContentType: resp.Header.Get("Content-Type"),
	}, nil
}

// CleanTrackingParams removes marketing tracking parameters from URLs.
func CleanTrackingParams(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}

	q := parsed.Query()
	trackingKeys := []string{
		"utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content",
		"fbclid", "gclid", "mc_eid", "_ga", "msclkid", "ref", "source",
	}

	modified := false
	for _, key := range trackingKeys {
		if q.Has(key) {
			q.Del(key)
			modified = true
		}
	}

	if modified {
		parsed.RawQuery = q.Encode()
	}

	return parsed.String()
}
