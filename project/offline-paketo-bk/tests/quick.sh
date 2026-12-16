#!/usr/bin/env bash
# 开发期快速打包验证；可通过 BKS_APP / CNBX_PLATFORM 覆盖默认值。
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

echo "app=$APP"
echo "platform=$PLATFORM"

OUT="$ROOT/.cache/tests/offline-paketo-bk/$PLATFORM"
mkdir -p "$OUT"
env CNBX_PLATFORM="$PLATFORM" just --justfile "$PB/justfile" src="$APP" package
cp -f "$PB/dist/$PLATFORM/s-mart.tar.gz" "$OUT/s-mart-host-layout-$ARCH.tar.gz"
echo "artifact: $OUT/s-mart-host-layout-$ARCH.tar.gz"
