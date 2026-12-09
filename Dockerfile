# Canvi in a container, for a host whose only way in is a reverse proxy. One
# static binary, one folder of data, and a user whose ids match the files it
# writes: 1000:1000 is the first person on a normal Linux machine.

FROM golang:1.25-alpine AS builder
WORKDIR /src/canvi
COPY canvi/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/canvi .

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -g 1000 canvi \
 && adduser -D -u 1000 -G canvi -h /data canvi \
 && mkdir -p /data \
 && chown 1000:1000 /data
COPY --from=builder /out/canvi /usr/local/bin/canvi

USER 1000:1000
VOLUME ["/data"]
EXPOSE 7070

# The server holds no session: if the port answers, the data folder is open.
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD nc -z 127.0.0.1 7070 || exit 1

ENTRYPOINT ["/usr/local/bin/canvi"]
CMD ["serve", "--data", "/data", "--addr", "0.0.0.0:7070", "--trust-proxy"]
