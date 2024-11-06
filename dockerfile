# Use the official Go image as the builder
FROM golang:1.21.11 AS builder

# Set the working directory inside the container
WORKDIR /app

# Copy the entire project into the container
COPY . .

# Build the Go binary
RUN CGO_ENABLED=0 GOOS=linux go build -v -o docsis-toolkit ./cmd/docsis-toolkit

# Use a minimal base image for the final build
FROM alpine:latest

# Create the necessary directories for frontend and PNM data
RUN mkdir -p /opt/frontend /opt/pnm

# Copy the compiled Go binary from the builder stage
COPY --from=builder /app/docsis-toolkit /opt/docsis-toolkit

# Copy the frontend files into the /opt/frontend directory
COPY --from=builder /app/frontend /opt/frontend

# Copy the example config file to /opt/config.yaml
COPY --from=builder /app/config.yaml.example /opt/config.yaml

# Copy any PNM data or configurations (if applicable) into the /opt/pnm directory
# If you have any specific PNM files to copy, add the following line:
# COPY --from=builder /app/path_to_pnm_files /opt/pnm

# Set the entry point for the container
ENTRYPOINT ["/opt/docsis-toolkit"]
CMD ["-c", "/opt/config.yaml", "-f", "/opt/frontend"]
