# ═══════════════════════════════════════════════════════════════════════════════
# OPEKEPE Chaincodes — ONE parametric Dockerfile for EVERY CCaaS chaincode.
#
# The recipe is IDENTICAL for all chaincodes (policy, entitlement, subsidy): compile
# one package of the shared Go module and drop the static binary into a distroless
# image. The only thing that varies is WHICH package — supplied via CC_NAME.
#
# The compile happens INSIDE the image, from the checked-in vendor/ tree
# (-mod=vendor). That matters for production: every org builds its own chaincode
# containers on its own machine (CCaaS gives each peer its own chaincode server),
# and those machines belong to five different people. Requiring a matching Go
# toolchain on each of them — and network access to the module proxy — would make
# the consortium undeployable. With this, `docker` is the only prerequisite.
#
# Distroless: no shell, no package manager, no attack surface.
#   docker exec <container> /bin/sh → "OCI runtime exec failed: no such file"
# Runs as UID 65532 (nonroot). ca-certificates included in the base image.
#
# Build (context = the chaincodes/ module root — vendor/ and go.mod live there):
#   docker build \
#     --build-arg CC_NAME=entitlement-chaincode \
#     -t opekepe-hlf-entitlement-cc:1.0 \
#     chaincodes
# ═══════════════════════════════════════════════════════════════════════════════

# ── Build stage: compile one chaincode from the vendored module ───────────────
FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY . .
# Which package to compile (e.g. entitlement-chaincode). Injected by the chaincode
# build helper (deploy/lib/chaincode.sh).
ARG CC_NAME
RUN test -n "${CC_NAME}" || (echo "CC_NAME build-arg is required" >&2; exit 1)
# -mod=vendor: build strictly from vendor/, never the network. Reproducible and
# offline — the same inputs give the same binary on every org's machine.
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -mod=vendor -trimpath -ldflags="-s -w" -o /out/chaincode "./${CC_NAME}"

# ── Runtime stage ─────────────────────────────────────────────────────────────
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/chaincode /chaincode

EXPOSE 9999
ENTRYPOINT ["/chaincode"]
