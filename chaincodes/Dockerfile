# ═══════════════════════════════════════════════════════════════════════════════
# OPEKEPE Chaincodes — ONE parametric Dockerfile for EVERY CCaaS chaincode.
#
# The recipe is IDENTICAL for all chaincodes (policy, entitlement, subsidy): take
# the pre-compiled static Go binary and drop it into a distroless image. The only
# thing that varies is WHICH binary — supplied at build time via CC_BINARY.
#
# Distroless: no shell, no package manager, no attack surface.
#   docker exec <container> /bin/sh → "OCI runtime exec failed: no such file"
# Runs as UID 65532 (nonroot). ca-certificates included in the base image.
#
# Build (context = the chaincode dir that holds <name>-chaincode-binary):
#   docker build \
#     --build-arg CC_BINARY=entitlement-chaincode-binary \
#     -f chaincodes/Dockerfile \
#     -t opekepe-hlf-entitlement-cc:1.0 \
#     chaincodes/entitlement-chaincode
# ═══════════════════════════════════════════════════════════════════════════════
FROM gcr.io/distroless/static-debian12:nonroot

# Which pre-built binary to package (e.g. entitlement-chaincode-binary). Injected
# by the chaincode build helpers (deploy/lib/chaincode.sh).
ARG CC_BINARY
COPY ${CC_BINARY} /chaincode

EXPOSE 9999
ENTRYPOINT ["/chaincode"]
