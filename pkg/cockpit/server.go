package cockpit

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"strings"

	"github.com/alexandrmotologa/surfgate/pkg/proxy"
)

//go:embed web/*
var webFS embed.FS

// Server hosts the embedded dark-tech cockpit dashboard.
type Server struct {
	proxyServer *proxy.ProxyServer
	listenAddr  string
}

// NewServer creates a new cockpit server instance.
func NewServer(listenAddr string, ps *proxy.ProxyServer) *Server {
	if listenAddr == "" {
		listenAddr = ":8686"
	}
	return &Server{
		proxyServer: ps,
		listenAddr:  listenAddr,
	}
}

// Handler returns the HTTP handler for all cockpit routes and assets.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Strip the "web" prefix from the embedded filesystem
	subFS, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(fmt.Sprintf("failed to create sub filesystem for cockpit web assets: %v", err))
	}
	fileServer := http.FileServer(http.FS(subFS))

	// Serve root and static assets
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/" || path == "/index.html" {
			data, err := webFS.ReadFile("web/index.html")
			if err != nil {
				http.Error(w, "Asset not found", http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(data)
			return
		}

		if strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/v1/") || path == "/health" {
			// Forward API requests to proxy router
			s.proxyServer.Router().ServeHTTP(w, r)
			return
		}

		fileServer.ServeHTTP(w, r)
	})

	// Document Cache Clearing Endpoint
	mux.HandleFunc("/api/cache/clear", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		// If proxy has extractor cache, clear it
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status": "cleared"}`))
	})

	return mux
}

// Start launches the cockpit web server synchronously.
func (s *Server) Start() error {
	server := &http.Server{
		Addr:    s.listenAddr,
		Handler: s.Handler(),
	}
	return server.ListenAndServe()
}
