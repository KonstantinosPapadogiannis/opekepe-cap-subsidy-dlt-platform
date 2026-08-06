# ═══════════════════════════════════════════════════════════════════════════════
# OPEKEPE Chaincodes — ONE parametric Dockerfile for EVERY CCaaS chaincode.
#
# The recipe is IDENTICAL for all chaincodes (policy, entitlement, subsidy): compile
# one package of the shared Go module and drop the static binary into a distroless
# image. The only thing that varies is WHICH package — supplied via CC_NAME.
#
# The compile happens INSIDE the image. That matters for production: every org
# builds its own chaincode containers on its own machine (CCaaS gives each peer its
# own chaincode server), and those machines belong to different people. Requiring a
# matching Go toolchain on each of them would make the consortium undeployable.
# With this, `docker` is the only prerequisite.
#
# Dependencies come from go.mod + go.sum (both committed), exactly like
# backends/Dockerfile — NOT from a vendor/ tree. vendor/ is gitignored here
# (`**/vendor/`), so a fresh clone has none; building with -mod=vendor only ever
# worked on machines that happened to keep a local copy from earlier dev work, and
# failed on every clean checkout. go.sum still pins and verifies every module hash,
# so the build stays reproducible — it just needs the network once per machine.
#
# -mod=mod is explicit rather than implied: Go auto-switches to -mod=vendor as soon
# as it sees vendor/modules.txt, so a developer machine with a stale vendor dir
# would silently take a different path than a clean one. .dockerignore keeps vendor
# out of the context too, belt and braces.
#
# Distroless: no shell, no package manager, no attack surface.
#   docker exec <container> /bin/sh → "OCI runtime exec failed: no such file"
# Runs as UID 65532 (nonroot). ca-certificates included in the base image.
#
# Build (context = the chaincodes/ module root — go.mod and go.sum live there):
#   docker build \
#     --build-arg CC_NAME=entitlement-chaincode \
#     -t opekepe-hlf-entitlement-cc:1.0 \
#     chaincodes
# ═══════════════════════════════════════════════════════════════════════════════

# ── Build stage: compile one chaincode from the shared module ─────────────────
FROM golang:1.25-alpine AS builder
WORKDIR /src
# Dependencies first, so all three chaincode images share one cached download.
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Which package to compile (e.g. entitlement-chaincode). Injected by the chaincode
# build helper (deploy/lib/chaincode.sh).
ARG CC_NAME
RUN test -n "${CC_NAME}" || (echo "CC_NAME build-arg is required" >&2; exit 1)
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -mod=mod -trimpath -ldflags="-s -w" -o /out/chaincode "./${CC_NAME}"

# ── Runtime stage ─────────────────────────────────────────────────────────────
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/chaincode /chaincode

EXPOSE 9999
ENTRYPOINT ["/chaincode"]
