# ═══════════════════════════════════════════════════════════════════════════════
# OPEKEPE backend — Orchestrator org (REST API + chain event listener).
#
# Each org owns its OWN backend image so recipes can diverge per org. All six
# backends share ONE Go module (go.mod at backends/), so the build CONTEXT is the
# module root and only ./opekepe is compiled into this image.
#
# Build (from backends/):
#   docker build -t opekepe-hlf-backend-opekepe:latest -f opekepe/Dockerfile .
# ═══════════════════════════════════════════════════════════════════════════════

# ── Build stage ───────────────────────────────────────────────────────────────
FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/opekepe ./opekepe

# ── Runtime stage ─────────────────────────────────────────────────────────────
# Debian (not Alpine): fabric-ca-client is a glibc binary used for farmer CA registration.
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && useradd -m -u 1000 backend
COPY --from=builder /out/opekepe /usr/local/bin/opekepe
COPY --from=hyperledger/fabric-ca:1.5.12 /usr/local/bin/fabric-ca-client /usr/local/bin/fabric-ca-client
USER backend
WORKDIR /home/backend
ENTRYPOINT ["/usr/local/bin/opekepe"]
