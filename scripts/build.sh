#!/usr/bin/env bash
# Builds the UI and the single-file program into dist/.
#   ./scripts/build.sh          # this OS
#   ./scripts/build.sh --all    # windows, macos, linux
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="$(head -n1 VERSION 2>/dev/null || echo 1.0.0)"
SHA="$(git rev-parse --short HEAD 2>/dev/null || true)"
[ -n "$SHA" ] && VERSION="$VERSION+$SHA"

if [ "${SKIP_WEB:-}" != "1" ]; then
  echo "==> Building the UI"
  (cd web && { [ -d node_modules ] || npm ci --no-audit --no-fund; } && npm run build)
fi

mkdir -p dist
# The GitHub repository (owner/name) the studio checks for updates.
REPO="$(git remote get-url origin 2>/dev/null | sed -E 's#.*github\.com[:/]##; s#\.git$##' || true)"
LDFLAGS="-s -w -X main.version=$VERSION -X main.updateRepo=$REPO"
# The clip engine source is embedded as it is on disk: drop Python caches first.
find clipengine -type d -name __pycache__ -prune -exec rm -rf {} + 2>/dev/null || true
build() {
  echo "==> go build $1/$2 -> $3"
  CGO_ENABLED=0 GOOS="$1" GOARCH="$2" go build -trimpath -ldflags "$LDFLAGS" -o "$3" ./cmd/kleos
}

build "$(go env GOHOSTOS)" "$(go env GOHOSTARCH)" "dist/kleos$( [ "$(go env GOHOSTOS)" = windows ] && echo .exe )"
if [ "${1:-}" = "--all" ]; then
  build windows amd64 dist/kleos-windows-amd64.exe
  build darwin arm64 dist/kleos-macos-arm64
  build darwin amd64 dist/kleos-macos-amd64
  build linux amd64 dist/kleos-linux-amd64
fi
echo "==> Built Kleos Studio $VERSION into dist/"
