# ═══════════════════════════════════════════════════════════════════════════════
# BANK backend — Bank (Payment Endorser REST API). No orderer role.
#
# Each org owns its OWN backend image so recipes can diverge per org. All six
# backends share ONE Go module (go.mod at backends/), so the build CONTEXT is the
# module root and only ./bank is compiled into this image.
#
# Build (from backends/):
#   docker build -t opekepe-hlf-backend-bank:latest -f bank/Dockerfile .
# ═══════════════════════════════════════════════════════════════════════════════

# ── Build stage ───────────────────────────────────────────────────────────────
FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/bank ./bank

# ── Runtime stage ─────────────────────────────────────────────────────────────
FROM alpine:3.19
# wget backs the compose healthcheck on /ready. Without it the probe fails with
# "executable file not found" and the container is marked unhealthy while serving
# perfectly — which then blocks everything that waits on it.
RUN apk upgrade --no-cache && apk add --no-cache bash wget && adduser -D -u 1000 backend
COPY --from=builder /out/bank /usr/local/bin/bank
USER backend
WORKDIR /home/backend
ENTRYPOINT ["/usr/local/bin/bank"]
