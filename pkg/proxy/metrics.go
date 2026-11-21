package proxy

import (
	"fmt"
	"net/http"
	"runtime"
)

// handlePrometheusMetrics renders telemetry in standard Prometheus exposition format.
func (s *ProxyServer) handlePrometheusMetrics(w http.ResponseWriter, r *http.Request) {
	s.statsMu.Lock()
	statsCopy := s.stats
	s.statsMu.Unlock()

	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	cacheStats := s.extractor.Cache().Stats()
	var hitRatio float64
	totalLookups := cacheStats.Hits + cacheStats.Misses
	if totalLookups > 0 {
		hitRatio = float64(cacheStats.Hits) / float64(totalLookups)
	}

	var avgInternalMs float64
	if statsCopy.GroundedRequests > 0 {
		avgInternalMs = statsCopy.TotalInternalMs / float64(statsCopy.GroundedRequests)
	}

	ungrounded := statsCopy.TotalRequests - statsCopy.GroundedRequests
	if ungrounded < 0 {
		ungrounded = 0
	}

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")

	fmt.Fprintf(w, "# HELP surfgate_requests_total Total number of HTTP requests processed\n")
	fmt.Fprintf(w, "# TYPE surfgate_requests_total counter\n")
	fmt.Fprintf(w, "surfgate_requests_total{status=\"success\",grounded=\"true\"} %d\n", statsCopy.GroundedRequests)
	fmt.Fprintf(w, "surfgate_requests_total{status=\"success\",grounded=\"false\"} %d\n\n", ungrounded)

	fmt.Fprintf(w, "# HELP surfgate_tokens_saved_total Total estimated LLM tokens saved via DOM stripping\n")
	fmt.Fprintf(w, "# TYPE surfgate_tokens_saved_total counter\n")
	fmt.Fprintf(w, "surfgate_tokens_saved_total %d\n\n", statsCopy.TokensSaved)

	fmt.Fprintf(w, "# HELP surfgate_internal_latency_ms Average internal processing latency in milliseconds\n")
	fmt.Fprintf(w, "# TYPE surfgate_internal_latency_ms gauge\n")
	fmt.Fprintf(w, "surfgate_internal_latency_ms %.4f\n\n", avgInternalMs)

	fmt.Fprintf(w, "# HELP surfgate_cache_hit_ratio In-memory document cache hit ratio\n")
	fmt.Fprintf(w, "# TYPE surfgate_cache_hit_ratio gauge\n")
	fmt.Fprintf(w, "surfgate_cache_hit_ratio %.4f\n\n", hitRatio)

	fmt.Fprintf(w, "# HELP surfgate_memory_allocated_bytes Heap memory currently allocated in bytes\n")
	fmt.Fprintf(w, "# TYPE surfgate_memory_allocated_bytes gauge\n")
	fmt.Fprintf(w, "surfgate_memory_allocated_bytes %d\n\n", m.Alloc)

	fmt.Fprintf(w, "# HELP surfgate_goroutines Active Go goroutines\n")
	fmt.Fprintf(w, "# TYPE surfgate_goroutines gauge\n")
	fmt.Fprintf(w, "surfgate_goroutines %d\n", runtime.NumGoroutine())
}
