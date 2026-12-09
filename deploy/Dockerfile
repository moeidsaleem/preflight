# syntax=docker/dockerfile:1.7
# Preflight: one image, one binary. Build context = repo root.
#   docker build -f deploy/Dockerfile -t preflight-app:dev .
# Stage 1 builds apps/web, stage 2 builds the Go API with the web dist embedded
# (core: if internal/webdist uses a build tag, set it via GO_TAGS; default `webembed`).

ARG NODE_VERSION=22
ARG GO_VERSION=1.26
ARG PNPM_VERSION=9.15.9

# ---------- docs (Astro Starlight, own lockfile; Mermaid SVGs are committed so no browser is needed) ----------
FROM --platform=$BUILDPLATFORM node:${NODE_VERSION}-alpine AS docs
ARG PNPM_VERSION
WORKDIR /src
RUN corepack enable && corepack prepare pnpm@${PNPM_VERSION} --activate
COPY apps/docs/package.json apps/docs/pnpm-lock.yaml* apps/docs/
RUN --mount=type=cache,target=/root/.local/share/pnpm/store cd apps/docs && pnpm install --frozen-lockfile --ignore-workspace
COPY docs docs
COPY packages packages
COPY apps/docs apps/docs
RUN cd apps/docs && pnpm run build:site

# ---------- web ----------
FROM --platform=$BUILDPLATFORM node:${NODE_VERSION}-alpine AS js
ARG PNPM_VERSION
WORKDIR /src
RUN corepack enable && corepack prepare pnpm@${PNPM_VERSION} --activate
COPY package.json pnpm-workspace.yaml pnpm-lock.yaml* turbo.json* tsconfig*.json ./
COPY packages packages
RUN --mount=type=bind,source=apps,target=/mnt/apps \
    --mount=type=cache,target=/root/.local/share/pnpm/store \
    mkdir -p apps/web; \
    if [ -f /mnt/apps/web/package.json ]; then \
      cp -r /mnt/apps/web/. apps/web/ && pnpm install --frozen-lockfile --filter "@preflight/web..." && pnpm --filter "@preflight/web" build; \
    else mkdir -p apps/web/dist; fi

# ---------- api ----------
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-alpine AS api
ARG TARGETOS
ARG TARGETARCH
ARG MAIN_PKG=./cmd/api
ARG GO_TAGS=webembed
# Where the Go code expects the embedded dist (see apps/api web embed file).
ARG WEB_EMBED_DIR=apps/api/internal/webdist/dist
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-trimpath GOOS=${TARGETOS} GOARCH=${TARGETARCH}
COPY apps/api/go.mod apps/api/go.sum* apps/api/
RUN --mount=type=cache,target=/go/pkg/mod cd apps/api && go mod download && go mod verify
COPY apps/api apps/api
COPY --from=js /src/apps/web/dist ${WEB_EMBED_DIR}
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    cd apps/api && go build -tags "${GO_TAGS}" \
      -ldflags "-s -w" \
      -o /out/preflight ${MAIN_PKG}

# ---------- final ----------
FROM alpine:3.20
LABEL org.opencontainers.image.source="https://github.com/moeidsaleem/preflight" \
      org.opencontainers.image.title="preflight-app"
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S -g 10001 preflight && adduser -S -u 10001 -G preflight preflight \
 && mkdir -p /data/storage /data/anchors /srv/docs && chown -R preflight:preflight /data
COPY --from=api /out/preflight /usr/local/bin/preflight
# Static docs site, served by the app at /docs (DOCS_DIR).
COPY --from=docs /src/apps/docs/dist /srv/docs
USER preflight
EXPOSE 8080
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILT_AT=unknown
ENV ADDR=:8080 DOCS_DIR=/srv/docs STORAGE_DIR=/data/storage APP_VERSION=${VERSION} APP_COMMIT=${COMMIT} APP_BUILT_AT=${BUILT_AT}
VOLUME /data/storage
HEALTHCHECK --interval=15s --timeout=3s --start-period=20s --retries=5 \
  CMD wget -qO- http://127.0.0.1:8080/livez >/dev/null || exit 1
ENTRYPOINT ["preflight"]
