BINARY := dist/portable-router
PI ?= admin@router.local

.DEFAULT_GOAL := help
.PHONY: help ui ui-dev build test vet run-dev deploy logs clean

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

## deploy: build, copy the binary to the Pi, and restart the service (PI=user@host)
deploy: build
	scp $(BINARY) $(PI):/tmp/portable-router
	# -t allocates a terminal so remote sudo can prompt for the password; a single
	# `sudo sh -c` runs both steps under one prompt.
	ssh -t $(PI) 'sudo sh -c "install -m 755 /tmp/portable-router /usr/local/bin/portable-router && systemctl restart portable-router"'
	@echo "deployed to $(PI)"

## clean: remove build artifacts
clean:
	rm -rf dist
