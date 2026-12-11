package tftp

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
				delay = localPollInterval * 3 / 2
			}
			time.Sleep(delay)
			f.Write(want[off : off+512])
		}
	}()

	got, err := FetchPNMFile("growing.pnm")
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

	if got, err := downloadPNMFile(host, "ok.pnm"); err != nil || string(got) != "capture" {
		t.Fatalf("ok.pnm: %q, %v", got, err)
	}
	if _, err := downloadPNMFile(host, "missing.pnm"); err == nil {
		t.Fatal("missing.pnm: want error")
	}

	prev := pnmHTTPClient.Timeout
	pnmHTTPClient.Timeout = 100 * time.Millisecond
	t.Cleanup(func() { pnmHTTPClient.Timeout = prev })
	if _, err := downloadPNMFile(host, "stuck.pnm"); err == nil {
		t.Fatal("stuck.pnm: want timeout error")
	}
}
