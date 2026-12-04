# syntax=docker/dockerfile:1

FROM golang:1.26.0-alpine AS go-builder

WORKDIR /src
ENV GOTOOLCHAIN=local \
    CGO_ENABLED=0 \
    GOOS=linux \
    GOPROXY=https://goproxy.cn \
    GOFLAGS=-mod=readonly

# Keep dependency downloads cached until go.mod or go.sum changes.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY . .
RUN go tool templ generate
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    mkdir -p /out && go build -trimpath -buildvcs=false -ldflags="-s -w" -o /out/avan ./cmd/server

FROM node:22-alpine AS css-builder

WORKDIR /src
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm \
    npm ci

COPY public/ ./public/
COPY views/ ./views/
RUN npm run build

FROM alpine:latest AS runtime

RUN APK_VER="$(cut -d. -f1-2 /etc/alpine-release)" && \
    printf '%s\n' \
      "http://mirror-linux.runflare.com/alpine/v${APK_VER}/main" \
      "http://mirror-linux.runflare.com/alpine/v${APK_VER}/community" \
      > /etc/apk/repositories && \
    apk add --no-cache ca-certificates tzdata && \
    update-ca-certificates && \
    mkdir -p /var/log/avan && chown 10001:10001 /var/log/avan

WORKDIR /avan
COPY --from=go-builder --chown=10001:10001 /out/avan ./avan
COPY --from=go-builder --chown=10001:10001 /src/internal/db/migrations/postgresql/ ./internal/db/migrations/postgresql/
COPY --from=css-builder --chown=10001:10001 /src/public/ ./public/
COPY --from=go-builder /src/config/config.dokploy.yml /etc/config.yaml

ENV RUNNING_MODE=both
USER 10001:10001
ENTRYPOINT ["/bin/sh", "-c", "exec /avan/avan --running-mode=\"${RUNNING_MODE:-both}\""]
