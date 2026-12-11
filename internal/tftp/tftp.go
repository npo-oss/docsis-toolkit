package tftp

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"docsis-toolkit/config"
)

// FetchFile retrieves a file using the configured TFTP method and returns the file data or an error.
func FetchPNMFile(fileName string) (fileData []byte, err error) {
	tftpServer := config.Config.DocsisToolkit.TFTPServer
	tftpMethod := config.Config.DocsisToolkit.TFTPMethod // New configuration option
	startTime := time.Now()
	start := time.Now()
	var filePath string

	defer func() {
		observeFetchMetrics(tftpMethod, len(fileData), time.Since(start), err)
	}()

	switch tftpMethod {
	case "http":
		for {
			filePath, err = downloadTftpFile(tftpServer, fileName)
			if err == nil {
				break
			}

			if time.Since(startTime) > 60*time.Second {
				return nil, fmt.Errorf("error downloading file: %v", err)
			}

			time.Sleep(100 * time.Millisecond)
		}

		fileData, err = os.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("failed to read file: %v", err)
		}

	case "local":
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

		fileData, err = os.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("failed to read file: %v", err)
		}

	case "internal":
		tftpTimeout := 100 * time.Second
		fileData, err = captures.wait(fileName, tftpTimeout)
		if err != nil {
			return nil, fmt.Errorf("error waiting for file on internal TFTP server: %w", err)
		}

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
	config.LogDebug("PNM download URL: %s", url)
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
