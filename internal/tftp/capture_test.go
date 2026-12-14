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
			data, err := receiver.wait(t.Context(), filename, time.Second)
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

	if _, err := receiver.wait(t.Context(), filename, 0); !errors.Is(err, ErrTimeout) {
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
				data, err := FetchPNMFile(t.Context(), filename)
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

func TestUploadBeforeWaitIsAccepted(t *testing.T) {
	setMethod(t, "internal", "")
	const filename = "early.pnm"

	// The modem uploads before the handler reaches FetchPNMFile, e.g. while an SNMP reply is retried.
	release := ExpectPNMFile(filename)
	defer release()
	if err := captures.receive(filename, strings.NewReader("early capture")); err != nil {
		t.Fatalf("early upload rejected: %v", err)
	}
	data, err := FetchPNMFile(t.Context(), filename)
	if err != nil || string(data) != "early capture" {
		t.Fatalf("got %q, %v", data, err)
	}

	// An abandoned capture's registration is dropped again.
	release2 := ExpectPNMFile("abandoned.pnm")
	release2()
	if err := captures.receive("abandoned.pnm", strings.NewReader("late")); err == nil {
		t.Fatal("upload accepted after release")
	}
}
