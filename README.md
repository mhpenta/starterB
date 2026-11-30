# Starter B

Starter B is the MCP-enabled companion to [Starter A](https://github.com/mhpenta/starterA). It keeps the same Go web application and adds a production-minded Model Context Protocol server built with the official [Go MCP SDK](https://github.com/modelcontextprotocol/go-sdk).

It provides application infrastructure with no sample domain model, CRUD endpoints, or MCP tools.

## Included

- Chi HTTP routing and middleware
- Local libSQL/SQLite and remote Turso support
- sqlc configuration ready for application queries
- Gomponents HTML rendering
- Authentication middleware and authenticated MCP HTTP transport
- Official Go MCP SDK
- MCP over stdio or stateless Streamable HTTP
- Request limits, origin protection, graceful shutdown, health checks, metrics, and optional OTLP tracing
- CI plus separate web and MCP container images

## Requirements

- Go 1.26.11 or newer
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

MCP HTTP uses the checked-in mock auth provider for local development. Its tokens are public, so it starts only when both of these hold:

- `App.Environment` is `dev`. The checked-in `cmd/config.toml` sets that for local runs; when the setting is absent the environment is `prod`, and the container images set `ENVIRONMENT=prod`.
- The listen host is loopback (`127.0.0.1`, `::1`, or `localhost`). Binding wider requires `--mcp-allow-nonlocal-mock-auth` (or `MCP_ALLOW_NONLOCAL_MOCK_AUTH=true`) and logs a warning.

Anything else refuses to start MCP HTTP. Before deploying, replace `auth.NewMockProvider()` in `cmd/mcpauth.go` with a production implementation of `auth.Servicer`. The auth middleware remains available for future protected web routes.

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
ShutdownTimeoutInSeconds = 8
RateLimitRequestsPerSecond = 20
RateLimitBurst = 40
ServerDomain = ""

[App]
Environment = "dev"
Name = "starter-b"
Title = "Starter B"
Description = "A production-minded Go starter with HTTP and MCP transports"
Version = "0.1.0"
WebsiteURL = "https://github.com/mhpenta/starterB"
BackgroundInformation = "Starter B combines the Starter A web stack with Model Context Protocol transports, ready for your application."

[MCP]
# Optional identity overrides; omitted or empty file values inherit from App.

[Log]
Format = "auto"
Level = "info"
GCPProjectID = ""

[Database]
TursoConnectionString = "file:starter-b.db"
```

Every setting has an environment-variable override (for example `SERVER_PORT`, `LOG_FORMAT`, `LOG_LEVEL`, `GOOGLE_CLOUD_PROJECT`, `TURSO_CONNECTION_STRING`), and environment variables win over the file.

The `[App]` section owns the shared identity. `Name` is the programmatic identifier and default tracing service name; `Title` is the display name used in the page title, header, heading, and footer. `Description`, `BackgroundInformation`, and `WebsiteURL` supply the home page copy and documentation links. Environment overrides are `APP_NAME`, `APP_TITLE`, `APP_DESCRIPTION`, `APP_VERSION`, `APP_WEBSITE_URL`, and `APP_BACKGROUND_INFORMATION`.

The `[MCP]` section can override `Name`, `Title`, `Description`, `Version`, and `WebsiteURL`; omitted or empty file values inherit from `[App]`. Its environment overrides are `MCP_NAME`, `MCP_TITLE`, `MCP_DESCRIPTION`, `MCP_VERSION`, and `MCP_WEBSITE_URL`. Explicit environment values take precedence, including empty optional metadata. MCP name and version must be nonblank when running MCP. The MCP health endpoint reports the same resolved name and version.

Startup validates shared settings and the selected server's settings: web-only HTTPS and timeout requirements do not block MCP, and MCP identity requirements do not block the web server. Transport selection, listen host, and port use the `--mcp-transport`, `--mcp-host`, and `--mcp-port` flags.

`Server.AllowedCorsURLs` (`ALLOWED_CORS_URLS`, comma-separated) lists the browser origins allowed to call the web server. An empty list sends no CORS headers, so browsers block cross-origin callers; `"*"` allows any origin.

`Server.ShutdownTimeoutInSeconds` (`SHUTDOWN_TIMEOUT_IN_SECONDS`, default 8) bounds total process shutdown. The web and MCP HTTP servers can use the first three quarters to drain requests. Database cleanup and trace flushing then run together with all remaining time. With the default, requests get up to six seconds and cleanup has at least two seconds reserved. Keep the total below your platform's SIGTERM grace period.

`App.Environment` (`ENVIRONMENT`) defaults to `prod` when unset. Only `dev` enables development-only behavior.

Use a remote Turso database by setting `TURSO_CONNECTION_STRING` in the environment so credentials are not committed.

Local SQLite uses one pooled connection, so concurrent requests queue rather than compete for the database write lock. Each connection also waits up to five seconds for locks held by another process, such as a separate MCP server. Override this wait in milliseconds with `file:starter-b.db?_busy_timeout=10000`. Existing SQLite URL options are preserved. Remote Turso retains a pool of up to 25 connections.

Keep transactions short. While holding a transaction, execute its queries through that transaction rather than the database pool; the single local connection remains occupied until commit or rollback. Sustained lock contention can still return an error after the wait expires.

## Logging

Logs go to stderr and append to `starterb.log` in the working directory through `log/slog`. Configuration errors go to stderr before the logger starts. The file always contains one JSON record per line. `Log.Format` chooses the console encoding.

| Format | Behavior |
| --- | --- |
| `auto` (default) | Text when started with `go run` or when stderr is a terminal; JSON otherwise |
| `text` | Colored, human-readable output using `tint` |
| `json` | One JSON object per line using Cloud Logging field names (`severity`, `message`, `time`) |

The `go run` check looks at whether the executable lives in a `go-build` cache directory, so a deployed binary in a container gets JSON without any flags. `--verbose` forces debug level for both outputs regardless of `Log.Level`. When `Log.GCPProjectID` (or `GOOGLE_CLOUD_PROJECT`) is set, request logs include the `logging.googleapis.com/trace` fields so Cloud Run log lines link to Cloud Trace.

The logging package opens the file once for the process lifetime. Writes are unbuffered, and the OS closes the file on exit. If it cannot be opened, the error is reported to stderr and the application continues with console logging. Log files are ignored by Git; rotation is external. Healthcheck invocations use stderr only, and MCP stdio keeps stdout reserved for protocol messages.

Tracing uses `App.Name` and `App.Environment` as defaults. `OTEL_RESOURCE_ATTRIBUTES` overrides those resource attributes, and `OTEL_SERVICE_NAME` takes precedence for the service name. Sampling defaults to parent-based 10%; setting `OTEL_TRACES_SAMPLER` delegates sampling to the SDK, including `OTEL_TRACES_SAMPLER_ARG` for ratio samplers. For example, `OTEL_TRACES_SAMPLER=always_on` records every span.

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
- `internal/web/` adapts HTTP requests and responses.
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

Each migration runs in one transaction that first claims its version, so several instances starting against the same database apply it exactly once; the others wait and then skip it.

Add numbered `.sql` migrations to `internal/database/schema/` and sqlc queries to `internal/database/queries/`. Then run `make generate` and commit the generated `internal/database/repo/` files. Until queries are added, `make generate` is a no-op. A fresh database contains only migration bookkeeping; existing database tables are left intact.

## Docker

```bash
# Web application
docker build -t starter-b .
docker run --rm -p 8080:8080 -v starter-b-data:/data starter-b

# MCP Streamable HTTP server, development only: mock auth with public tokens,
# so the port is published on loopback and the opt-ins are explicit.
docker build -f Dockerfile.mcp -t starter-b-mcp .
docker run --rm -p 127.0.0.1:8081:8081 -v starter-b-data:/data \
  -e ENVIRONMENT=dev -e MCP_ALLOW_NONLOCAL_MOCK_AUTH=true starter-b-mcp
```

Both images set `ENVIRONMENT=prod`. Without the two development variables above, the MCP image exits at startup with an error until a production `auth.Servicer` is wired in `cmd/mcpauth.go`.

The Go toolchain version lives in the `go` directive in `go.mod`, which CI reads, and in the `GO_VERSION` build argument of both Dockerfiles. CI runs `govulncheck`; bump both places together when it reports a fixed standard-library vulnerability.

Both images preserve their startup arguments and run the binary with `--healthcheck` for Docker's health probe. The probe uses the same configuration path, environment, server mode, and CLI port overrides, including paths containing spaces. It does not initialize the database or tracing. Web HTTPS probes verify the configured domain's certificate while connecting to the local HTTPS port. MCP container health checks require the HTTP transport.

To check a running server manually, repeat its startup flags and add `--healthcheck`. Restart the server after changing its configuration file so the listener and probe use the same settings.

Both images run as an unprivileged user and store the default local database in `/data`.

## License

This project is available under the [MIT License](LICENSE).
