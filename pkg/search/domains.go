package search

import (
	"net/url"
	"strings"
)

// DomainTrustPolicy controls domain filtering and authority scoring.
type DomainTrustPolicy struct {
	BoostedDomains     map[string]float64 `json:"boosted_domains" yaml:"boosted_domains"`
	BlacklistedDomains []string           `json:"blacklisted_domains" yaml:"blacklisted_domains"`
}

// DefaultDomainTrustPolicy provides standard authority domains and spam filters.
func DefaultDomainTrustPolicy() DomainTrustPolicy {
	return DomainTrustPolicy{
		BoostedDomains: map[string]float64{
			"go.dev":          1.5,
			"pkg.go.dev":      1.5,
			"golang.org":      1.5,
			"github.com":      1.4,
			"arxiv.org":       1.6,
			"nature.com":      1.5,
			"wikipedia.org":   1.3,
			"rfc-editor.org":  1.6,
			"docs.python.org": 1.5,
			"developer.mozilla.org": 1.5,
		},
		BlacklistedDomains: []string{
			"pinterest.com",
			"quora.com",
			"expertsexchange.com",
			"contentfarm.net",
		},
	}
}

// ExtractHostname parses and normalizes the domain from a raw URL.
func ExtractHostname(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "https://") {
		rawURL = "https://" + rawURL
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	return strings.TrimPrefix(host, "www.")
}

// IsDomainBlacklisted checks if the host matches any blacklisted domain or suffix.
func (p *DomainTrustPolicy) IsDomainBlacklisted(rawURL string) bool {
	host := ExtractHostname(rawURL)
	if host == "" {
		return false
	}
	for _, blocked := range p.BlacklistedDomains {
		blocked = strings.ToLower(strings.TrimSpace(blocked))
		if blocked == "" {
			continue
		}
		if host == blocked || strings.HasSuffix(host, "."+blocked) {
			return true
		}
	}
	return false
}

// GetDomainBoost returns the authority score multiplier for a URL (default 1.0).
func (p *DomainTrustPolicy) GetDomainBoost(rawURL string) float64 {
	host := ExtractHostname(rawURL)
	if host == "" {
		return 1.0
	}
	for domain, boost := range p.BoostedDomains {
		domain = strings.ToLower(domain)
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return boost
		}
	}
	return 1.0
}

// FilterAndBoost filters blacklisted domains and attaches authority scores.
func (p *DomainTrustPolicy) FilterAndBoost(results []SearchResult) []SearchResult {
	var filtered []SearchResult
	for _, r := range results {
		if p.IsDomainBlacklisted(r.URL) {
			continue
		}
		boost := p.GetDomainBoost(r.URL)
		r.Score = (r.Score + 0.1) * boost
		filtered = append(filtered, r)
	}
	return filtered
}
