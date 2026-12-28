#!/usr/bin/env bash
set -euo pipefail
version=${1:?supply a version tag}
mkdir -p dist
stage=$(mktemp -d)
trap 'rm "$stage"/* && rmdir "$stage"' EXIT
cp config.json README.md README.ru.md LICENSE SECURITY.md THIRD_PARTY_NOTICES "$stage/"
archives=()
for os in linux windows darwin; do
  for arch in amd64 arm64; do
    name="WS_Server_${version}_${os}_${arch}"
    bin=WS_Server
    if [[ $os == windows ]]; then bin+=.exe; fi
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -o "$stage/$bin" .
    if [[ $os == windows ]]; then
      file="dist/$name.zip"
      if [[ -f $file ]]; then rm "$file"; fi
      zip -jq "$file" "$stage"/*
    else
      file="dist/$name.tar.gz"
      COPYFILE_DISABLE=1 tar -czf "$file" -C "$stage" .
    fi
    archives+=("${file#dist/}")
    rm "$stage/$bin"
  done
done
(cd dist && sha256sum "${archives[@]}" > SHA256SUMS)
