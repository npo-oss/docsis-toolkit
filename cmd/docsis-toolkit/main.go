package main

import (
	"compress/gzip"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	toolkitweb "github.com/prometheus/exporter-toolkit/web"
	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/api"
	"github.com/npo-oss/docsis-toolkit/internal/collector"
	"github.com/npo-oss/docsis-toolkit/internal/db"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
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
	webListenAddress := flag.String("web.listen-address", "", "Address to listen on for HTTP endpoints (overrides config http-port when set)")
	webConfigFile := flag.String("web.config", "", "Path to exporter-toolkit web configuration file")
	webReadTimeout := flag.Duration("web.read-timeout", 30*time.Second, "HTTP server read timeout")
	webWriteTimeout := flag.Duration("web.write-timeout", 30*time.Second, "HTTP server write timeout")
	webConfigMetricsOnly := flag.Bool("web.config-metrics-only", false, "Apply exporter-toolkit web configuration to the /metrics endpoint only")
	flag.Parse()

	// Log the provided inputs
	logging.Logger().Info("initialising", slog.String("config", *configPath), slog.String("frontend", *frontendPath))

	// Load configuration
	if err := config.LoadConfig(*configPath); err != nil {
		logging.Logger().Error("failed to load configuration", slog.Any("err", err))
		os.Exit(1)
	}

	// Initialize the database
	dbPath := "docsis-toolkit.db"
	database, err := db.InitializeDB(dbPath)
	if err != nil {
		logging.Logger().Error("failed to initialize database", slog.String("path", dbPath), slog.Any("err", err))
		os.Exit(1)
	}

	// Create an instance of SQLC-generated Queries
	dbExt = db.NewDBExt(database)
	db.StartMetricsReporter(dbPath, time.Minute)

	// Collect once on startup
	collector.Collector()
	// Start collector
	go collector.RunCollector()

	// Prepare HTTP mux
	mux := http.NewServeMux()

	// Check if the frontend should be served
	if config.Config.DocsisToolkit.ServeFrontend {
		fs := http.FileServer(http.Dir(*frontendPath))
		mux.Handle("/", gzipMiddleware(fs))
	}

	// Initialize TFTP server if using "internal" method
	if config.Config.DocsisToolkit.TFTPMethod == "internal" {
		err := tftp.InitializeTFTPServer(config.Config.DocsisToolkit.TFTPServer)
		if err != nil {
			logging.Logger().Error("could not initialize TFTP server", slog.Any("err", err))
			os.Exit(1)
		}
	}
	// Expose Prometheus metrics at /metrics
	mux.Handle("/metrics", promhttp.Handler())
	// Handle API requests with metrics instrumentation
	mux.Handle("/api/modem/", api.InstrumentHandler("modem", gzipMiddleware(http.HandlerFunc(api.ModemRouter))))
	mux.Handle("/api/cmts/", api.InstrumentHandler("cmts", gzipMiddleware(http.HandlerFunc(api.CMTSRouter))))

	if !config.Config.DocsisToolkit.ServeFrontend {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		})
	}

	port := config.Config.DocsisToolkit.HTTPPort
	if port == 0 {
		port = 80
	}
	listenAddress := *webListenAddress
	if *webConfigMetricsOnly {
		metricsAddr := listenAddress
		if metricsAddr == "" {
			metricsAddr = ":9090"
		}

		metricsMux := http.NewServeMux()
		metricsMux.Handle("/metrics", promhttp.Handler())

		metricsSrv := &http.Server{
			Addr:         metricsAddr,
			Handler:      metricsMux,
			ReadTimeout:  *webReadTimeout,
			WriteTimeout: *webWriteTimeout,
		}

		listenAddresses := []string{metricsAddr}
		useSystemd := false
		flagConfig := &toolkitweb.FlagConfig{
			WebListenAddresses: &listenAddresses,
			WebSystemdSocket:   &useSystemd,
			WebConfigFile:      webConfigFile,
		}
		metricsLogger := logging.Logger().With(slog.String("server", "metrics"))

		go func() {
			metricsLogger.Info("starting", slog.String("addr", metricsAddr))
			if err := toolkitweb.ListenAndServe(metricsSrv, flagConfig, metricsLogger); err != nil {
				metricsLogger.Error("metrics server failed", slog.Any("err", err))
				os.Exit(1)
			}
		}()

		apiAddr := fmt.Sprintf(":%d", port)
		apiSrv := &http.Server{
			Addr:         apiAddr,
			Handler:      mux,
			ReadTimeout:  *webReadTimeout,
			WriteTimeout: *webWriteTimeout,
		}
		apiLogger := logging.Logger().With(slog.String("server", "api"))
		apiLogger.Info("starting", slog.String("addr", apiAddr))
		if err := apiSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			apiLogger.Error("api server failed", slog.Any("err", err))
			os.Exit(1)
		}
		return
	}

	if listenAddress == "" {
		listenAddress = fmt.Sprintf(":%d", port)
	}

	srv := &http.Server{
		Addr:         listenAddress,
		Handler:      mux,
		ReadTimeout:  *webReadTimeout,
		WriteTimeout: *webWriteTimeout,
	}

	listenAddresses := []string{listenAddress}
	useSystemd := false
	flagConfig := &toolkitweb.FlagConfig{
		WebListenAddresses: &listenAddresses,
		WebSystemdSocket:   &useSystemd,
		WebConfigFile:      webConfigFile,
	}
	serverLogger := logging.Logger().With(slog.String("server", "http"))

	serverLogger.Info("starting", slog.String("addr", listenAddress))
	if err := toolkitweb.ListenAndServe(srv, flagConfig, serverLogger); err != nil {
		serverLogger.Error("http server failed", slog.Any("err", err))
		os.Exit(1)
	}
}
