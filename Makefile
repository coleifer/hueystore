VERSION ?= $(shell git describe --tags --always --dirty)

.PHONY: build test lint
build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o bin/hueystore ./cmd/hueystore
test:
	go test -race ./...
lint:
	go vet ./...
	staticcheck ./...
