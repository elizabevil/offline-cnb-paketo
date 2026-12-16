#!/usr/bin/env bash
# BK 构建方案离线条。BK 特化，不放进 cnb。
set -euo pipefail

VERSION="${1:-dev}"
VARIANT="${2:-debian}"
LIBC="${BKS_LIBC:-gnu}"
ALLOW_MISSING=0
[ "${3:-}" = "--allow-missing-runtime" ] && ALLOW_MISSING=1
DIR=$(cd "$(dirname "$0")" && pwd)
PB=$(cd "$DIR/.." && pwd)
ROOT=$(cd "$PB/../.." && pwd)
PLATFORM="${CNBX_PLATFORM:-linux-amd64}"
PLATFORM="${PLATFORM//\//-}"
ARCH="${PLATFORM#linux-}"
REGISTRY="${REGISTRY:-localhost}"
OUT="${S_MART_OUT:-$PB/dist/$PLATFORM}"
BUNDLE="${BUNDLE_DIR:-$ROOT/bundle}"
MANIFEST="${CNBX_ASSETS:-$PB/../assets.toml}"
CNB="${CNBX_BIN:-$ROOT/script/bin/cnb-linux-amd64}"
BPS="${BPS_BIN:-$ROOT/script/bin/bksmartpacker-linux-amd64}"
JUST="${JUST:-just}"
DEST="$OUT/deliver/offline-paketo-bk-$VERSION-$ARCH-$VARIANT"
BUILDER="$REGISTRY/offline-paketo-bk/builder:$ARCH-$VARIANT-$LIBC"

"$JUST" --justfile "$PB/justfile" variant="$VARIANT" builder

rm -rf "$DEST"
mkdir -p "$DEST/bin" "$DEST/images"
cp "$BPS" "$DEST/bin/bksmartpacker-linux-$ARCH"
cp "$CNB" "$DEST/bin/cnb-linux-$ARCH"

image_args=(--image "$BUILDER")
# 归档路径与镜像引用问上游项目的协议（规则只在 pipeline.toml 里写一次）
export CNBX_REPO_ROOT="$ROOT"
. "$ROOT/script/lib/protocol.sh"
UPSTREAM_PROFILE="$ROOT/project/offline-paketo/pipeline.toml"
for component in pind dind; do
  coord="$PLATFORM/$VARIANT/$LIBC"
  runtime=$(cnb_placeholder "$UPSTREAM_PROFILE" "$coord" "output.runtime-$component")
  src=$(cnb_placeholder "$UPSTREAM_PROFILE" "$coord" "artifact.runtime-$component")
  if ! "$CNB" image exists --cli auto --image "$runtime" >/dev/null 2>&1; then
    if [ -f "$src" ]; then
      "$CNB" image load --cli auto --archive "$src"
    elif [ "$ALLOW_MISSING" -eq 1 ]; then
      echo "  ! 缺少 $src，按 --allow-missing-runtime 跳过"
      continue
    else
      echo "missing runtime artifact: $src" >&2
      exit 1
    fi
  fi
  image_args+=(--image "$runtime")
done
"$CNB" image save --cli auto --format docker-archive --archive "$DEST/images/images-$ARCH-$VARIANT.tar" "${image_args[@]}"

cp "$MANIFEST" "$DEST/assets.toml"
cp "$ROOT/docs/guides/GUD-004-bk-build-delivery.md" "$DEST/README.md"
(cd "$DEST" && find . -type f ! -name SHA256SUMS -print0 | sort -z | xargs -0 sha256sum > SHA256SUMS)
mkdir -p "$OUT/deliver"
tar -C "$OUT/deliver" -czf "$OUT/deliver/offline-paketo-bk-$VERSION-$ARCH-$VARIANT.tar.gz" "offline-paketo-bk-$VERSION-$ARCH-$VARIANT"
(cd "$OUT/deliver" && sha256sum "offline-paketo-bk-$VERSION-$ARCH-$VARIANT.tar.gz" > "offline-paketo-bk-$VERSION-$ARCH-$VARIANT.tar.gz.sha256")
echo "artifact: $OUT/deliver/offline-paketo-bk-$VERSION-$ARCH-$VARIANT.tar.gz"
