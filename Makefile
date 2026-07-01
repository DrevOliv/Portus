BINARY := dist/portable-router


.DEFAULT_GOAL := help
.PHONY: help build test vet run-dev clean

## help: show this help
help:
	@echo "Usage: make <target>"
	@echo
	@grep -E '^## [a-zA-Z_-]+:' $(MAKEFILE_LIST) | sed 's/^## //' | \
		awk -F': ' '{printf "  \033[36m%-8s\033[0m %s\n", $$1, $$2}'

## build: cross-compile a static arm64 binary for the Raspberry Pi
build:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o $(BINARY) ./cmd/portable-router

## test: run all unit tests
test:
	go test ./...

## vet: static checks
vet:
	go vet ./...

## run-dev: run the dev server locally with fakes
run-dev:
	go run ./cmd/dev

## clean: remove build artifacts
clean:
	rm -rf dist
