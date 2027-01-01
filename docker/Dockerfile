# syntax=docker/dockerfile:1

# Build the SvelteKit SPA from source so the image never ships a stale embed.
# Run the frontend build on the build platform; Vite's native tooling crashes
# under QEMU when cross-building the arm64 image.
FROM --platform=$BUILDPLATFORM node:26-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json web/.npmrc ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# Build stage: static binary, no CGO (SQLite driver is pure Go).
# Cross-compile for the target platform instead of running Go under QEMU.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
WORKDIR /src
ARG VERSION=dev
ARG TARGETOS=linux
ARG TARGETARCH=amd64
COPY server/go.mod server/go.sum ./server/
RUN cd server && go mod download
COPY server/ ./server/
COPY --from=web /src/web/build/. ./server/internal/webui/dist/
RUN cd server && CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build \
      -trimpath \
      -ldflags="-s -w -X github.com/caleblewallen/lewnotes/server/internal/version.Version=${VERSION}" \
      -o /out/lewnotes-core ./cmd/lewnotes-core
# Prepare a writable data directory for the nonroot user (distroless has no shell).
RUN mkdir -p /out/data && chown 65532:65532 /out/data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/lewnotes-core /usr/local/bin/lewnotes-core
COPY --from=build --chown=nonroot:nonroot /out/data /data

ENV LEWNOTES_LISTEN=:8080 \
    LEWNOTES_VAULT=/data/vault \
    LEWNOTES_DATA_DIR=/data \
    LEWNOTES_WEB=true

EXPOSE 8080
VOLUME ["/data"]
USER nonroot:nonroot

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD ["/usr/local/bin/lewnotes-core", "-healthcheck", "-listen", ":8080"]

ENTRYPOINT ["/usr/local/bin/lewnotes-core"]
