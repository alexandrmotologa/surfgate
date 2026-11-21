package search

import (
	"testing"
)

func TestDomainTrustPolicy(t *testing.T) {
	policy := DefaultDomainTrustPolicy()

	// Test 1: Extract Hostname
	if host := ExtractHostname("https://www.go.dev/doc/"); host != "go.dev" {
		t.Errorf("expected go.dev, got %s", host)
	}
	if host := ExtractHostname("http://sub.arxiv.org/abs/1234"); host != "sub.arxiv.org" {
		t.Errorf("expected sub.arxiv.org, got %s", host)
	}

	// Test 2: Blacklisted domain detection
	if !policy.IsDomainBlacklisted("https://pinterest.com/pin/123") {
		t.Errorf("expected pinterest.com to be blacklisted")
	}
	if !policy.IsDomainBlacklisted("https://subdomain.quora.com/question") {
		t.Errorf("expected quora subdomain to be blacklisted")
	}
	if policy.IsDomainBlacklisted("https://go.dev") {
		t.Errorf("did not expect go.dev to be blacklisted")
	}

	// Test 3: Domain Boost
	boost := policy.GetDomainBoost("https://go.dev/blog")
	if boost != 1.5 {
		t.Errorf("expected boost 1.5 for go.dev, got %v", boost)
	}
	boostNeutral := policy.GetDomainBoost("https://unknown-random-domain.com")
	if boostNeutral != 1.0 {
		t.Errorf("expected boost 1.0 for neutral domain, got %v", boostNeutral)
	}

	// Test 4: Filter and Boost
	input := []SearchResult{
		{Title: "Go Docs", URL: "https://go.dev/doc", Score: 1.0},
		{Title: "Spam Pins", URL: "https://pinterest.com/spam", Score: 2.0},
		{Title: "Neutral Blog", URL: "https://myblog.com/post", Score: 1.0},
	}
	filtered := policy.FilterAndBoost(input)

	if len(filtered) != 2 {
		t.Fatalf("expected 2 results after blacklist filter, got %d", len(filtered))
	}
	if filtered[0].URL != "https://go.dev/doc" {
		t.Errorf("expected first result to be go.dev")
	}
}
