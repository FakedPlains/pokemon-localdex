# ==============================================================================
# Stage 1: Build Go Backend API Binary (Pure Go, CGO_ENABLED=0)
# Build context: ./backend
#   docker build -f backend/Dockerfile -t pokemon-localdex-api ./backend
# ==============================================================================
FROM golang:1.25-alpine AS go-builder

WORKDIR /src/backend

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/localdex-api ./cmd/api

# ==============================================================================
# Stage 2: Minimal Production Runtime Image (API Only)
# ==============================================================================
FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata curl

WORKDIR /app

COPY --from=go-builder /out/localdex-api /usr/local/bin/localdex-api

ENV HOST=0.0.0.0 \
    PORT=3030 \
    DATABASE_URL=postgres://localdex:localdex@db:5432/localdex?sslmode=disable&TimeZone=Asia/Shanghai \
    IMAGE_CACHE_DIR=/app/data/cache/images \
    ALLOWED_ORIGINS=* \
    TZ=Asia/Shanghai

RUN mkdir -p /app/data/cache/images

VOLUME ["/app/data"]

EXPOSE 3030

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD curl -fsS http://127.0.0.1:${PORT}/api/health || exit 1

ENTRYPOINT ["/usr/local/bin/localdex-api"]
