# DOCSIS Toolkit

DOCSIS Toolkit provides plant monitoring and troubleshooting workflows for DOCSIS cable environments. It talks to CMTSs and cable modems over SNMP, orchestrates proactive network maintenance captures, and serves the collected data over a web UI and REST API.

## What You Can Do
- Discover modems per CMTS and keep a local inventory up to date.
- Inspect live modem status, RF statistics, MER, and pre-equalisation values.
- Trigger spectrum and constellation captures via the embedded TFTP server.
- Expose metrics to Prometheus for operational alerting.

## Prerequisites
- Go 1.21 or newer (build target).
- SQLite 3 (embedded DB file stored alongside the binary).
- SNMP reachability to CMTSs and modems listed in your configuration.
- Optional: systemd service or container runtime if you plan to deploy long-running.

## Installation
```bash
# Clone the repository
cd ~/docsis-toolkit

# Build the binary (uses go build under the hood)
make build

# Or build directly
GOOS=linux GOARCH=amd64 go build -o bin/docsis-toolkit ./cmd/docsis-toolkit

# Build a container image (Dockerfile included in the repo)
docker build -t docsis-toolkit:latest .
```
The default build drops the executable at `./bin/docsis-toolkit`.

## Configuration
1. Copy the sample file and adjust values:
   ```bash
   cp config.yaml.example config.yaml
   ```
2. Populate the following sections:
   - `docsis-toolkit`: global runtime settings (HTTP port, nameservers, TFTP mode, discovery cadence).
   - `default`: baseline SNMP profile applied to every CMTS unless overridden.
   - `cmts`: map of CMTS hostnames to SNMP credentials; keys are normalised to lowercase.
   - `modem-firmware`: optional catalogue used by firmware endpoints to recommend images.
3. Enable verbose logging by exporting `DEBUG=true` before starting the binary if you need additional insight.

Refer to `docs/backend.md` for a detailed explanation of every field and how they tie into runtime behaviour.

## Running the Server
```bash
./bin/docsis-toolkit \
  -c config.yaml \
  -f frontend \
  --web.listen-address=:8080 \
  --web.config=web.yml
```
- `-c` points to the configuration file.
- `-f` sets the path for static assets. Disable frontend serving by setting `docsis-toolkit.serve-frontend: false` in the config.
- `--web.listen-address` overrides the `docsis-toolkit.http-port` configuration value when provided.
- `--web.config` points to a [Prometheus exporter-toolkit](https://github.com/prometheus/exporter-toolkit) web configuration file (sample: `web-config.example.yml`) enabling TLS, basic auth, extra headers, etc.
- `--web.config-metrics-only` restricts exporter-toolkit authentication/TLS to `/metrics` while serving the API and optional frontend on the `docsis-toolkit.http-port` without additional wrapping.

The process starts a collector loop immediately, serves API endpoints (including `/metrics`), and optionally exposes the React frontend.
If you set `--web.config-metrics-only`, the exporter-toolkit configuration (TLS/basic auth) applies only to the `/metrics` endpoint. The API and optional frontend remain on the `docsis-toolkit.http-port` using standard HTTP. When no `--web.listen-address` is provided in this mode, metrics default to port 9090.


### Running in Docker
```bash
docker run --rm \
  -p 8080:8080 \
  -v $(pwd)/config.yaml:/app/config.yaml:ro \
  -v $(pwd)/docsis-toolkit.db:/app/docsis-toolkit.db \
  docsis-toolkit:latest \
  ./docsis-toolkit -c /app/config.yaml -f /app/frontend
```
- Mount your configuration (and database for persistence) into the container.
- Adjust the published port to match the `http-port` you configured.
- Add `-v $(pwd)/pnm:/app/pnm` when using the `local` TFTP method so uploads are discoverable inside the container.

## Verifying Your Setup
- Check logs for successful config load and CMTS collection messages.
- Hit the health endpoints:
  ```bash
  curl -i http://localhost:8080/metrics
  curl -i http://localhost:8080/api/cmts/<hostname>/status
  ```
- Inspect the SQLite file `docsis-toolkit.db` to confirm tables contain modem or channel entries after the first collection pass.

## Working with TFTP
| Method     | When to Use                                  | Behaviour |
|------------|----------------------------------------------|-----------|
| `internal` | You want docsis-toolkit to receive PNM files | Starts an embedded UDP server on port 69; only whitelisted filenames from handlers are accepted. |
| `local`    | Another process drops files into `./pnm`      | Handlers read files from disk without using the network. |
| `http`     | CMTS/modems upload to an external TFTP/HTTP gateway | Toolkit downloads artefacts via HTTP GET before parsing. |

When using the internal server, ensure `docsis-toolkit.tftp-server` reflects the public IP that modems can reach.

## REST API Snapshot
All API endpoints live under `/api`:
- `/api/modem/<id>/status` – modem status and last-known CMTS location.
- `/api/modem/<id>/spectrum?force_tftp=true` – capture downstream spectrum data.
- `/api/cmts/<hostname>/status` – CMTS uptime and modem counts by registration state.

For a deeper walk-through, including response schemas, refer to `docs/backend.md`.

## Project Structure
- `cmd/`: main application entry point.
- `config/`: configuration loader and helpers.
- `internal/`: all backend packages (collectors, SNMP, TFTP, database, handlers).
- `internal/api`: HTTP routers for modem and CMTS namespaces.
- `frontend/`: web UI assets (optional runtime component).
- `docs/`: supplemental documentation.
- `Makefile`: build, clean, and helper commands.

## Development Tips
- Run `go fmt ./...` before committing changes.
- Use `go test ./...` to validate collectors, parsers, and helper packages.
- Regenerate SQLC artefacts with `sqlc generate` after modifying database queries.
- When extending handlers, update package-level docs and `docs/backend.md` to keep the documentation authoritative.

## Further Reading
- Backend internals and API flows: `docs/backend.md`
- Configuration field reference and operational notes: `docs/backend.md#configuration-reference`

Happy troubleshooting!
## Frontend (Bootstrap 5)
- Location: `frontend/` (served when `-f frontend` or `docsis-toolkit.serve-frontend: true`).
- Stack: Bootstrap 5.3 (CSS + `bootstrap.bundle.min.js`), Bootstrap Icons, vanilla JS (no jQuery).
- Conventions:
  - Use Bootstrap utilities for layout (`d-flex`, `gap-*`, `row`/`col-*`); avoid legacy BS4 classes.
  - Use `data-bs-*` attributes for components (tabs, dropdowns, offcanvas).
  - Prefer Bootstrap Icons (`<i class="bi bi-*"></i>`) for glyphs.
  - Show loading states via shared helpers in `js/core/modem.js`:
    - `modemUi.loadStatus(...)` renders table skeletons while fetching.
    - `modemUi.showSpinner(container)` shows a placeholder skeleton for `.chart-container`.
  - Build page markup with `js/main.js` page config; feature logic sits in `js/*.js` files per page.
  - Charts: uPlot is used for interactive plots (e.g., Rolloff Explorer) with a touch‑friendly range selector.

### Updating vendor assets
- Replace `frontend/css/bootstrap.min.css` and `frontend/js/bootstrap.bundle.min.js` with new versions as needed.
- Bootstrap Icons are local (`frontend/css/bootstrap-icons.min.css` + `frontend/fonts/*`). Ensure font URLs in the CSS point to `../fonts/...`.
