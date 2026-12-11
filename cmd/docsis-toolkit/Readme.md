# CMD - DOCSIS Toolkit

This folder contains the main entry point of the DOCSIS Toolkit application.

## Files
- `main.go`: The main executable for the DOCSIS Toolkit, handling flags, server startup and routing.
- `licenses.go`, `genlicenses.go`: embed the license texts printed by `--licenses` (`go generate`, run by `make generate`).

## Running
From the project root, run `make generate` once, then `go run ./cmd/docsis-toolkit -c config.yaml -f frontend`, or use `make run`.
