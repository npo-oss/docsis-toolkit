// inspired by https://github.com/Sedl/docsis-pnm/blob/master/internal/tftp/TftpServer.go
package tftp

import (
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/pin/tftp"
	"github.com/npo-oss/docsis-toolkit/config"
)

// Constants
const Mebibyte = 1048576

var ErrTimeout = errors.New("timeout while waiting for file")

// Server struct defines the TFTP server and manages incoming file requests.
type Server struct {
	Server     *tftp.Server
	requests   map[string]chan *SafeBuffer
	mutex      sync.RWMutex
	ExternalIp net.IP
}

type SafeBuffer struct {
	buffer []byte
	mutex  sync.RWMutex
}

var TFTPServerInstance *Server

// InitializeTFTPServer initializes and starts the TFTP server with the given external IP
func InitializeTFTPServer(externalIP string) error {
	ip := net.ParseIP(externalIP)
	if ip == nil {
		return errors.New("invalid IP address")
	}

	// Log the initialization attempt
	config.LogDebug("Initializing TFTP server with external IP %s", ip)

	// Instantiate the TFTP server
	TFTPServerInstance = NewServer(ip)

	// Use a channel to capture the outcome of the ListenAndServe call
	serverError := make(chan error)

	go func() {
		config.LogDebug("Starting TFTP server on port 69")
		err := TFTPServerInstance.ListenAndServe("0.0.0.0:69")
		if err != nil {
			config.LogDebug("TFTP server failed to start: %v", err)
			serverError <- err
		}
	}()

	select {
	case err := <-serverError:
		return err
	case <-time.After(2 * time.Second): // Give a brief window to confirm startup
		config.LogDebug("TFTP server appears to have started successfully")
		return nil
	}
}

func NewSafeBuffer(capacity int) *SafeBuffer {
	return &SafeBuffer{
		buffer: make([]byte, 0, capacity),
	}
}

func (b *SafeBuffer) Write(p []byte) (n int, err error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	b.buffer = append(b.buffer, p...)
	config.LogDebug("SafeBuffer: Wrote %d bytes, buffer size is now %d bytes", len(p), len(b.buffer))
	return len(p), nil
}

func (b *SafeBuffer) Bytes() []byte {
	b.mutex.RLock()
	defer b.mutex.RUnlock()
	return append([]byte(nil), b.buffer...)
}

func NewServer(externalIp net.IP) *Server {
	server := &Server{
		requests: make(map[string]chan *SafeBuffer),
	}

	ipv4 := externalIp.To4()
	if ipv4 != nil {
		server.ExternalIp = ipv4
	} else {
		server.ExternalIp = externalIp
	}

	server.Server = tftp.NewServer(nil, server.writeHandler)
	server.Server.SetTimeout(5 * time.Second)
	config.LogDebug("TFTP Server initialized with IP %s", server.ExternalIp)
	return server
}

func (s *Server) ListenAndServe(addr string) error {
	config.LogDebug("Attempting to bind TFTP server to %s", addr)
	return s.Server.ListenAndServe(addr)
}

func (s *Server) writeHandler(filename string, wt io.WriterTo) error {
	config.LogDebug("Received write request for file %s", filename)

	s.mutex.RLock()
	channel, exists := s.requests[filename]
	s.mutex.RUnlock()

	if !exists {
		config.LogDebug("Permission denied for unexpected file %s", filename)
		return errors.New("permission denied")
	}

	buf := NewSafeBuffer(4 * Mebibyte)
	byteCount, err := wt.WriteTo(buf)
	config.LogDebug("Successfully received file %s (%d bytes)", filename, byteCount)
	channel <- buf
	return err
}

func (s *Server) WaitForFile(filename string, timeout time.Duration) (*SafeBuffer, error) {
	config.LogDebug("Waiting for file %s with timeout %s", filename, timeout)

	channel := make(chan *SafeBuffer)

	s.mutex.Lock()
	s.requests[filename] = channel
	s.mutex.Unlock()

	defer func() {
		s.mutex.Lock()
		delete(s.requests, filename)
		s.mutex.Unlock()
		config.LogDebug("Channel for file %s removed from requests map", filename)
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case buffer := <-channel:
		config.LogDebug("File %s successfully received", filename)
		return buffer, nil
	case <-timer.C:
		config.LogDebug("Timeout occurred while waiting for file %s", filename)
		return nil, ErrTimeout
	}
}
