#!/usr/bin/env bash
# offline-paketo 开发期快速验证：builder + plan 冒烟。
set -euo pipefail

DIR=$(cd "$(dirname "$0")" && pwd)
PB=$(cd "$DIR/.." && pwd)
ROOT=$(cd "$PB/../.." && pwd)
APP="$PB/fixtures/go-app"
PLATFORM="linux-amd64"
[ -n "${TEST_APP:-}" ] && APP="$TEST_APP"
[ -n "${CNB_PLATFORM:-}" ] && PLATFORM="$CNB_PLATFORM"

test -e "$APP" || { echo "app not found: $APP" >&2; exit 1; }
"$ROOT/script/bin/cnb-linux-amd64" pipeline plan \
  "$PB/pipeline.toml" --platform "$PLATFORM" >/dev/null
echo "✓ offline-paketo plan smoke (${PLATFORM})"
