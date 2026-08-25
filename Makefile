BINARY := bin/starter-b
CONFIG ?= cmd/config.toml
MCP_HOST ?= 127.0.0.1
MCP_PORT ?= 8081

.PHONY: all build clean docker-build docker-build-mcp fmt generate run run-mcp run-mcp-http test vet

all: test build

build:
	mkdir -p bin
	go build -o $(BINARY) ./cmd

clean:
	rm -f $(BINARY)

docker-build:
	docker build -t starter-b .

docker-build-mcp:
	docker build -f Dockerfile.mcp -t starter-b-mcp .

fmt:
	gofmt -w $$(git ls-files '*.go')

generate:
	sqlc generate

run:
	go run ./cmd -c $(CONFIG)

run-mcp:
	go run ./cmd -c $(CONFIG) --mcp --mcp-transport stdio

run-mcp-http:
	go run ./cmd -c $(CONFIG) --mcp --mcp-transport http --mcp-host $(MCP_HOST) --mcp-port $(MCP_PORT)

test:
	go test ./...

vet:
	go vet ./...
