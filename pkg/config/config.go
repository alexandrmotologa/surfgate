package config

import (
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// AppConfig represents global configuration settings for surfgate.
type AppConfig struct {
	Proxy struct {
		ListenAddr    string        `yaml:"listen_addr"`
		UpstreamURL   string        `yaml:"upstream_url"`
		SearchBackend string        `yaml:"search_backend"`
		MaxSources    int           `yaml:"max_sources"`
		MaxTokens     int           `yaml:"max_tokens"`
		SearchTimeout time.Duration `yaml:"search_timeout"`
		ForceSearch   bool          `yaml:"force_search"`
		APIKey        string        `yaml:"api_key"`
	} `yaml:"proxy"`

	Search struct {
		SearXNGURL string `yaml:"searxng_url"`
		BraveKey   string `yaml:"brave_key"`
	} `yaml:"search"`

	Cockpit struct {
		Enabled    bool   `yaml:"enabled"`
		ListenAddr string `yaml:"listen_addr"`
	} `yaml:"cockpit"`

	Cache struct {
		MaxEntries int           `yaml:"max_entries"`
		TTL        time.Duration `yaml:"ttl"`
	} `yaml:"cache"`
}

// DefaultAppConfig returns sensible baseline configuration.
func DefaultAppConfig() *AppConfig {
	cfg := &AppConfig{}
	cfg.Proxy.ListenAddr = ":8600"
	cfg.Proxy.UpstreamURL = ""
	cfg.Proxy.SearchBackend = "duckduckgo"
	cfg.Proxy.MaxSources = 5
	cfg.Proxy.MaxTokens = 1500
	cfg.Proxy.SearchTimeout = 2500 * time.Millisecond
	cfg.Proxy.ForceSearch = false

	cfg.Search.SearXNGURL = "http://localhost:8080"
	cfg.Search.BraveKey = ""

	cfg.Cockpit.Enabled = true
	cfg.Cockpit.ListenAddr = ":8686"

	cfg.Cache.MaxEntries = 1000
	cfg.Cache.TTL = 6 * time.Hour
	return cfg
}

// LoadConfig reads config from YAML file (if exists) and overrides with environment variables.
func LoadConfig(filePath string) (*AppConfig, error) {
	cfg := DefaultAppConfig()

	if filePath != "" {
		data, err := os.ReadFile(filePath)
		if err == nil {
			if err := yaml.Unmarshal(data, cfg); err != nil {
				return nil, err
			}
		}
	}

	// Environment variable overrides
	if val := os.Getenv("SURFGATE_LISTEN"); val != "" {
		cfg.Proxy.ListenAddr = val
	}
	if val := os.Getenv("SURFGATE_UPSTREAM"); val != "" {
		cfg.Proxy.UpstreamURL = val
	}
	if val := os.Getenv("SURFGATE_SEARCH_BACKEND"); val != "" {
		cfg.Proxy.SearchBackend = val
	}
	if val := os.Getenv("SURFGATE_SEARXNG_URL"); val != "" {
		cfg.Search.SearXNGURL = val
	}
	if val := os.Getenv("SURFGATE_BRAVE_KEY"); val != "" {
		cfg.Search.BraveKey = val
	}
	if val := os.Getenv("SURFGATE_COCKPIT_LISTEN"); val != "" {
		cfg.Cockpit.ListenAddr = val
	}
	if val := os.Getenv("SURFGATE_FORCE_SEARCH"); val != "" {
		cfg.Proxy.ForceSearch = strings.ToLower(val) == "true" || val == "1"
	}
	if val := os.Getenv("SURFGATE_MAX_SOURCES"); val != "" {
		if n, err := strconv.Atoi(val); err == nil {
			cfg.Proxy.MaxSources = n
		}
	}
	if val := os.Getenv("SURFGATE_MAX_TOKENS"); val != "" {
		if n, err := strconv.Atoi(val); err == nil {
			cfg.Proxy.MaxTokens = n
		}
	}

	return cfg, nil
}
