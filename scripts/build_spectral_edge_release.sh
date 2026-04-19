#!/usr/bin/env bash
# Build static spectral-edge tarballs for common platforms (no CGO).
# Used by .github/workflows/release-edge.yml; safe to run locally:
#   VERSION=v0.1.0 ./scripts/build_spectral_edge_release.sh
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

VERSION="${GITHUB_REF_NAME:-${VERSION:-dev}}"
mkdir -p dist
COMMIT="$(git rev-parse --short HEAD)"
TS="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
LDFLAGS="-s -w -X main.Version=${VERSION} -X main.GitCommit=${COMMIT} -X main.BuildTime=${TS}"

rm -f dist/spectral-edge_*.tar.gz dist/checksums.txt dist/spectral-edge_buildinfo.txt

for pair in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do
	GOOS=${pair%-*}
	GOARCH=${pair#*-}
	export CGO_ENABLED=0 GOOS GOARCH
	go build -trimpath -ldflags "$LDFLAGS" -o dist/spectral-edge ./cmd/spectral-edge
	tarname="spectral-edge_${VERSION}_${GOOS}_${GOARCH}.tar.gz"
	( cd dist && tar czf "$tarname" spectral-edge && rm -f spectral-edge )
done

# Representative build metadata (linux/amd64 binary rebuilt for one line per module).
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64
go build -trimpath -ldflags "$LDFLAGS" -o dist/spectral-edge-linux-amd64-bin ./cmd/spectral-edge
go version -m dist/spectral-edge-linux-amd64-bin > dist/spectral-edge_buildinfo.txt
rm -f dist/spectral-edge-linux-amd64-bin

( cd dist && sha256sum spectral-edge_*.tar.gz > checksums.txt )

# Optional: CycloneDX SBOM of Go module dependencies (same as release workflow).
if command -v cyclonedx-gomod >/dev/null 2>&1; then
	cyclonedx-gomod mod -json -output "dist/spectral-edge_${VERSION}_sbom.cdx.json" .
	echo "Also wrote dist/spectral-edge_${VERSION}_sbom.cdx.json (cyclonedx-gomod)"
fi

echo "Built under dist/: spectral-edge_*.tar.gz, checksums.txt, spectral-edge_buildinfo.txt"
