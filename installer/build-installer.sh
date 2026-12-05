#!/usr/bin/env bash
# Builds deej.exe and the Windows installer. Works on Linux/macOS (needs Go and NSIS's makensis)
# or on Windows from Git Bash.
set -euo pipefail

cd "$(dirname "$0")/.."
VERSION="${1:-$(git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//' || true)}"
VERSION="${VERSION:-0.0.0}"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"

mkdir -p build
echo "Building deej.exe ${VERSION} (${COMMIT})"
GOOS=windows GOARCH=amd64 go build -trimpath -o build/deej.exe \
  -ldflags "-H=windowsgui -s -w -X main.gitCommit=${COMMIT} -X main.versionTag=v${VERSION} -X main.buildType=release" \
  ./pkg/deej/cmd

echo "Building installer"
makensis -V2 -DVERSION="${VERSION}" installer/deej.nsi
echo "Done: build/deej-setup-${VERSION}.exe"
