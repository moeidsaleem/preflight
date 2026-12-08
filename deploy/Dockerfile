# syntax=docker/dockerfile:1.7
# Preflight: one image, one binary. Build context = repo root.
#   docker build -f deploy/Dockerfile -t preflight-app:dev .
# Stage 1 builds apps/web, stage 2 builds the Go API with the web dist embedded
# (build tag `webembed`; a plain `go build` without the tag works before the web exists).

ARG NODE_VERSION=22
ARG GO_VERSION=1.23

# ---------- web ----------
FROM node:${NODE_VERSION}-alpine AS web
WORKDIR /src
RUN corepack enable
# Manifests first for layer caching. Lockfile may not exist on very early commits.
COPY package.json pnpm-workspace.yaml pnpm-lock.yaml* turbo.json* ./
COPY apps/web/package.json apps/web/
COPY packages/contract/package.json packages/contract/
RUN --mount=type=cache,target=/root/.local/share/pnpm/store \
    pnpm install --frozen-lockfile=false --filter @preflight/web...
COPY packages/contract packages/contract
COPY apps/web apps/web
RUN pnpm --filter @preflight/web build

# ---------- docs (apps/docs -> dist, served by the app under /docs) ----------
FROM node:${NODE_VERSION}-alpine AS docs
WORKDIR /src
RUN corepack enable
COPY package.json pnpm-workspace.yaml pnpm-lock.yaml* turbo.json* ./
COPY apps/docs apps/docs
COPY docs docs
COPY packages packages
RUN --mount=type=cache,target=/root/.local/share/pnpm/store \
    pnpm install --frozen-lockfile=false --filter @preflight/docs... \
 && pnpm --filter @preflight/docs build

# ---------- api ----------
FROM golang:${GO_VERSION}-alpine AS api
ARG MAIN_PKG=./cmd/preflight
ARG VERSION=dev
ARG COMMIT=unknown
# Where the Go code expects the embedded dist (see apps/api web embed file).
ARG WEB_EMBED_DIR=apps/api/internal/webui/dist
WORKDIR /src
ENV CGO_ENABLED=0 GOFLAGS=-trimpath
COPY apps/api/go.mod apps/api/go.sum* apps/api/
RUN --mount=type=cache,target=/go/pkg/mod cd apps/api && go mod download
COPY apps/api apps/api
COPY --from=web /src/apps/web/dist ${WEB_EMBED_DIR}
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    cd apps/api && go build -tags webembed \
      -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
      -o /out/preflight ${MAIN_PKG}

# ---------- final ----------
FROM gcr.io/distroless/static-debian12:nonroot
LABEL org.opencontainers.image.source="https://github.com/moeidsaleem/preflight" \
      org.opencontainers.image.title="preflight-app"
COPY --from=api /out/preflight /preflight
# Static docs site, served by the app at /docs (DOCS_DIR).
COPY --from=docs /src/apps/docs/dist /srv/docs
USER 65532:65532
EXPOSE 8080
ENV HTTP_ADDR=:8080 DOCS_DIR=/srv/docs
# distroless has no shell or curl: the binary itself implements `preflight healthcheck`.
HEALTHCHECK --interval=15s --timeout=3s --start-period=20s --retries=5 \
  CMD ["/preflight", "healthcheck"]
ENTRYPOINT ["/preflight"]
CMD ["serve"]
