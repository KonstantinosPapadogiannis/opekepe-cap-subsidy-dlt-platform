# ═══════════════════════════════════════════════════════════════════════════════
# REGIONAL CADASTRE — the Region's own parcel registry (κτηματολόγιο).
#
# Build CONTEXT is external/ (the module root), NOT the repository root. That is
# deliberate and load-bearing: a repo-root context would tar deploy/organizations/
# (every private key on the machine) and deploy/org/secrets/ into a build layer.
# Keeping each plane's context inside its own Go module removes that possibility
# instead of relying on a .dockerignore staying correct forever.
#
# GOWORK=off so the image build never depends on go.work — the workspace is a
# developer convenience, and this proves the module stands alone.
#
# Build (from external/):
#   docker build -t opekepe-hlf-registry-regional:latest -f regional-cadastre/Dockerfile .
# ═══════════════════════════════════════════════════════════════════════════════

# ── Build stage ───────────────────────────────────────────────────────────────
FROM golang:1.25-alpine AS builder
ENV GOWORK=off
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/regional-cadastre ./regional-cadastre

# ── Runtime stage ─────────────────────────────────────────────────────────────
# wget comes from busybox and backs the compose healthcheck on /v1/ready; a
# distroless image would have no way to answer one, and the connector's
# depends_on: service_healthy is what enforces "the registry existed first".
FROM alpine:3.19
RUN apk upgrade --no-cache && apk add --no-cache wget && adduser -D -u 1000 registry
COPY --from=builder /out/regional-cadastre /usr/local/bin/regional-cadastre
USER registry
WORKDIR /home/registry
EXPOSE 8100
ENTRYPOINT ["/usr/local/bin/regional-cadastre"]
