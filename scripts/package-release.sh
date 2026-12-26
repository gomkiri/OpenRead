#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."

version=1.0.28
asset=ecdict-sqlite-28.zip
digest=ea01f76a3b3351021ce47077e89234465cc9441c8793054495320d06c0c3f3f6
name="openread-$(go env GOOS)-$(go env GOARCH)-ecdict-$version"
binary=openread
if [[ "$(go env GOOS)" == windows ]]; then
  binary=openread.exe
fi

mkdir -p dist
work=$(mktemp -d "$PWD/dist/.package.XXXXXX")
trap 'rm -rf -- "$work"' EXIT
dictionary="$PWD/dist/.ecdict-$version-index2.db"

if [[ ! -f "$dictionary" ]]; then
  archive=${ECDICT_ARCHIVE:-"$work/$asset"}
  if [[ -z "${ECDICT_ARCHIVE:-}" ]]; then
    curl --fail --location --retry 2 --output "$archive" \
      "https://github.com/skywind3000/ECDICT/releases/download/$version/$asset"
  fi
  if command -v sha256sum >/dev/null; then
    actual=$(sha256sum < "$archive")
  else
    actual=$(shasum -a 256 < "$archive")
  fi
  if [[ "${actual%% *}" != "$digest" ]]; then
    printf 'Unexpected checksum for %s\n' "$asset" >&2
    exit 1
  fi

  unzip -p "$archive" stardict.db > "$work/stardict.db"
  GOOS="$(go env GOHOSTOS)" GOARCH="$(go env GOHOSTARCH)" \
    go run ./cmd/prepare-dictionary "$work/stardict.db" "$work/ecdict.db"
  mv -- "$work/ecdict.db" "$dictionary"
fi

npm --prefix web ci --prefer-offline
npm --prefix web run build

bundle="$work/$name"
mkdir -p "$bundle/web" "$bundle/dictionary" "$bundle/licenses"
go build -o "$bundle/$binary" ./cmd/openread
cp -R web/dist "$bundle/web/"
cp "$dictionary" "$bundle/dictionary/ecdict.db"
cp licenses/ECDICT.txt "$bundle/licenses/"
cp README.md "$bundle/"
tar -C "$work" -cf - "$name" | gzip -1 > "$work/$name.tar.gz"
mv -- "$work/$name.tar.gz" "dist/$name.tar.gz"
printf 'Created dist/%s.tar.gz\n' "$name"
