# ═══════════════════════════════════════════════════════════════════════════════
# AADE backend — ΑΑΔΕ / Tax Authority (Tax Validation Endorser REST API).
#
# Each org owns its OWN backend image so recipes can diverge per org. All six
# backends share ONE Go module (go.mod at backends/), so the build CONTEXT is the
# module root and only ./aade is compiled into this image.
#
# Build (from backends/):
#   docker build -t opekepe-hlf-backend-aade:latest -f aade/Dockerfile .
# ═══════════════════════════════════════════════════════════════════════════════

# ── Build stage ───────────────────────────────────────────────────────────────
FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/aade ./aade

# ── Runtime stage ─────────────────────────────────────────────────────────────
FROM alpine:3.19
RUN apk upgrade --no-cache && apk add --no-cache bash && adduser -D -u 1000 backend
COPY --from=builder /out/aade /usr/local/bin/aade
USER backend
WORKDIR /home/backend
ENTRYPOINT ["/usr/local/bin/aade"]
