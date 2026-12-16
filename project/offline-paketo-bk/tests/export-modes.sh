#!/usr/bin/env bash
# layout / daemon 导出对比；可通过 BKS_APP / CNBX_PLATFORM 覆盖默认值。
set -euo pipefail

DIR=$(cd "$(dirname "$0")" && pwd)
PB=$(cd "$DIR/.." && pwd)
ROOT=$(cd "$PB/../.." && pwd)
APP="$PB/fixtures/single"
# 目标平台：显式给出用 CNBX_PLATFORM / PLATFORM，缺省宿主架构。
_host_arch() { case "$(uname -m)" in aarch64|arm64) echo arm64 ;; *) echo amd64 ;; esac; }
PLATFORM="${CNBX_PLATFORM:-${PLATFORM:-linux-$(_host_arch)}}"
[ -n "${BKS_APP:-}" ] && APP="$BKS_APP"
ARCH="${PLATFORM#linux-}"
OUT="$ROOT/.cache/tests/offline-paketo-bk/$PLATFORM"
mkdir -p "$OUT"

echo "app=$APP"
echo "platform=$PLATFORM"
echo "out=$OUT"

echo "===== layout ====="
CNBX_PLATFORM="$PLATFORM" just --justfile "$PB/justfile" src="$APP" package >"$OUT/layout.log" 2>&1
echo "layout exit=$?"
cp -f "$PB/dist/$PLATFORM/s-mart.tar.gz" "$OUT/s-mart-host-layout-$ARCH.tar.gz" 2>/dev/null || true

echo "===== daemon ====="
BKS_IMAGE_EXPORT_MODE=daemon CNBX_PLATFORM="$PLATFORM" \
  just --justfile "$PB/justfile" src="$APP" package >"$OUT/daemon.log" 2>&1 || true
echo "daemon exit=$?"
cp -f "$PB/dist/$PLATFORM/s-mart.tar.gz" "$OUT/s-mart-host-daemon-$ARCH.tar.gz" 2>/dev/null || true

echo "logs: $OUT/layout.log $OUT/daemon.log"
