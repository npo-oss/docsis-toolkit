# A source build works without release artifacts. CI provides the tested
# binaries as a named build context for the multi-platform runtime.
FROM golang:1.27.5-bookworm AS binaries
WORKDIR /app
RUN go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=unknown
RUN make release && mkdir -p /out/$TARGETARCH && mv docsis-toolkit /out/$TARGETARCH/

FROM gcr.io/distroless/static-debian12:nonroot
ARG TARGETARCH
COPY --from=binaries /out/$TARGETARCH/docsis-toolkit /opt/docsis-toolkit
COPY frontend /opt/frontend
COPY config.yaml.example /opt/config.yaml
COPY LICENSE THIRD_PARTY_NOTICES.md /opt/
COPY --chown=65532:65532 pnm/.gitkeep /data/.gitkeep
WORKDIR /data
USER 65532:65532
ENTRYPOINT ["/opt/docsis-toolkit"]
CMD ["-c", "/opt/config.yaml", "-f", "/opt/frontend"]
