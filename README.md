# Starter B

Starter B is the MCP-enabled companion to [Starter A](https://github.com/mhpenta/starterA). It keeps the same Go web application and adds a production-minded Model Context Protocol server built with the official [Go MCP SDK](https://github.com/modelcontextprotocol/go-sdk).

Both HTTP and MCP handlers call the same service layer, so validation, database behavior, and errors stay consistent across transports.

## Included

- Chi HTTP routing and middleware
- Local libSQL/SQLite and remote Turso support
- sqlc-generated, type-safe database queries
- Gomponents HTML rendering
- Authenticated HTTP and MCP user CRUD operations
- Official Go MCP SDK v1.7.0 with typed input/output schemas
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

The development auth provider accepts `test-token-1`:

```bash
curl -H 'Authorization: Bearer test-token-1' \
  'http://localhost:8080/api/users?limit=100&offset=0'
```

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

| Tool | Behavior | Annotation |
| --- | --- | --- |
| `list_users` | List users with limit/offset pagination | Read-only, idempotent |
| `get_user` | Get one user by ID | Read-only, idempotent |
| `create_user` | Create a user | Additive write |
| `update_user` | Replace a user's username and email | Destructive write |
| `delete_user` | Permanently delete a user | Destructive write |

Every tool has an SDK-generated JSON input schema and structured output schema. Expected validation and service failures are returned as MCP tool errors, allowing a model to inspect and correct its call.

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
| Web application | none | configured web port, default `:8080` | Bearer token or session cookie for user routes |
| MCP stdio | `--mcp` | stdin/stdout | Local process boundary |
| MCP HTTP | `--mcp --mcp-transport http` | `127.0.0.1:8081` by default | Bearer token or session cookie |

MCP logs use stderr, keeping stdout clean for stdio protocol traffic. HTTP mode is stateless, enforces a 1 MiB request limit, propagates request cancellation, applies Go's cross-origin protection, retains the SDK's localhost/DNS-rebinding protection, and has no fixed write timeout so streaming remains valid.

Do not expose the checked-in mock auth provider publicly. Replace `auth.NewMockProvider()` in `cmd/main.go` with a production implementation of `auth.Servicer` first.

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
TursoConnectionString = "file:starter-b.db"
```

Use a remote Turso database by setting `TURSO_CONNECTION_STRING` in the environment so credentials are not committed.

## Routes

| Method | Path | Authentication | Description |
| --- | --- | --- | --- |
| `GET` | `/` | No | Home page |
| `GET` | `/healthz` | No | Process liveness |
| `GET` | `/readyz` | No | Database readiness |
| `GET` | `/metrics` | No | Prometheus metrics |
| `GET` | `/api/users` | Yes | List users |
| `POST` | `/api/users` | Yes | Create a user |
| `GET` | `/api/users/{id}` | Yes | Get a user |
| `PUT` | `/api/users/{id}` | Yes | Update a user |
| `DELETE` | `/api/users/{id}` | Yes | Delete a user |

## Architecture

```text
HTTP request ──> HTTP handler ─┐
                              ├──> service ──> sqlc repository ──> libSQL/Turso
MCP tool call ─> MCP handler ──┘
```

- `internal/app/` assembles shared dependencies and owns their lifecycle.
- `internal/service/` contains transport-independent business logic.
- `internal/handlers/http/` adapts HTTP requests and responses.
- `internal/mcpserver/` defines typed tools plus stdio and HTTP transports.
- `internal/database/` owns connections, migrations, and generated queries.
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

After changing `internal/database/schema/` or `internal/database/queries/`, run `make generate` and commit the regenerated repository files.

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
