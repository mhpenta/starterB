FROM golang:1.26.5-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/starter-a ./cmd

FROM alpine:3.22

RUN apk add --no-cache ca-certificates \
    && addgroup -S starter \
    && adduser -S -G starter starter \
    && mkdir -p /app/certs /data \
    && chown -R starter:starter /app /data

WORKDIR /app
COPY --from=build --chown=starter:starter /out/starter-a /app/starter-a
COPY --chown=starter:starter cmd/config.toml /app/config.toml

ENV TURSO_CONNECTION_STRING=file:/data/starter-a.db

USER starter
VOLUME ["/data"]
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -q -O - http://127.0.0.1:8080/healthz >/dev/null || exit 1

ENTRYPOINT ["/app/starter-a"]
CMD ["-c", "/app/config.toml"]
