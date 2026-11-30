#!/bin/sh
set -eu

# 用法: load.sh <pind|dind> [platform]
# 变体由 RUNTIME_VARIANT 选择，默认 debian。
component="${1:?missing component}"
platform="${2:-linux-amd64}"
variant="${RUNTIME_VARIANT:-debian}"

dir=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$dir/../../../.." && pwd)
images="$root/bundle/$platform/images"

img="$images/runtime-$component-$variant.tar"
# 兼容旧的无变体产物
if [ ! -f "$img" ]; then
  img="$images/runtime-$component.tar"
fi
test -f "$img" || { echo "missing runtime image: $img" >&2; exit 1; }

if [ -f "$img.sha256" ]; then
  (cd "$(dirname "$img")" && sha256sum -c "$(basename "$img").sha256")
fi

cnb="${CNB_BIN:-$root/script/bin/cnb-linux-amd64}"
exec "$cnb" image load --cli "${CONTAINER_CLI:-auto}" --archive "$img"
