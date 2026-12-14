package tftp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
)

// ExpectPNMFile must be called before the SNMP SET that triggers an upload. With the internal
// method it registers fileName so an upload that arrives before FetchPNMFile starts waiting is
// not rejected. Call the returned func (usually via defer) to drop the registration if the
// capture is abandoned. Other methods need no registration.
func ExpectPNMFile(fileName string) (release func()) {
	if config.Config.DocsisToolkit.TFTPMethod != "internal" {
		return func() {}
	}
	return captures.expect(fileName)
}

// FetchPNMFile retrieves a file using the configured TFTP method and returns the file data or an error.
func FetchPNMFile(ctx context.Context, fileName string) (fileData []byte, err error) {
	tftpServer := config.Config.DocsisToolkit.TFTPServer
	tftpMethod := config.Config.DocsisToolkit.TFTPMethod
	start := time.Now()

	defer func() {
		observeFetchMetrics(tftpMethod, len(fileData), time.Since(start), err)
	}()

	switch tftpMethod {
	case "http":
		ctx, cancel := context.WithTimeoutCause(ctx, 60*time.Second, ErrTimeout)
		defer cancel()
		for {
			fileData, err = downloadPNMFile(ctx, tftpServer, fileName)
			if err == nil {
				break
			}
			if errors.Is(err, errCaptureTooLarge) {
				return nil, err
			}
			select {
			case <-ctx.Done():
				return nil, fmt.Errorf("%w: last download error: %v", context.Cause(ctx), err)
			case <-time.After(pollInterval):
			}
		}

	case "local":
		ctx, cancel := context.WithTimeoutCause(ctx, 10*time.Second, ErrTimeout)
		defer cancel()
		// The external TFTP server creates the file when the upload starts, so wait until
		// its size is unchanged on two consecutive polls (200 ms) before reading it.
		// shortcut: a transfer that stalls longer than 200 ms is read truncated and the parsers reject it; raise localStablePolls if that happens.
		localFilePath := filepath.Join("pnm", fileName)
		lastSize, stable := int64(-1), 0
		for {
			if fi, statErr := os.Stat(localFilePath); statErr == nil {
				if fi.Size() > 0 && fi.Size() == lastSize {
					stable++
				} else {
					stable = 0
				}
				if stable == localStablePolls {
					break
				}
				lastSize = fi.Size()
			}
			select {
			case <-ctx.Done():
				return nil, context.Cause(ctx)
			case <-time.After(pollInterval):
			}
		}
		fileData, err = os.ReadFile(localFilePath) // #nosec G304 -- toolkit-generated filename
		if err != nil {
			return nil, fmt.Errorf("failed to read file: %v", err)
		}

	case "internal":
		tftpTimeout := 100 * time.Second
		fileData, err = captures.wait(ctx, fileName, tftpTimeout)
		if err != nil {
			return nil, fmt.Errorf("error waiting for file on internal TFTP server: %w", err)
		}

	default:
		return nil, fmt.Errorf("invalid TFTPMethod configuration. Please use 'http', 'local', or 'internal'")
	}

	return fileData, nil
}

var pnmHTTPClient = &http.Client{Timeout: 10 * time.Second}

// The local method treats a capture file as complete once its size is unchanged
// on localStablePolls consecutive polls, pollInterval apart.
const (
	pollInterval     = 100 * time.Millisecond
	localStablePolls = 2
)

// downloadPNMFile fetches a capture from http://<server>/<fileName> into memory.
func downloadPNMFile(ctx context.Context, server, fileName string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://%s/%s", server, fileName), nil)
	if err != nil {
		return nil, err
	}
	resp, err := pnmHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to download file from TFTP server: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected HTTP status: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxCaptureBytes+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %v", err)
	}
	if len(data) > maxCaptureBytes {
		return nil, errCaptureTooLarge
	}
	return data, nil
}
