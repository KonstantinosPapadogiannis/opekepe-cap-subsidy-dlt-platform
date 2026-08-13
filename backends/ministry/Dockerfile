# ═══════════════════════════════════════════════════════════════════════════════
# MINISTRY backend — Ministry of Rural Development (Endorser REST API).
#
# Each org owns its OWN backend image so recipes can diverge per org. All six
# backends share ONE Go module (go.mod at backends/), so the build CONTEXT is the
# module root and only ./ministry is compiled into this image.
#
# Build (from backends/):
#   docker build -t opekepe-hlf-backend-ministry:latest -f ministry/Dockerfile .
# ═══════════════════════════════════════════════════════════════════════════════

# ── Build stage ───────────────────────────────────────────────────────────────
FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/ministry ./ministry

# ── Runtime stage ─────────────────────────────────────────────────────────────
FROM alpine:3.19
# wget backs the compose healthcheck on /ready. Without it the probe fails with
# "executable file not found" and the container is marked unhealthy while serving
# perfectly — which then blocks everything that waits on it.
RUN apk upgrade --no-cache && apk add --no-cache bash wget && adduser -D -u 1000 backend
COPY --from=builder /out/ministry /usr/local/bin/ministry
USER backend
WORKDIR /home/backend
ENTRYPOINT ["/usr/local/bin/ministry"]
