#!/usr/bin/env bash
# Build an explicit list of artifacts in a fresh directory to exclude stale files.
set -euo pipefail
version="v$(cat VERSION)"
if [[ ! "$version" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-(alpha|beta|rc)\.[1-9][0-9]*)?$ ]]; then
  echo "Invalid VERSION: $version" >&2
  exit 1
fi
if [[ -n "${RELEASE_TAG:-}" && "$version" != "$RELEASE_TAG" ]]; then
  echo "Release tag must match $version" >&2
  exit 1
fi
out="$PWD/dist/$version"
mkdir -p "$PWD/dist"
mkdir "$out" || { echo "Use a fresh output directory for $version" >&2; exit 1; }
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
guides=(
  LICENSE NOTICE README.md README.tr.md CHANGELOG.md SECURITY.md CONTRIBUTING.md
  VERSION go.mod sonar-project.properties docs/clients.md docs/install.md docs/sonarcloud.md
  docs/readme/cli.png docs/readme/cli.tr.png docs/readme/exchange.svg docs/readme/exchange.tr.svg
)
for file in "${guides[@]}"; do
  install -Dm644 "$file" "$stage/$file"
done
git rev-parse HEAD > "$stage/COMMIT"
export CGO_ENABLED=0
source scripts/release-targets.sh
for os in "${release_systems[@]}"; do
  for arch in "${release_architectures[@]}"; do
    export GOOS="$os" GOARCH="$arch"
    filename="lana2a_${version}_${os}_${arch}"
    echo "Packaging $filename"
    binary=lana2a
    if [[ "$os" == windows ]]; then binary=lana2a.exe; fi
    go build -mod=readonly -trimpath -ldflags "-X main.version=$version" -o "$stage/$binary" ./cmd/lana2a
    sh scripts/notices.sh > "$stage/THIRD_PARTY.txt"
    files=("$binary" THIRD_PARTY.txt COMMIT "${guides[@]}")
    if [[ "$os" == windows ]]; then
      (cd "$stage" && zip -q -X "$out/$filename.zip" "${files[@]}")
    else
      tar -czf "$out/$filename.tar.gz" -C "$stage" "${files[@]}"
    fi
  done
done
(cd "$out" && sha256sum ./*.tar.gz ./*.zip > SHA256SUMS && sha256sum -c SHA256SUMS)
