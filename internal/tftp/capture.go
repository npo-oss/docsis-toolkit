package tftp

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"

	"github.com/pin/tftp"
)

const maxCaptureBytes = 32 * 1024 * 1024

var (
	captures           captureReceiver
	ErrTimeout         = errors.New("timeout while waiting for file")
	errCaptureTooLarge = errors.New("TFTP capture exceeds the 32 MiB upload limit")
)

type captureBuffer []byte

func (b *captureBuffer) Write(p []byte) (int, error) {
	if len(p) > maxCaptureBytes-len(*b) {
		return 0, errCaptureTooLarge
	}
	size := len(*b) + len(p)
	if size > cap(*b) {
		next := make(captureBuffer, len(*b), min(maxCaptureBytes, max(size, 2*cap(*b))))
		copy(next, *b)
		*b = next
	}
	*b = append(*b, p...)
	return len(p), nil
}

type captureReceiver struct {
	waiting sync.Map
}

type captureResult struct {
	data []byte
	err  error
}

// Buffer an early upload without blocking a late or duplicate sender.
type captureWait chan captureResult

func (w captureWait) complete(data []byte, err error) {
	select {
	case w <- captureResult{data, err}:
	default:
	}
}

func InitializeTFTPServer(externalIP string) error {
	if net.ParseIP(externalIP) == nil {
		return errors.New("invalid IP address")
	}

	server := tftp.NewServer(nil, captures.receive)
	server.SetTimeout(5 * time.Second)
	config.LogDebug("Initializing TFTP server with external IP %s", externalIP)

	startupErrors := make(chan error, 1)
	go func() {
		config.LogDebug("Starting TFTP server on port 69")
		if err := server.ListenAndServe("0.0.0.0:69"); err != nil {
			config.LogDebug("TFTP server failed to start: %v", err)
			startupErrors <- err
		}
	}()

	select {
	case err := <-startupErrors:
		return err
	case <-time.After(2 * time.Second):
		config.LogDebug("TFTP server appears to have started successfully")
		return nil
	}
}

// expect registers filename so its upload is accepted from now on, even before wait is called.
// The returned func removes the registration if wait has not already done so.
func (r *captureReceiver) expect(filename string) (release func()) {
	wait := make(captureWait, 1)
	r.waiting.Store(filename, wait)
	return func() { r.waiting.CompareAndDelete(filename, wait) }
}

func (r *captureReceiver) wait(ctx context.Context, filename string, timeout time.Duration) ([]byte, error) {
	config.LogDebug("Waiting for file %s with timeout %s", filename, timeout)
	pending, _ := r.waiting.LoadOrStore(filename, make(captureWait, 1))
	wait := pending.(captureWait)
	defer r.waiting.CompareAndDelete(filename, wait)

	select {
	case <-ctx.Done():
		observeWaitResult("canceled")
		return nil, ctx.Err()
	case <-time.After(timeout):
		observeWaitResult("timeout")
		return nil, ErrTimeout
	case result := <-wait:
		if result.err != nil {
			observeWaitResult("too_large")
			return nil, result.err
		}
		observeWaitResult("success")
		if len(result.data) == 0 {
			return nil, nil
		}
		return result.data, nil
	}
}

func (r *captureReceiver) receive(filename string, transfer io.WriterTo) error {
	config.LogDebug("Received write request for file %s", filename)
	pending, ok := r.waiting.Load(filename)
	if !ok {
		config.LogDebug("Permission denied for unexpected file %s", filename)
		return errors.New("permission denied")
	}
	wait := pending.(captureWait)

	payload := make(captureBuffer, 0, 64*1024)
	start := time.Now()
	n, err := transfer.WriteTo(&payload)
	observeUploadMetrics(n, time.Since(start), err)
	if errors.Is(err, errCaptureTooLarge) {
		config.LogDebug("Rejected oversized TFTP capture %s: %v", filename, err)
		wait.complete(nil, err)
		return err
	}
	config.LogDebug("Received file %s (%d bytes, transfer error: %v)", filename, n, err)

	// Preserve partial data for other transfer errors.
	wait.complete(payload, nil)
	return err
}
