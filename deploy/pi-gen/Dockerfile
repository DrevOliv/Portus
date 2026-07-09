# One self-contained builder: compiles the arm64 daemon, then builds the
# flashable Raspberry Pi image with pi-gen — all inside Docker.
#
# Build context is the repo root:
#   docker build -f deploy/pi-gen/Dockerfile -t portus-image .
#   docker run --rm --privileged -v "$PWD/output:/pi-gen/deploy" portus-image
#
# (or just `make image`)

# --- Stage 1a: build the web UI --------------------------------------------
# The SPA is embedded into the daemon via go:embed, so it must be built before
# the Go compile. Done here (Node isn't in the golang image) and copied across.
FROM node:22 AS webbuild
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# --- Stage 1b: compile the arm64 daemon ------------------------------------
FROM golang:1.26 AS gobuild
# Version stamped into the binary (main.version). Passed with
# `docker build --build-arg VERSION=…`; `make image` forwards it from ./VERSION.
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Overlay the freshly built SPA so go:embed bakes it in regardless of what
# web/dist held in the build context (it's git-ignored / .dockerignore'd).
COPY --from=webbuild /web/dist ./web/dist
RUN CGO_ENABLED=0 GOOS=linux GOARCH=arm64 \
    go build -ldflags "-X main.version=${VERSION}" -o /out/portus ./cmd/portus

# --- Stage 2: pi-gen build environment -------------------------------------
# Match the target release so debootstrap knows the "trixie" suite.
FROM debian:trixie AS imgbuild
ARG PIGEN_BRANCH=arm64
# Same version arg as the Go stage, so the .img is named for the app it bundles.
ARG VERSION=dev

# Just enough to clone pi-gen.
RUN apt-get update && apt-get install -y --no-install-recommends git ca-certificates \
    && rm -rf /var/lib/apt/lists/*

# pi-gen itself (arm64 branch = 64-bit images).
RUN git clone --depth 1 -b "${PIGEN_BRANCH}" https://github.com/RPi-Distro/pi-gen /pi-gen

# Install exactly the packages pi-gen declares in its `depends` file (format is
# "cmd:package" or just "package"; take the field after any colon). This tracks
# whatever pi-gen actually needs instead of a hand-maintained list.
RUN apt-get update && \
    apt-get install -y --no-install-recommends \
      $(sed 's/#.*//; s/.*://' /pi-gen/depends | tr '\n' ' ') \
    && rm -rf /var/lib/apt/lists/*

# Our custom stage, config, systemd unit, and the compiled binary.
COPY deploy/pi-gen/stage-portus /pi-gen/stage-portus
COPY deploy/pi-gen/config /pi-gen/config
# Stamp the version into the image name: pi-gen outputs <date>-<IMG_NAME>.img,
# so this yields e.g. 2026-07-07-portus-0.2.0.img.
RUN sed -i "s/^IMG_NAME=.*/IMG_NAME='portus-${VERSION}'/" /pi-gen/config
COPY deploy/portus.service \
     /pi-gen/stage-portus/01-portus/files/portus.service
COPY --from=gobuild /out/portus \
     /pi-gen/stage-portus/01-portus/files/portus

# Don't also export the plain Lite image.
RUN touch /pi-gen/stage2/SKIP_IMAGES

WORKDIR /pi-gen
# pi-gen writes the .img into ./deploy — mount that out at run time.
CMD ["./build.sh"]
