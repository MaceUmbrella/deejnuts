#!/usr/bin/env bash
# Builds deej.exe and the Windows installer. Works on Linux/macOS (needs Go and NSIS's makensis)
# or on Windows from Git Bash.
set -euo pipefail

cd "$(dirname "$0")/.."
VERSION="${1:-$(git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//' || true)}"
VERSION="${VERSION:-0.0.0}"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
# the GitHub repository deej checks for updates (owner/name). defaults to the one in updates.go
UPDATE_REPO="${UPDATE_REPO:-}"
EXTRA_LDFLAGS=""
if [ -n "$UPDATE_REPO" ]; then
  EXTRA_LDFLAGS="-X github.com/omriharel/deej/pkg/deej.UpdateRepo=${UPDATE_REPO}"
fi

mkdir -p build
echo "Building deej.exe ${VERSION} (${COMMIT})"
# file details + icon + manifest: needs go-winres (run through "go run", no install)
go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64 --in winres/winres.json \
  --out pkg/deej/cmd/rsrc --product-version "${VERSION}.0" --file-version "${VERSION}.0"
GOOS=windows GOARCH=amd64 go build -trimpath -o build/deej.exe \
  -ldflags "-H=windowsgui -X main.gitCommit=${COMMIT} -X main.versionTag=v${VERSION} -X main.buildType=release ${EXTRA_LDFLAGS}" \
  ./pkg/deej/cmd

echo "Building installer"
makensis -V2 -DVERSION="${VERSION}" installer/deej.nsi
echo "Done: build/deej-setup-${VERSION}.exe"
