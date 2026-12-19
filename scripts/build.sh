#!/bin/sh
# Build one static, dependency-free binary per platform into dist/, plus SHA256SUMS.
# Usage: scripts/build.sh [version]
set -eu
cd "$(dirname "$0")/.."
VERSION="${1:-dev}"
rm -rf dist && mkdir dist

build() { # goos goarch goarm outname
  out="dist/clipon-$4"
  CGO_ENABLED=0 GOOS="$1" GOARCH="$2" GOARM="$3" \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$out" ./cmd/clipon
  echo "built $out"
}

build linux   arm   6 linux-armv6     # Raspberry Pi Zero / Zero W / Pi 1
build linux   arm   7 linux-armv7     # Raspberry Pi 2 and many 32-bit boards
build linux   arm64 "" linux-arm64    # Raspberry Pi 3/4/5 (64-bit OS), most newer boards
build linux   amd64 "" linux-amd64    # PCs and servers
build darwin  arm64 "" macos-arm64    # Apple silicon Macs
build windows amd64 "" windows-amd64.exe

(cd dist && sha256sum clipon-* > SHA256SUMS)
ls -l dist
