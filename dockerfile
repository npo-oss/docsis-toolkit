# Use the official Go image (Debian‑based) as the builder
FROM golang:1.22.9-bookworm AS builder

# Set the working directory inside the container
WORKDIR /app
# Install necessary packages
RUN apt-get update && \
    apt-get install -y build-essential
    #apt-get install -y upx build-essential

# Install sqlc (latest version)
RUN go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest

# Get all go packages
COPY go.mod .
COPY go.sum .
RUN go mod download

# Copy the entire project into the container
COPY . .

RUN sqlc generate
RUN CGO_ENABLED=1 GOOS=linux go build -v -ldflags="-s -w" -o docsis-toolkit ./cmd/docsis-toolkit
# No upx in bookworm (:sadface)
#RUN upx --best --lzma docsis-toolkit


# Use the distroless static image for the final build
FROM gcr.io/distroless/base:nonroot

# Create necessary directories within the container
WORKDIR /opt
COPY --from=builder /app/docsis-toolkit /opt/docsis-toolkit
COPY --from=builder /app/internal/db/schema.sql /opt/internal/db/schema.sql
COPY --from=builder /app/frontend /opt/frontend
COPY --from=builder /app/config.yaml.example /opt/config.yaml
# Set the entry point for the container
ENTRYPOINT ["/opt/docsis-toolkit"]
CMD ["-c", "/opt/config.yaml", "-f", "/opt/frontend"]
