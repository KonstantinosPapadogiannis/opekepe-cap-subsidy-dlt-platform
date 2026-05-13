FROM alpine:3.18
RUN apk add --no-cache ca-certificates
COPY entitlement-chaincode-binary /usr/local/bin/chaincode
USER 1000:1000
EXPOSE 9999
ENTRYPOINT ["/usr/local/bin/chaincode"]
