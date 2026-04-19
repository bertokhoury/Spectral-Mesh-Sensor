TARGET := spectral-mesh

GIT_COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_TIME ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.Version=$(VERSION) -X main.GitCommit=$(GIT_COMMIT) -X main.BuildTime=$(BUILD_TIME)

# bpf2go passes $BPF2GO_CFLAGS to clang. On Linux, libbpf headers are usually in /usr/include (e.g. apt install libbpf-dev).
# macOS: Homebrew’s libbpf formula is Linux-only — use `make generate-docker` or run generate on a Linux machine/VM.

# Override if your libbpf headers live elsewhere (e.g. custom prefix).
BPF2GO_CFLAGS ?=

# Ubuntu 24.04: clang 18 + libbpf-dev (bookworm’s clang 14 breaks BPF_UPROBE here). GOTOOLCHAIN=auto pulls Go from go.mod.
GO_GEN_IMAGE ?= ubuntu:24.04

.PHONY: all generate generate-docker build edge edge-docker test bench ci clean

all: generate build

generate:
	BPF2GO_CFLAGS="$(BPF2GO_CFLAGS)" go generate ./...

# Run bpf2go inside Linux (clang + libbpf-dev). Use this from macOS (Homebrew libbpf is Linux-only).
generate-docker:
	docker run --rm \
		-v "$$(pwd):/src" -w /src \
		-e BPF2GO_CFLAGS="$(BPF2GO_CFLAGS)" \
		-e GOTOOLCHAIN=auto \
		$(GO_GEN_IMAGE) \
		bash -ec 'apt-get update -qq && apt-get install -y -qq golang-go curl ca-certificates libbpf-dev clang llvm && go generate ./...'

build:
	CGO_ENABLED=1 go build -ldflags "$(LDFLAGS)" -o $(TARGET) .

# Network-edge inspector (no BPF / no CGO). Same policy JSON and policy_alert log shape as the host sensor.
edge:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o spectral-edge ./cmd/spectral-edge

# OCI image for spectral-edge only (see Dockerfile.edge; not the root spectral-mesh image).
edge-docker:
	docker build -f Dockerfile.edge \
		--build-arg VERSION=$(VERSION) \
		--build-arg GIT_COMMIT=$(GIT_COMMIT) \
		--build-arg BUILD_TIME=$(BUILD_TIME) \
		-t spectral-edge:local .

test:
	@echo ""
	@echo "=== go test ./... -short -count=1 -v ==="
	go test ./... -short -count=1 -v

bench:
	@echo ""
	@echo "=== go test ./tests/load/... -bench=. -benchmem -benchtime=500ms -count=1 ==="
	go test ./tests/load/... -bench=. -benchmem -benchtime=500ms -count=1

ci:
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed on: $$(gofmt -l .)" && exit 1)
	go vet ./...
	go test ./... -short -count=1
	BPF2GO_CFLAGS="$(BPF2GO_CFLAGS)" go generate ./...
	CGO_ENABLED=1 go build -ldflags "$(LDFLAGS)" -o /dev/null .
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o /dev/null ./cmd/spectral-edge

clean:
	rm -f $(TARGET) spectral-edge spectral_x86_bpfel.go spectral_x86_bpfel.o spectral_arm64_bpfel.go spectral_arm64_bpfel.o