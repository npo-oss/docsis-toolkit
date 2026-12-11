package tftp

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/npo-oss/docsis-toolkit/config"
)

type uploadFunc func(io.Writer) (int64, error)

func (f uploadFunc) WriteTo(w io.Writer) (int64, error) {
	return f(w)
}

func TestCaptureReceiverCompatibility(t *testing.T) {
	const filename = "capture.pnm"
	var receiver captureReceiver

	if err := receiver.receive(filename, strings.NewReader("unrequested")); err == nil || err.Error() != "permission denied" {
		t.Fatalf("unexpected upload returned %v", err)
	}

	for _, transferErr := range []error{nil, errors.New("transfer interrupted")} {
		type result struct {
			data []byte
			err  error
		}
		done := make(chan result, 1)
		go func() {
			data, err := receiver.wait(filename, time.Second)
			done <- result{data, err}
		}()
		waitForCaptureRegistration(t, &receiver, filename)

		err := receiver.receive(filename, uploadFunc(func(w io.Writer) (int64, error) {
			n, err := io.WriteString(w, "capture data")
			if err != nil {
				return int64(n), err
			}
			return int64(n), transferErr
		}))
		if !errors.Is(err, transferErr) {
			t.Fatalf("upload returned %v, want %v", err, transferErr)
		}
		capture := <-done
		if capture.err != nil || string(capture.data) != "capture data" {
			t.Fatalf("capture returned %q, %v", capture.data, capture.err)
		}
	}

	if _, err := receiver.wait(filename, 0); !errors.Is(err, ErrTimeout) {
		t.Fatalf("capture returned %v, want timeout", err)
	}
}

func TestFetchPNMFileUploadLimit(t *testing.T) {
	const filename = "limit.pnm"
	previousMethod := config.Config.DocsisToolkit.TFTPMethod
	config.Config.DocsisToolkit.TFTPMethod = "internal"
	t.Cleanup(func() { config.Config.DocsisToolkit.TFTPMethod = previousMethod })

	for _, tc := range []struct {
		name string
		size int
	}{
		{name: "exactly 32 MiB", size: 32 * 1024 * 1024},
		{name: "one byte over", size: 32*1024*1024 + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			type result struct {
				data []byte
				err  error
			}
			done := make(chan result, 1)
			go func() {
				data, err := FetchPNMFile(filename)
				done <- result{data, err}
			}()
			waitForCaptureRegistration(t, &captures, filename)

			uploadErr := captures.receive(filename, uploadFunc(func(w io.Writer) (int64, error) {
				chunk := make([]byte, 3*1024*1024)
				var total int
				for total < tc.size {
					n, err := w.Write(chunk[:min(len(chunk), tc.size-total)])
					total += n
					if err != nil {
						return int64(total), err
					}
				}
				return int64(total), nil
			}))

			select {
			case got := <-done:
				if tc.size > 32*1024*1024 {
					if !errors.Is(uploadErr, errCaptureTooLarge) || !errors.Is(got.err, errCaptureTooLarge) || got.data != nil {
						t.Fatalf("oversized upload returned %v to sender and %d bytes, %v to handler", uploadErr, len(got.data), got.err)
					}
				} else if uploadErr != nil || got.err != nil || len(got.data) != tc.size || cap(got.data) != tc.size {
					t.Fatalf("upload at limit returned %v to sender and %d bytes (capacity %d), %v to handler", uploadErr, len(got.data), cap(got.data), got.err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("handler did not receive the upload result")
			}
		})
	}
}

func waitForCaptureRegistration(t *testing.T, receiver *captureReceiver, filename string) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for {
		if _, waiting := receiver.waiting.Load(filename); waiting {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("capture waiter did not start")
		}
		time.Sleep(time.Millisecond)
	}
}
