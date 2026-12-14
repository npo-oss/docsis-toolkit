# Variables
BINARY_NAME=docsis-toolkit
BUILD_DIR=./cmd/docsis-toolkit
VERSION ?= dev
COMMIT ?= unknown
API = github.com/npo-oss/docsis-toolkit/internal/api
LDFLAGS = -s -w -X $(API).version=$(VERSION) -X $(API).commit=$(COMMIT)

.PHONY: all build release generate clean run tidy test sec help

# Default target
all: build

# Build the project
build: generate
	go build -trimpath -ldflags '$(LDFLAGS)' -o $(BINARY_NAME) $(BUILD_DIR)

# Static Linux binary for release archives: runs on any distribution regardless of its glibc.
# Needs a static libc (libc6-dev on Debian/Ubuntu, glibc-static on RHEL).
release: generate
	CGO_ENABLED=1 go build -trimpath -tags "netgo osusergo sqlite_omit_load_extension" \
		-ldflags '$(LDFLAGS) -linkmode external -extldflags "-static"' -o $(BINARY_NAME) $(BUILD_DIR)

generate:
	sqlc generate
	go generate ./cmd/docsis-toolkit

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
	node --test test/frontend/*.test.mjs

# Security checks (gosec v2.30.0, govulncheck v1.11.0). Generated sqlc code is excluded;
# remaining false positives carry a "#nosec <rule> -- reason" comment.
sec: generate
	gosec -quiet -exclude-generated ./...
	govulncheck ./...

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
	@echo "  make sec      - Run gosec and govulncheck"
