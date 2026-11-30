# Keep in step with the go directive in go.mod.
ARG GO_VERSION=1.26.11
FROM golang:${GO_VERSION}-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/starter-b ./cmd

FROM alpine:3.22

RUN apk add --no-cache ca-certificates \
    && addgroup -S starter \
    && adduser -S -G starter starter \
    && mkdir -p /app/certs /data \
    && chown -R starter:starter /app /data

WORKDIR /app
COPY --from=build --chown=starter:starter /out/starter-b /app/starter-b
COPY --chown=starter:starter cmd/config.toml /app/config.toml
COPY --chmod=755 docker/entrypoint.sh /app/entrypoint.sh

ENV TURSO_CONNECTION_STRING=file:/data/starter-b.db
# The bundled config.toml carries local-development defaults; images are prod.
ENV ENVIRONMENT=prod

USER starter
VOLUME ["/data"]
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD xargs -0 /app/starter-b --healthcheck < /tmp/server-startup.args

ENTRYPOINT ["/app/entrypoint.sh"]
CMD ["-c", "/app/config.toml"]
