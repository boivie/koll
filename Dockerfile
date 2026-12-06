# syntax=docker/dockerfile:1
#
# The Koll server image: the one koll binary on an empty base. Its entrypoint
# is `koll serve` on the volume /var/lib/koll, listening on :8080, so the
# arguments are the rest of serve's flags:
#
#   docker run -v koll:/var/lib/koll -p 8080:8080 <image> \
#     --public-url https://koll.example.com
#
# The same binary runs the host-side commands:
#
#   docker exec <container> koll serve backup --data-dir /var/lib/koll -o - > koll-backup.zip
#
# Build (single arch, local):
#   docker build -t koll:dev .
#
# Publish (multi-arch, as the release workflow does):
#   docker buildx build --platform linux/amd64,linux/arm64 \
#     --build-arg VERSION=v1.2.3 --build-arg BUILT_AT=$(date -u +%Y-%m-%dT%H:%M:%SZ) \
#     -t <image>:v1.2.3 --push .
#
# BUILT_AT defaults to the moment the build stage runs, which a cache hit can
# make stale; pass it when the exact minute matters.
#
# Base images are pinned by digest, with the tag beside it for reading. Go is
# go.mod's version; Node is 22 (CI's NODE_VERSION).

# ---------------------------------------------------------------------------
# Web: the SPA the binary embeds (web/dist). Runs on the build platform; its
# output is the same for every target.
# ---------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM node:22-bookworm@sha256:e13726ca604184d7a91fcacab1fc09eefd642dc28e79ac34e85540dd93b78cfb AS web-builder
WORKDIR /src/web

COPY web/package.json web/package-lock.json ./
# --legacy-peer-deps: openapi-typescript@7 declares a peer of typescript@^5
# while the app is on typescript@6.
RUN npm ci --no-audit --no-fund --legacy-peer-deps

COPY web/ ./
RUN npm run build

# ---------------------------------------------------------------------------
# Build: pure Go (modernc SQLite), so CGO_ENABLED=0 cross-compiles on the
# build platform for either target, with no emulation. The web app comes
# from the web stage, never from the build context.
# ---------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.26.11-bookworm@sha256:dc40a13b61304647ed7e5d581d246b86413dfc29d63c6d018310feb93cd98fc0 AS go-builder
WORKDIR /src

ARG TARGETARCH
ARG VERSION=dev
ARG BUILT_AT=

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .
COPY --from=web-builder /src/web/dist ./web/dist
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
