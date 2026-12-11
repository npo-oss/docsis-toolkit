FROM golang:1.27.5-bookworm AS builder
WORKDIR /app
RUN apt-get update && \
    apt-get install -y --no-install-recommends build-essential && \
    rm -rf /var/lib/apt/lists/*

RUN go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN sqlc generate && \
    go generate ./cmd/docsis-toolkit && \
    CGO_ENABLED=1 go test ./... && \
    CGO_ENABLED=1 go build -trimpath -buildvcs=false -ldflags="-s -w" -o docsis-toolkit ./cmd/docsis-toolkit && \
    mkdir -p /runtime/data/pnm

FROM gcr.io/distroless/base:nonroot

COPY --from=builder /app/docsis-toolkit /opt/docsis-toolkit
COPY --from=builder /app/frontend /opt/frontend
COPY --from=builder /app/config.yaml.example /opt/config.yaml
COPY --from=builder /app/LICENSE /app/THIRD_PARTY_NOTICES.md /opt/
COPY --from=builder --chown=65532:65532 /runtime/ /
WORKDIR /data
ENTRYPOINT ["/opt/docsis-toolkit"]
CMD ["-c", "/opt/config.yaml", "-f", "/opt/frontend"]
