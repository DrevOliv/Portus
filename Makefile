BINARY := dist/portus
PI ?= admin@router.local

# Version stamped into the binary (main.version) and passed to the image build.
# Read from the VERSION file; override on the command line with `make VERSION=…`.
VERSION := $(shell cat VERSION 2>/dev/null || echo dev)
LDFLAGS := -ldflags "-X main.version=$(VERSION)"

.DEFAULT_GOAL := help
.PHONY: help ui ui-dev build vet mock smoke deploy image checksums logs clean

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
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build $(LDFLAGS) -o $(BINARY) ./cmd/portus

## vet: static checks
vet:
	go vet ./...

## mock: run the frontend mock API (canned responses + error toggles) on :8080
mock:
	cd web && npm run mock

## smoke: copy the endpoint test to the Pi and run it there against localhost (PI=user@host)
smoke:
	scp scripts/pi-smoke-test.sh $(PI):/tmp/pi-smoke-test.sh
	ssh -t $(PI) 'bash /tmp/pi-smoke-test.sh'

## deploy: build, copy the binary to the Pi, and restart the service (PI=user@host)
deploy: build
	scp $(BINARY) $(PI):/tmp/portus
	# -t allocates a terminal so remote sudo can prompt for the password; a single
	# `sudo sh -c` runs both steps under one prompt.
	ssh -t $(PI) 'sudo sh -c "install -m 755 /tmp/portus /usr/local/bin/portus && systemctl restart portus"'
	@echo "deployed to $(PI)"

## image: build the flashable Raspberry Pi image via Docker (stamps VERSION)
image:
	mkdir -p output
	docker build -f deploy/pi-gen/Dockerfile --build-arg VERSION=$(VERSION) -t portus-image .
	docker run --rm --privileged -v "$(PWD)/output:/pi-gen/deploy" portus-image


## checksums: print SHA-256 of the built binary and image (for the release manifest)
checksums:
	@binary=$$(shasum -a 256 $(BINARY) 2>/dev/null | awk '{print $$1}'); \
	image=$$(shasum -a 256 $$(ls -t output/*.img.xz 2>/dev/null | head -1) 2>/dev/null | awk '{print $$1}'); \
	echo "binary: $${binary:-<not built>}, image: $${image:-<not built>}"

## clean: remove build artifacts
clean:
	rm -rf dist
