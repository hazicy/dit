#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."
mkdir -p apps/apple/Frameworks target/tools

export GOBIN="$PWD/target/tools"
export PATH="$GOBIN:$PATH"

go install golang.org/x/mobile/cmd/gobind
go tool gomobile bind \
  -target=ios,iossimulator,macos \
  -tags=with_gvisor \
  -ldflags="-s -w -checklinkname=0" \
  -o apps/apple/Frameworks/Mobile.xcframework \
  ./bindings/mobile

if command -v xcodegen >/dev/null 2>&1; then
  (cd apps/apple && xcodegen generate)
fi
