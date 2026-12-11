# Variables
BINARY_NAME=docsis-toolkit
BUILD_DIR=./cmd/docsis-toolkit

.PHONY: all build generate clean run tidy test help

# Default target
all: build

# Build the project
build: generate
	go build -trimpath -buildvcs=false -ldflags="-s -w" -o $(BINARY_NAME) $(BUILD_DIR)

generate:
	sqlc generate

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
test: generate
	go test ./...

# Help
help:
	@echo "Makefile commands:"
	@echo "  make          - Default: builds the project"
	@echo "  make build    - Build the project"
	@echo "  make generate - Generate the database Go code"
	@echo "  make clean    - Remove the built binary"
	@echo "  make run      - Build and run the application"
	@echo "  make tidy     - Tidy up the dependencies"
	@echo "  make test     - Run tests"
