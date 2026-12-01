#!/usr/bin/env bash
# 二进制体积指标：文件大小、段分布、Top 包/符号。
set -eu
root="$(cd "$(dirname "$0")/.." && pwd)"
bin="${1:-$root/../bin/bksmartpacker-linux-amd64}"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "== stripped =="
ls -lh "$bin" 2>/dev/null || echo "(未构建)"

echo "== build debug =="
(cd "$root" && CGO_ENABLED=0 go build -trimpath -o "$tmp/bps" ./cmd/bksmartpacker)
ls -lh "$tmp/bps"

echo "== sections =="
size "$tmp/bps"

echo "== top packages (file-backed) =="
go tool nm -size "$tmp/bps" 2>/dev/null |
  awk '$2>0 && $3 ~ /^[TtRrDd]$/ {pkg=$4; sub(/\.[^.\/]*$/, "", pkg); sum[pkg]+=$2}
       END {for (p in sum) printf "%9d %s\n", sum[p], p}' |
  sort -nr | head -12

echo "== top symbols (file-backed) =="
go tool nm -size "$tmp/bps" 2>/dev/null |
  awk '$2>0 && $3 ~ /^[TtRrDd]$/' |
  sort -k2 -nr | head -12
