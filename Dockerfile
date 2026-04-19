# Stage 1: Build
FROM registry.access.redhat.com/ubi9/ubi-minimal:latest AS builder

# Install build dependencies
RUN microdnf install -y clang llvm libbpf-devel make go-toolset

WORKDIR /app
COPY . .

# Generate eBPF byte code and build static Go binary
RUN go generate ./...
RUN CGO_ENABLED=1 go build -o spectral-mesh .

# Stage 2: Runtime
FROM registry.access.redhat.com/ubi9/ubi-minimal:latest

# We need libbpf at runtime for CO-RE support
RUN microdnf install -y libbpf

COPY --from=builder /app/spectral-mesh /usr/local/bin/spectral-mesh

# Metadata
LABEL name="Spectral Mesh Sensor" \
      vendor="Spectral Mesh" \
      version="1.0" \
      summary="eBPF-native AI Traffic Scrubber" \
      description="Spectral Mesh is a kernel-level Data Loss Prevention (DLP) engine that intercepts and redacts sensitive information before it reaches AI services. Built with eBPF and Aho-Corasick constant-time string matching for zero-overhead secret protection."

ENTRYPOINT ["/usr/local/bin/spectral-mesh"]