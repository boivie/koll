# syntax=docker/dockerfile:1

# ---------------------------------------------------------------------------
# Web: the SPA the binary embeds (web/dist). Runs on the build platform; its
# output is the same for every target.
# ---------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM node:25-bookworm@sha256:78839ac448c23517f8eab2e8f7943d9b4f73979eb7f8bed2c73dbf72ff869e7b AS web-builder
WORKDIR /src/web

COPY web/package.json web/package-lock.json ./
# --legacy-peer-deps: openapi-typescript@7 declares a peer of typescript@^5
# while the app is on typescript@6.
RUN npm ci --no-audit --no-fund --legacy-peer-deps

COPY web/ ./
RUN npm run build

# ---------------------------------------------------------------------------
# Docs: the documentation site the binary embeds (docs/dist), based at /docs
# with every file gzipped.
# ---------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM node:25-bookworm@sha256:78839ac448c23517f8eab2e8f7943d9b4f73979eb7f8bed2c73dbf72ff869e7b AS docs-builder
WORKDIR /src/docs

COPY docs/package.json docs/package-lock.json ./
RUN npm ci --no-audit --no-fund

COPY docs/ ./
RUN npm run build:embed

# ---------------------------------------------------------------------------
# Build: pure Go (modernc SQLite), so CGO_ENABLED=0 cross-compiles on the
# build platform for either target, with no emulation. The web app and the
# docs come from their stages, never from the build context.
# ---------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.27.4-bookworm@sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34 AS go-builder
WORKDIR /src

ARG TARGETARCH
ARG VERSION=dev
ARG BUILT_AT=

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
COPY --from=web-builder /src/web/dist ./web/dist
COPY --from=docs-builder /src/docs/dist ./docs/dist
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build,sharing=locked \
    BUILT_AT="${BUILT_AT:-$(date -u +%Y-%m-%dT%H:%M:%SZ)}" && \
    CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} \
    go build -trimpath \
      -ldflags "-s -w \
        -X github.com/boivie/koll/internal/version.Version=${VERSION} \
        -X github.com/boivie/koll/internal/version.BuiltAt=${BUILT_AT}" \
      -o /out/koll ./cmd/koll \
    && mkdir -p /out/data

# ---------------------------------------------------------------------------
# Runtime: nothing but the binary, the CA certificates webhooks and ntfy over
# https need, and the data directory. Time zones are compiled into the binary.
# No RUN here, so building for another architecture needs no emulation.
# ---------------------------------------------------------------------------
FROM scratch AS runtime

ARG VERSION=dev
ARG BUILT_AT=

COPY --from=go-builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=go-builder /out/koll /usr/local/bin/koll
# Owned by the user the server runs as, so a new named volume mounted here
# starts out writable.
COPY --from=go-builder --chown=10001:10001 /out/data /var/lib/koll

USER 10001:10001
VOLUME ["/var/lib/koll"]
EXPOSE 8080

LABEL org.opencontainers.image.title="Koll" \
      org.opencontainers.image.description="Self-hosted task tracker for humans and AI agents working together" \
      org.opencontainers.image.source="https://github.com/boivie/koll" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.created="${BUILT_AT}"

ENTRYPOINT ["/usr/local/bin/koll", "serve", "--data-dir", "/var/lib/koll", "--listen", ":8080"]
