BINARY := bin/starter-a
CONFIG ?= cmd/config.toml

.PHONY: all build clean docker-build fmt generate run test vet

all: test build

build:
	mkdir -p bin
	go build -o $(BINARY) ./cmd

clean:
	rm -f $(BINARY)

docker-build:
	docker build -t starter-a .

fmt:
	gofmt -w $$(git ls-files '*.go')

generate:
	sqlc generate

run:
	go run ./cmd -c $(CONFIG)

test:
	go test ./...

vet:
	go vet ./...
