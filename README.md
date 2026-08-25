# Go Application Starter

A Go HTTP starter built with Chi, Turso/libSQL, sqlc, and Gomponents. The
handler, service, and persistence layers are kept separate, and the repository
includes secure server defaults, health checks, metrics, and graceful
shutdown.

## Included

- [Chi](https://github.com/go-chi/chi) routing and middleware
- Local file databases and remote [Turso](https://turso.tech/) databases
  through the libSQL database layer
- [sqlc](https://sqlc.dev/) generated, type-safe queries
- [Gomponents](https://www.gomponents.com/) HTML rendering
- Authenticated user CRUD routes with a development mock auth provider
- Request timeouts and size limits, explicit CORS headers, per-client rate
  limiting, and HTTPS 1.2 or newer
- Liveness/readiness probes, Prometheus metrics, and optional OTLP tracing
- CI, a multi-stage Docker image, and common Make targets

## Requirements

- Go 1.26.5 or newer
- `sqlc` only when regenerating database code
- Docker only when building or running the container image

## Quick Start

The example configuration uses a local `file:starter-a.db` database. The
embedded schema migrations run automatically during application startup.

```bash
cp cmd/config.toml config.toml
go run ./cmd
```

The application listens on [http://localhost:8080](http://localhost:8080).
The same startup can be run with the Makefile without copying the config:

```bash
make run
```

Enable debug logging with `-v`, or select another configuration file with
`-c`:

```bash
go run ./cmd -v -c path/to/config.toml
```

## Configuration

The included `cmd/config.toml` contains runnable local defaults:

```toml
[Server]
Port = "8080"
EnableHTTPS = false
HTTPSPort = "443"
AllowedCorsURLs = ["http://localhost:3000"]
TaskTimeOutInSeconds = 30
ReadTimeoutInSeconds = 15
WriteTimeoutInSeconds = 35
IdleTimeoutInSeconds = 60
RateLimitRequestsPerSecond = 20
RateLimitBurst = 40
ServerDomain = ""

[App]
Environment = "dev"

[Database]
TursoConnectionString = "file:starter-a.db"
```

To use Turso, set the connection string through the environment so the token
does not need to be committed:

```bash
export TURSO_CONNECTION_STRING='libsql://database-name.turso.io?authToken=token'
go run ./cmd -c cmd/config.toml
```

Supported environment overrides are:

| TOML setting | Environment variable |
| --- | --- |
| `App.Environment` | `ENVIRONMENT` |
| `Server.Port` | `SERVER_PORT` |
| `Server.EnableHTTPS` | `ENABLE_HTTPS` |
| `Server.HTTPSPort` | `HTTPS_SERVER_PORT` |
| `Server.AllowedCorsURLs` | `ALLOWED_CORS_URLS` |
| `Server.TaskTimeOutInSeconds` | `TASK_TIMEOUT_IN_SECONDS` |
| `Server.ReadTimeoutInSeconds` | `READ_TIMEOUT_IN_SECONDS` |
| `Server.WriteTimeoutInSeconds` | `WRITE_TIMEOUT_IN_SECONDS` |
| `Server.IdleTimeoutInSeconds` | `IDLE_TIMEOUT_IN_SECONDS` |
| `Server.RateLimitRequestsPerSecond` | `RATE_LIMIT_REQUESTS_PER_SECOND` |
| `Server.RateLimitBurst` | `RATE_LIMIT_BURST` |
| `Server.ServerDomain` | `SERVER_DOMAIN` |
| `Database.TursoConnectionString` | `TURSO_CONNECTION_STRING` |

When HTTPS is enabled, `ServerDomain` is required and must resolve to the
server. The HTTP and HTTPS listeners are both shut down gracefully, and the
ACME certificate cache is written under `certs/`.

## Authentication and Routes

The home page and operational endpoints are public. Every `/api/users` route
uses `auth.RequireAuth`. For local development, the wired mock provider accepts
the bearer token `test-token-1`:

```bash
curl -H 'Authorization: Bearer test-token-1' \
  'http://localhost:8080/api/users?limit=100&offset=0'
```

The mock provider and its checked-in tokens are development scaffolding, not a
production identity system. Replace `auth.NewMockProvider()` in `cmd/main.go`
with a real implementation of `auth.Servicer` before exposing the API.

| Method | Path | Authentication | Description |
| --- | --- | --- | --- |
| `GET` | `/` | No | Render the home page |
| `GET` | `/healthz` | No | Process liveness |
| `GET` | `/readyz` | No | Database readiness |
| `GET` | `/metrics` | No | Prometheus-compatible metrics |
| `GET` | `/api/users?limit=100&offset=0` | Bearer/session | List users |
| `POST` | `/api/users` | Bearer/session | Create a user |
| `GET` | `/api/users/{id}` | Bearer/session | Get a user |
| `PUT` | `/api/users/{id}` | Bearer/session | Update a user |
| `DELETE` | `/api/users/{id}` | Bearer/session | Delete a user |

Create and update requests accept JSON with `username` and `email` fields. The
request body is capped at 1 MiB. Duplicate usernames or emails return `409
Conflict`, and deleting a missing user returns `404 Not Found`.

## Operations and Observability

User-facing routes use a per-client in-memory token bucket. Health, readiness,
and metrics remain available during traffic spikes. Behind a reverse proxy,
rate-limit at the edge or change the client-key logic to trust only that
proxy's forwarding headers.

Prometheus can scrape `/metrics`. Restrict it at the network or reverse-proxy
layer if operational data should not be public.

OTLP/HTTP trace export is disabled by default. Enable it with standard
OpenTelemetry environment variables:

```bash
export OTEL_TRACES_EXPORTER=otlp
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
```

The application samples 10% of new root traces while preserving parent
sampling decisions. Request logs include trace and span IDs when available.

## Development

```bash
make test       # go test ./...
make vet        # go vet ./...
make build      # bin/starter-a
make generate   # sqlc generate
make docker-build
```

After changing `internal/database/schema/` or
`internal/database/queries/`, run `make generate` and commit the regenerated
repository files.

```text
HTTP request -> handler -> service -> sqlc repository -> libSQL/Turso
```

- `internal/app/` assembles shared dependencies and owns their lifecycle.
- `internal/service/` contains transport-independent business logic.
- `internal/handlers/http/` adapts HTTP requests and responses.
- `internal/routes/` maps endpoints and applies route-level middleware.
- `internal/database/` owns connections, embedded migrations, and generated
  queries.
- `internal/auth/` contains the auth contract, middleware, and mock provider.
- `internal/ui/` contains Gomponents views.

## Docker

```bash
docker build -t starter-a .
docker run --rm -p 8080:8080 -v starter-a-data:/data starter-a
```

The image runs as an unprivileged user and stores the default local database in
the `/data` volume.

## License

This project is available under the [MIT License](LICENSE).
