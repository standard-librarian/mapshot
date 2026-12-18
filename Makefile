BINARY := mapshot
PREFIX ?= $(HOME)/.local/bin
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/standard-librarian/mapshot/internal/cli.Version=$(VERSION)

.PHONY: build test install clean vet

build:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/$(BINARY)

test:
	go test -v -race ./...

vet:
	go vet ./...

install: build
	mkdir -p $(PREFIX)
	cp bin/$(BINARY) $(PREFIX)/$(BINARY)

clean:
	rm -rf bin/ dist/
