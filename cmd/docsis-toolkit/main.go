package main

import (
	"compress/gzip"
	"flag"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/api"
	"github.com/npo-oss/docsis-toolkit/internal/collector"
	"github.com/npo-oss/docsis-toolkit/internal/db"
	"github.com/npo-oss/docsis-toolkit/internal/tftp"
)

// gzipMiddleware wraps the response writer with gzip compression if the client supports it
func gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			// If the client doesn't support gzip, proceed without compression
			next.ServeHTTP(w, r)
			return
		}

		// Set the Content-Encoding header to "gzip"
		w.Header().Set("Content-Encoding", "gzip")
		gzipWriter := gzip.NewWriter(w)
		defer gzipWriter.Close()

		// Wrap the response writer with the gzip writer
		next.ServeHTTP(gzipResponseWriter{Writer: gzipWriter, ResponseWriter: w}, r)
	})
}

// gzipResponseWriter is a wrapper for http.ResponseWriter that enables gzip compression
type gzipResponseWriter struct {
	http.ResponseWriter
	Writer *gzip.Writer
}

func (w gzipResponseWriter) Write(b []byte) (int, error) {
	return w.Writer.Write(b)
}

var dbExt *db.DBExt

func main() {
	// Define command-line flags
	configPath := flag.String("c", "config.yaml", "Path to the configuration file")
	frontendPath := flag.String("f", "./frontend", "Path to the frontend directory (optional)")
	flag.Parse()

	// Log the provided inputs
	log.Printf("Configuration file path: %s", *configPath)
	log.Printf("Frontend directory path: %s", *frontendPath)

	// Load configuration
	if err := config.LoadConfig(*configPath); err != nil {
		log.Fatalf("Could not load config: %v", err)
	}

	// Initialize the database
	database, err := db.InitializeDB("docsis-toolkit.db")
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}

	// Create an instance of SQLC-generated Queries
	dbExt = db.NewDBExt(database)

	// Collect once on startup
	collector.Collector()
	// Start collector
	go collector.RunCollector()

	// Check if the frontend should be served
	if config.Config.DocsisToolkit.ServeFrontend {
		// Serve the frontend files from the specified path
		fs := http.FileServer(http.Dir(*frontendPath))
		http.Handle("/", gzipMiddleware(fs))
	}
	// Initialize TFTP server if using "internal" method
	if config.Config.DocsisToolkit.TFTPMethod == "internal" {
		err := tftp.InitializeTFTPServer(config.Config.DocsisToolkit.TFTPServer)
		if err != nil {
			log.Fatalf("Could not initialize TFTP server: %v", err)
		}
	}
	// Expose Prometheus metrics at /metrics
	http.Handle("/metrics", promhttp.Handler())
	// Handle API requests
	http.Handle("/api/modem/", gzipMiddleware(http.HandlerFunc(api.ModemRouter)))
	http.Handle("/api/cmts/", gzipMiddleware(http.HandlerFunc(api.CMTSRouter)))

	port := config.Config.DocsisToolkit.HTTPPort
	if port == 0 {
		port = 80
	}

	// Log the port the server will run on
	log.Printf("Starting server on port %d...", port)
	log.Fatal(http.ListenAndServe(fmt.Sprintf(":%d", port), nil))
}
