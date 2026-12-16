#!/usr/bin/env bash
# offline-paketo 开发期快速验证：builder + plan 冒烟。
set -euo pipefail

DIR=$(cd "$(dirname "$0")" && pwd)
PB=$(cd "$DIR/.." && pwd)
ROOT=$(cd "$PB/../.." && pwd)
APP="$PB/fixtures/go-app"
# 目标平台：显式给出用 CNBX_PLATFORM / PLATFORM，缺省宿主架构。
_host_arch() { case "$(uname -m)" in aarch64|arm64) echo arm64 ;; *) echo amd64 ;; esac; }
PLATFORM="${CNBX_PLATFORM:-${PLATFORM:-linux-$(_host_arch)}}"
[ -n "${TEST_APP:-}" ] && APP="$TEST_APP"

test -e "$APP" || { echo "app not found: $APP" >&2; exit 1; }
"$ROOT/script/bin/cnb-linux-amd64" pipeline plan \
  "$PB/pipeline.toml" --platform "$PLATFORM" >/dev/null
echo "✓ offline-paketo plan smoke (${PLATFORM})"
