#!/usr/bin/env bash
# 构建 Linux amd64、Linux arm64 控制面发布包，以及其中附带的 Agent。
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
version="${1:-v0.1.0}"
out="$root/dist"
stage="$out/stage"

command -v go >/dev/null
command -v pnpm >/dev/null || command -v corepack >/dev/null

rm -rf "$stage"
mkdir -p "$out" "$stage"

(
  cd "$root/web"
  if command -v corepack >/dev/null 2>&1; then
    corepack pnpm install --frozen-lockfile
    corepack pnpm build
  else
    pnpm install --frozen-lockfile
    pnpm build
  fi
)

build_one() {
  local arch="$1"
  local dir="$stage/host-rules-linux-${arch}"
  mkdir -p "$dir/bin" "$dir/web" "$dir/scripts" "$dir/docs"
  (
    cd "$root"
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -ldflags "-s -w" -o "$dir/host-rule-server" ./server
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o "$dir/bin/host-agent-linux-amd64" ./agent/cmd/host-agent
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o "$dir/bin/host-agent-linux-arm64" ./agent/cmd/host-agent
    CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o "$dir/bin/host-agent-windows-amd64.exe" ./agent/cmd/host-agent
  )
  cp -a "$root/web/dist" "$dir/web/dist"
  cp "$root/scripts/install.sh" "$dir/scripts/install.sh"
  cp "$root/README.md" "$root/LICENSE" "$dir/"
  cp -a "$root/docs/images" "$dir/docs/images"
  chmod 0755 "$dir/host-rule-server" "$dir/scripts/install.sh" "$dir/bin/"*
  COPYFILE_DISABLE=1 tar --no-xattrs -C "$stage" -czf "$out/host-rules-linux-${arch}.tar.gz" "host-rules-linux-${arch}"
}

build_one amd64
build_one arm64

(
  cd "$out"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum host-rules-linux-amd64.tar.gz host-rules-linux-arm64.tar.gz > SHA256SUMS
  else
    shasum -a 256 host-rules-linux-amd64.tar.gz host-rules-linux-arm64.tar.gz > SHA256SUMS
  fi
)

printf '发布包已生成：%s\n' "$out"
printf '版本：%s\n' "$version"
