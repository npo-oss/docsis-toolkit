package tftp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
)

func setMethod(t *testing.T, method, server string) {
	t.Helper()
	prev := config.Config.DocsisToolkit
	config.Config.DocsisToolkit.TFTPMethod, config.Config.DocsisToolkit.TFTPServer = method, server
	t.Cleanup(func() { config.Config.DocsisToolkit = prev })
}

func TestFetchPNMFileLocalWaitsForCompleteFile(t *testing.T) {
	setMethod(t, "local", "")
	t.Chdir(t.TempDir())
	if err := os.Mkdir("pnm", 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("pnm", "growing.pnm")
	want := bytes.Repeat([]byte{0xAB}, 4096)
	if err := os.WriteFile(path, want[:512], 0o644); err != nil {
		t.Fatal(err)
	}
	go func() { // keep "uploading" one block every 20 ms, with one 150 ms stall halfway
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			return
		}
		defer f.Close()
		for off := 512; off < len(want); off += 512 {
			delay := 20 * time.Millisecond
			if off == len(want)/2 {
				delay = pollInterval * 3 / 2
			}
			time.Sleep(delay)
			f.Write(want[off : off+512])
		}
	}()

	got, err := FetchPNMFile(t.Context(), "growing.pnm")
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("got %d bytes, %v; want %d bytes", len(got), err, len(want))
	}
}

func TestDownloadPNMFile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.pnm":
			w.Write([]byte("capture"))
		case "/stuck.pnm":
			<-r.Context().Done()
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")

	if got, err := downloadPNMFile(t.Context(), host, "ok.pnm"); err != nil || string(got) != "capture" {
		t.Fatalf("ok.pnm: %q, %v", got, err)
	}
	if _, err := downloadPNMFile(t.Context(), host, "missing.pnm"); err == nil {
		t.Fatal("missing.pnm: want error")
	}

	prev := pnmHTTPClient.Timeout
	pnmHTTPClient.Timeout = 100 * time.Millisecond
	t.Cleanup(func() { pnmHTTPClient.Timeout = prev })
	if _, err := downloadPNMFile(t.Context(), host, "stuck.pnm"); err == nil {
		t.Fatal("stuck.pnm: want timeout error")
	}
}

func TestCanceledCapture(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, method := range []string{"internal", "local", "http"} {
		t.Run(method, func(t *testing.T) {
			setMethod(t, method, "127.0.0.1")
			defer ExpectPNMFile("missing.pnm")()
			if _, err := FetchPNMFile(ctx, "missing.pnm"); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		})
	}
}

type stalledDownload struct{}

func (stalledDownload) RoundTrip(req *http.Request) (*http.Response, error) {
	<-req.Context().Done()
	return nil, req.Context().Err()
}

func TestCaptureWaitTimeout(t *testing.T) {
	for _, method := range []string{"local", "http", "internal"} {
		t.Run(method, func(t *testing.T) {
			setMethod(t, method, "example.invalid")
			synctest.Test(t, func(t *testing.T) {
				prev := pnmHTTPClient
				pnmHTTPClient = &http.Client{Transport: stalledDownload{}}
				defer func() { pnmHTTPClient = prev }()
				if _, err := FetchPNMFile(t.Context(), "missing.pnm"); !errors.Is(err, ErrTimeout) {
					t.Fatal(err)
				}
			})
		})
	}
}
