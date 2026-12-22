# Stage 1: Build Frontend PWA
FROM --platform=$BUILDPLATFORM node:22-alpine AS frontend-builder
WORKDIR /app/frontend
COPY frontend/package.json frontend/package-lock.json* ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# Stage 2: Build Go Backend (pure Go modernc.org/sqlite, CGO_ENABLED=0)
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS backend-builder
WORKDIR /app/backend
COPY backend/go.mod backend/go.sum* ./
RUN go mod download
COPY backend/ ./
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG OBOL_VERSION=dev
ARG OBOL_COMMIT=unknown
ARG OBOL_BUILT_AT=
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath \
  -ldflags="-s -w -X github.com/avpdev/obol/internal/buildinfo.Version=${OBOL_VERSION} -X github.com/avpdev/obol/internal/buildinfo.Commit=${OBOL_COMMIT} -X github.com/avpdev/obol/internal/buildinfo.BuiltAt=${OBOL_BUILT_AT}" \
  -o /out/obol ./cmd/obol

# Stage 3: Minimal Production Runtime
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S obol \
 && adduser -S -G obol -h /srv/obol obol \
 && mkdir -p /data /srv/obol/dist \
 && chown -R obol:obol /data /srv/obol

COPY --from=backend-builder /out/obol /usr/local/bin/obol
COPY --from=frontend-builder /app/frontend/dist /srv/obol/dist

ENV OBOL_ADDR=":8080" \
    OBOL_DB_PATH="/data/obol.sqlite" \
    OBOL_STATIC_DIR="/srv/obol/dist" \
    TZ="Europe/Moscow"

WORKDIR /srv/obol
EXPOSE 8080
VOLUME ["/data"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/api/health >/dev/null || exit 1

USER obol
ENTRYPOINT ["/usr/local/bin/obol"]
