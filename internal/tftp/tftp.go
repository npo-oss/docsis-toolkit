// inspired by https://github.com/Sedl/docsis-pnm/blob/master/internal/tftp/TftpServer.go
package tftp

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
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

// FetchFile retrieves a file using the configured TFTP method and returns the file data or an error.
func FetchPNMFile(fileName string) ([]byte, error) {
	tftpServer := config.Config.DocsisToolkit.TFTPServer
	tftpMethod := config.Config.DocsisToolkit.TFTPMethod // New configuration option
	startTime := time.Now()
	var filePath string
	var fileData []byte
	var err error

	switch tftpMethod {
	case "http":
		// HTTP Method: Try to download the file via HTTP
		for {
			filePath, err = downloadTftpFile(tftpServer, fileName)
			if err == nil {
				break // Exit the loop if download is successful
			}

			if time.Since(startTime) > 60*time.Second {
				return nil, fmt.Errorf("error downloading file: %v", err)
			}

			time.Sleep(100 * time.Millisecond)
		}

		// Read file data
		fileData, err = os.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("failed to read file: %v", err)
		}

	case "local":
		// Local Method: Check every 20ms if the file has been generated in the local directory
		localFilePath := fmt.Sprintf("./pnm/%s", fileName)
		for {
			if _, err := os.Stat(localFilePath); err == nil {
				filePath = localFilePath
				break
			}

			if time.Since(startTime) > 10*time.Second {
				return nil, fmt.Errorf("file not found in local directory after 10 seconds")
			}

			time.Sleep(20 * time.Millisecond)
		}

		// Read file data
		fileData, err = os.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("failed to read file: %v", err)
		}

	case "internal":
		// Use the internal TFTP server to retrieve the file
		tftpTimeout := 100 * time.Second
		buffer, err := TFTPServerInstance.WaitForFile(fileName, tftpTimeout)
		if err != nil {
			return nil, fmt.Errorf("error waiting for file on internal TFTP server: %v", err)
		}
		fileData = buffer.Bytes() // Retrieve file data from buffer

	default:
		return nil, fmt.Errorf("invalid TFTPMethod configuration. Please use 'http', 'local', or 'internal'")
	}

	return fileData, nil
}
func downloadTftpFile(ipStr, fileName string) (string, error) {
	// Construct the URL to download the file
	url := fmt.Sprintf("http://%s/%s", ipStr, fileName)

	// Make the HTTP GET request
	response, err := http.Get(url)
	config.LogDebug("Get URL" + url)
	if err != nil {
		return "", fmt.Errorf("failed to download file from TFTP server: %v", err)
	}
	defer response.Body.Close()

	// Check if the HTTP status is OK
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected HTTP status: %s", response.Status)
	}

	// Create the destination directory if it doesn't exist
	destDir := "./pnm"
	if err := os.MkdirAll(destDir, os.ModePerm); err != nil {
		return "", fmt.Errorf("failed to create directory: %v", err)
	}

	// Construct the full path for the downloaded file
	fullPath := filepath.Join(destDir, fileName)

	// Create the file to save the downloaded content
	file, err := os.Create(fullPath)
	if err != nil {
		return "", fmt.Errorf("failed to create file: %v", err)
	}
	defer file.Close()

	// Write the content to the file
	_, err = io.Copy(file, response.Body)
	if err != nil {
		return "", fmt.Errorf("failed to save file: %v", err)
	}

	// Return the full file path
	return fullPath, nil
}
