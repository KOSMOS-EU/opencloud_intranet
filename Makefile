.PHONY: build run clean test

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
BUILD_TIME ?= $(shell date -u '+%Y-%m-%dT%H:%M:%SZ')
LDFLAGS := -ldflags "-X main.BuildVersion=$(VERSION) -X main.BuildTime=$(BUILD_TIME)"

build:
	go build $(LDFLAGS) -o bin/portal ./cmd/portal

run: build
	./bin/portal server

clean:
	rm -rf bin/

test:
	go test ./...

deps:
	go mod download
	go mod tidy

.PHONY: docker
docker:
	docker build -t opencloud-portal:$(VERSION) .
