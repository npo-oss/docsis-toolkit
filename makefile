# Variables
BINARY_NAME=docsis-toolkit
BUILD_DIR=./cmd/docsis-toolkit

# Default target
all: build

# Build the project
build:
	sqlc generate
	go build -ldflags="-s -w" -o $(BINARY_NAME) $(BUILD_DIR)

# Clean the build
clean:
	rm -f $(BINARY_NAME)

# Run the application
run: build
	./$(BINARY_NAME)

# Tidy up dependencies
tidy:
	go mod tidy

# Test the project
test:
	go test ./...

# Help
help:
	@echo "Makefile commands:"
	@echo "  make          - Default: builds the project"
	@echo "  make build    - Build the project"
	@echo "  make clean    - Remove the built binary"
	@echo "  make run      - Build and run the application"
	@echo "  make tidy     - Tidy up the dependencies"
	@echo "  make test     - Run tests"
