package main

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
	"github.com/npo-oss/docsis-toolkit/internal/api"
	"github.com/npo-oss/docsis-toolkit/internal/collector"
	"github.com/npo-oss/docsis-toolkit/internal/db"
	"github.com/npo-oss/docsis-toolkit/internal/logging"
	"github.com/npo-oss/docsis-toolkit/internal/modem"
	"github.com/npo-oss/docsis-toolkit/internal/tftp"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	toolkitweb "github.com/prometheus/exporter-toolkit/web"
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
	webWriteTimeout := flag.Duration("web.write-timeout", 5*time.Minute, "HTTP server write timeout (PNM captures can take minutes)")
	webConfigMetricsOnly := flag.Bool("web.config-metrics-only", false, "Apply exporter-toolkit web configuration to the /metrics endpoint only")
	showLicenses := flag.Bool("licenses", false, "Print the licenses of docsis-toolkit and all compiled-in code, then exit")
	flag.Parse()
	if *showLicenses {
		fmt.Print(embeddedLicenses)
		return
	}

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

	modem.SetBulkConcurrency(config.Config.DocsisToolkit.BulkSpectrumConcurrency)

	// Collect in the background (first pass runs immediately) so the HTTP server starts
	// without waiting for it. /api/status reports "starting" until the first pass ends.
	go collector.RunCollector()

	// Prepare HTTP mux
	mux := http.NewServeMux()

	// Check if the frontend should be served
	if config.Config.DocsisToolkit.ServeFrontend {
		// Prepare asset hashing and index template
		// compute SHA256 (first 12 hex) of a file under root
		assetHash := func(root, p string) string {
			// normalise path and strip leading slash
			rel := strings.TrimPrefix(p, "/")
			if !fs.ValidPath(rel) { // rejects ".." elements; ServeMux already cleans paths, this keeps it explicit
				return "0"
			}
			full := filepath.Join(root, rel)
			f, err := os.Open(full) // #nosec G304 G703 -- rel passed fs.ValidPath above, so it stays inside the frontend root
			if err != nil {
				return "0"
			}
			defer f.Close()
			h := sha256.New()
			if _, err := io.Copy(h, f); err != nil {
				return "0"
			}
			sum := hex.EncodeToString(h.Sum(nil))
			if len(sum) > 12 {
				return sum[:12]
			}
			return sum
		}
		root := *frontendPath
		tpl := template.Must(template.New("index.html").Funcs(template.FuncMap{
			"asset": func(p string) string {
				v := assetHash(root, p)
				// hashed, immutable URL mapped by /static handler
				return "/static/" + v + p
			},
		}).ParseFiles(filepath.Join(*frontendPath, "index.html")))

		// Serve index.html as a template with hashed asset URLs
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			data := struct{ FirmwareUpdate bool }{FirmwareUpdate: config.Config.DocsisToolkit.FirmwareUpdateEnabled}
			if err := tpl.Execute(w, data); err != nil {
				http.Error(w, "template error", http.StatusInternalServerError)
			}
		})

		// Serve immutable hashed assets by stripping the hash prefix
		fs := http.FileServer(http.Dir(root))
		mux.Handle("/static/{ver}/{path...}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// immutable, long cache
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			// rebuild a dynamic strip prefix using the captured version segment
			prefix := "/static/" + r.PathValue("ver") + "/"
			http.StripPrefix(prefix, fs).ServeHTTP(w, r)
		}))
		// Helper endpoint to resolve dynamic assets to hashed URLs via redirect
		mux.HandleFunc("/asset/{path...}", func(w http.ResponseWriter, r *http.Request) {
			p := "/" + strings.TrimPrefix(r.PathValue("path"), "/")
			v := assetHash(root, p)
			// Redirect to immutable hashed URL
			target := "/static/" + v + p
			// discourage caching the redirect itself
			w.Header().Set("Cache-Control", "no-cache")
			http.Redirect(w, r, target, http.StatusFound) // #nosec G710 -- target always starts with /static/ on this host
		})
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
	if *webConfigMetricsOnly {
		mux.HandleFunc("/metrics", http.NotFound)
	} else {
		mux.Handle("/metrics", promhttp.Handler())
	}
	// Handle API requests with metrics instrumentation (method-specific to avoid mux conflicts)
	mux.Handle("GET /api/status", api.InstrumentHandler("status", http.HandlerFunc(api.StatusHandler)))
	mux.Handle("/api/modem/", api.InstrumentHandler("modem", api.SameOriginOnly(gzipMiddleware(http.HandlerFunc(api.ModemRouter)))))
	mux.Handle("/api/cmts/", api.InstrumentHandler("cmts", api.SameOriginOnly(gzipMiddleware(http.StripPrefix("/api/cmts", api.CMTSRouter())))))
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
