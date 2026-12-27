#!/usr/bin/env bash
set -euo pipefail
source scripts/release-targets.sh

# Build the scanner once for the host before setting cross-compilation variables.
tools=$(mktemp -d)
trap 'rm -rf "$tools"' EXIT
GOBIN="$tools" go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
scanner="$tools/govulncheck$(go env GOEXE)"

echo "Checking all packages on the host"
"$scanner" ./...
for os in "${release_systems[@]}"; do
  for arch in "${release_architectures[@]}"; do
    echo "Checking the release CLI for $os/$arch"
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" "$scanner" ./cmd/lana2a
  done
done
