# Use the official Go image as the builder
FROM golang:1.21.11-alpine AS builder

# Set the working directory inside the container
WORKDIR /app

# Copy the entire project into the container
COPY . .

# Build the Go binary
RUN apk update && apk add upx
RUN CGO_ENABLED=0 GOOS=linux go build -v -ldflags="-s -w" -o docsis-toolkit ./cmd/docsis-toolkit
RUN upx --best --lzma docsis-toolkit

# Use the distroless static image for the final build
FROM gcr.io/distroless/static:nonroot

# Create necessary directories within the container
WORKDIR /opt
COPY --from=builder /app/docsis-toolkit /opt/docsis-toolkit
COPY --from=builder /app/frontend /opt/frontend
COPY --from=builder /app/config.yaml.example /opt/config.yaml
# Set the entry point for the container
ENTRYPOINT ["/opt/docsis-toolkit"]
CMD ["-c", "/opt/config.yaml", "-f", "/opt/frontend"]
