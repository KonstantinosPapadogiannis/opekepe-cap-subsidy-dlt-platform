# ═══════════════════════════════════════════════════════════════════════════════
# OPEKEPE Backends — Multi-stage Dockerfile
#
# Builds all six consortium backend services (opekepe, aade, regional, ministry,
# bank, euobserver) as static Go binaries and packages them into a minimal Alpine
# runtime. euobserver is a read-only audit node (no endorsement, no writes).
#
# Each container instance runs ONE service, selected by the BACKEND_SERVICE env
# var (e.g. BACKEND_SERVICE=opekepe).
#
# Build:
#   docker build -t opekepe-hlf-backends:latest ./backends
#
# Run (example — normally launched via docker-compose):
#   docker run --rm -e BACKEND_SERVICE=aade opekepe-hlf-backends:latest
# ═══════════════════════════════════════════════════════════════════════════════

# ── Build stage ───────────────────────────────────────────────────────────────
FROM golang:1.21-alpine AS builder

WORKDIR /src

# Cache module downloads
COPY go.mod go.sum ./
RUN go mod download

# Copy source and build all six service binaries
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/opekepe  ./opekepe  && \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/aade     ./aade     && \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/regional ./regional && \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/ministry   ./ministry && \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/bank       ./bank && \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/euobserver ./euobserver

# ── Runtime stage ─────────────────────────────────────────────────────────────
FROM alpine:3.19

# Install bash for easier container inspection/debugging
RUN apk add --no-cache bash

# Non-root user for security
RUN adduser -D -u 1000 backend

COPY --from=builder /out/ /usr/local/bin/

USER backend
WORKDIR /home/backend

# BACKEND_SERVICE selects which binary to run (opekepe|aade|regional|ministry|bank|euobserver)
ENV BACKEND_SERVICE=opekepe

ENTRYPOINT ["sh", "-c", "exec /usr/local/bin/${BACKEND_SERVICE}"]
