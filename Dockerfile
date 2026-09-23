FROM alpine:3.21
RUN apk add --no-cache ca-certificates
COPY target/csi-provider /app/csi-provider
ENTRYPOINT ["/app/csi-provider"]
