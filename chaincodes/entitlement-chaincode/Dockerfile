# Distroless: no shell, no package manager, no attack surface.
# docker exec <container> /bin/sh → "OCI runtime exec failed: no such file"
# Runs as UID 65532 (nonroot). ca-certificates included in base image.
FROM gcr.io/distroless/static-debian12:nonroot
COPY entitlement-chaincode-binary /chaincode
EXPOSE 9999
ENTRYPOINT ["/chaincode"]
