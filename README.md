# Starter B

Starter B is the MCP-enabled companion to [Starter A](https://github.com/mhpenta/starterA). It keeps the same Go web application and adds a production-minded Model Context Protocol server built with the official [Go MCP SDK](https://github.com/modelcontextprotocol/go-sdk).

It provides application infrastructure with no sample domain model, CRUD endpoints, or MCP tools.

## Included

- Chi HTTP routing and middleware
- Local libSQL/SQLite and remote Turso support
- sqlc configuration ready for application queries
- Gomponents HTML rendering
- Authentication middleware and authenticated MCP HTTP transport
- Official Go MCP SDK v1.7.0
- MCP over stdio or stateless Streamable HTTP
- Request limits, origin protection, graceful shutdown, health checks, metrics, and optional OTLP tracing
- CI plus separate web and MCP container images

## Requirements

- Go 1.26.5 or newer
- `sqlc` only when regenerating database code
- Docker only when building or running container images

## Quick start: web application

The checked-in configuration uses a local `file:starter-b.db` database. Embedded schema migrations run automatically during startup.

```bash
go run ./cmd -c cmd/config.toml
```

The web application listens on [http://localhost:8080](http://localhost:8080). The equivalent Make target is `make run`.

## Quick start: MCP

Build the binary once:

```bash
make build
```

Run MCP over stdio, which is the default and is best for local clients that launch the server process:

```bash
./bin/starter-b -c cmd/config.toml --mcp
```

Run stateless Streamable HTTP on its dedicated default address:

```bash
./bin/starter-b -c cmd/config.toml \
  --mcp --mcp-transport http \
  --mcp-host 127.0.0.1 --mcp-port 8081
```

The MCP endpoint is `http://127.0.0.1:8081/mcp`; its public health endpoint is `http://127.0.0.1:8081/mcp/health`. Streamable HTTP requires a bearer token from the configured auth provider. With the development provider, use `test-token-1`. Stdio is intentionally unauthenticated because the client owns the local child process.

Equivalent Make targets are `make run-mcp` and `make run-mcp-http`.

### MCP tools

The server starts with an empty tool list. Register your application's tools in `internal/mcpserver/` when needed.

### MCP client configuration

A ready-to-copy Codex configuration for both transports is in [docs/codex-mcp.example.toml](docs/codex-mcp.example.toml). Replace the example absolute paths before using the stdio entry, and enable only the transport you intend to run.

A generic stdio client entry has this shape:

```json
{
  "mcpServers": {
    "starter-b": {
      "command": "/absolute/path/to/starterB/bin/starter-b",
      "args": ["-c", "/absolute/path/to/starterB/cmd/config.toml", "--mcp"]
    }
  }
}
```

## Command-line modes

| Mode | Command flags | Listen address | Authentication |
| --- | --- | --- | --- |
| Web application | none | configured web port, default `:8080` | Public home and operational endpoints |
| MCP stdio | `--mcp` | stdin/stdout | Local process boundary |
| MCP HTTP | `--mcp --mcp-transport http` | `127.0.0.1:8081` by default | Bearer token or session cookie |

MCP logs use stderr, keeping stdout clean for stdio protocol traffic. HTTP mode is stateless, enforces a 1 MiB request limit, propagates request cancellation, applies Go's cross-origin protection, retains the SDK's localhost/DNS-rebinding protection, and has no fixed write timeout so streaming remains valid.

MCP HTTP uses the checked-in mock auth provider for local development. Before exposing it publicly, replace `auth.NewMockProvider()` in `cmd/main.go` with a production implementation of `auth.Servicer`. The auth middleware remains available for future protected web routes.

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

[Log]
Format = "auto"
Level = "info"
GCPProjectID = ""

[Database]
TursoConnectionString = "file:starter-b.db"
```

Every setting has an environment-variable override (for example `SERVER_PORT`, `LOG_FORMAT`, `LOG_LEVEL`, `GOOGLE_CLOUD_PROJECT`, `TURSO_CONNECTION_STRING`), and environment variables win over the file.

Use a remote Turso database by setting `TURSO_CONNECTION_STRING` in the environment so credentials are not committed.

Local SQLite uses one pooled connection, so concurrent requests queue rather than compete for the database write lock. Each connection also waits up to five seconds for locks held by another process, such as a separate MCP server. Override this wait in milliseconds with `file:starter-b.db?_busy_timeout=10000`. Existing SQLite URL options are preserved. Remote Turso retains a pool of up to 25 connections.

Keep transactions short. While holding a transaction, execute its queries through that transaction rather than the database pool; the single local connection remains occupied until commit or rollback. Sustained lock contention can still return an error after the wait expires.

## Logging

Logs go to stderr through `log/slog`. `Log.Format` chooses the encoding:

| Format | Behavior |
| --- | --- |
| `auto` (default) | Text when started with `go run` or when stderr is a terminal; JSON otherwise |
| `text` | Human-readable `key=value` lines |
| `json` | One JSON object per line using Cloud Logging field names (`severity`, `message`, `time`) |

The `go run` check looks at whether the executable lives in a `go-build` cache directory, so a deployed binary in a container gets JSON without any flags. `--verbose` forces debug level regardless of `Log.Level`. When `Log.GCPProjectID` (or `GOOGLE_CLOUD_PROJECT`) is set, request logs include the `logging.googleapis.com/trace` fields so Cloud Run log lines link to Cloud Trace.

## Routes

| Method | Path | Authentication | Description |
| --- | --- | --- | --- |
| `GET` | `/` | No | Home page |
| `GET` | `/healthz` | No | Process liveness |
| `GET` | `/readyz` | No | Database readiness |
| `GET` | `/metrics` | No | Prometheus metrics |

## Architecture

`cmd/main.go` loads configuration, initializes shared resources, and selects the web or MCP server. Add domain services and repository wiring as your application needs them.

- `internal/app/` assembles shared dependencies and owns their lifecycle.
- `internal/server/` builds the HTTP middleware chain and runs the listening servers.
- `internal/logging/` builds the logger and switches between text and JSON output.
- `internal/handlers/http/` adapts HTTP requests and responses.
- `internal/mcpserver/` initializes the MCP server and its stdio and HTTP transports.
- `internal/database/` owns connections and migrations, with directories ready for application schema and sqlc queries.
- `internal/auth/` contains the auth contract, middleware, and mock provider.

## Development

```bash
make test             # go test ./...
make vet              # go vet ./...
make build            # bin/starter-b
make generate         # sqlc generate
make docker-build     # starter-b web image
make docker-build-mcp # starter-b-mcp image
```

Add numbered `.sql` migrations to `internal/database/schema/` and sqlc queries to `internal/database/queries/`. Then run `make generate` and commit the generated `internal/database/repo/` files. Until queries are added, `make generate` is a no-op. A fresh database contains only migration bookkeeping; existing database tables are left intact.

## Docker

```bash
# Web application
docker build -t starter-b .
docker run --rm -p 8080:8080 -v starter-b-data:/data starter-b

# MCP Streamable HTTP server
docker build -f Dockerfile.mcp -t starter-b-mcp .
docker run --rm -p 8081:8081 -v starter-b-data:/data starter-b-mcp
```

Both images run as an unprivileged user and store the default local database in `/data`.

## License

This project is available under the [MIT License](LICENSE).
