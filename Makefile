BINARY := dist/portable-router

.DEFAULT_GOAL := help
.PHONY: help ui ui-dev build test vet run-dev clean

## help: show this help
help:
	@echo "Usage: make <target>"
	@echo
	@grep -E '^## [a-zA-Z_-]+:' $(MAKEFILE_LIST) | sed 's/^## //' | \
		awk -F': ' '{printf "  \033[36m%-8s\033[0m %s\n", $$1, $$2}'

## ui: build the web SPA into web/dist (embedded by the Go binary)
ui:
	cd web && npm install && npm run build

## ui-dev: run the Vite dev server (proxies /api to the Go daemon on :8080)
ui-dev:
	cd web && npm run dev

## build: build the SPA, then cross-compile a static arm64 binary for the Pi
build: ui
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
