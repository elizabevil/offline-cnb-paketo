#!/usr/bin/env bash
# BK 构建方案离线条。BK 特化，不放进 cnb。
set -euo pipefail

VERSION="${1:-dev}"
VARIANT="${2:-debian}"
DIR=$(cd "$(dirname "$0")" && pwd)
PB=$(cd "$DIR/.." && pwd)
ROOT=$(cd "$PB/../.." && pwd)
PLATFORM="${BKS_PLATFORM:-linux-amd64}"
PLATFORM="${PLATFORM//\//-}"
ARCH="${PLATFORM#linux-}"
REGISTRY="${REGISTRY:-localhost}"
OUT="${S_MART_OUT:-$PB/dist/$PLATFORM}"
BUNDLE="${BUNDLE_DIR:-$ROOT/bundle}"
MANIFEST="${CNB_ASSETS:-$PB/../assets.toml}"
CNB="${CNB_BIN:-$ROOT/script/bin/cnb-linux-amd64}"
BPS="${BPS_BIN:-$ROOT/script/bin/bksmartpacker-linux-amd64}"
JUST="${JUST:-just}"
DEST="$OUT/deliver/offline-paketo-bk-$VERSION-$ARCH-$VARIANT"
BUILDER="$REGISTRY/offline-paketo-bk/builder:$ARCH-$VARIANT"

command -v podman >/dev/null || { echo "missing podman" >&2; exit 1; }
"$JUST" --justfile "$PB/justfile" builder "$VARIANT"

rm -rf "$DEST"
mkdir -p "$DEST/bin" "$DEST/images" "$DEST/project"
cp "$BPS" "$DEST/bin/bksmartpacker-linux-$ARCH"
cp "$CNB" "$DEST/bin/cnb-linux-$ARCH"

image_list="$BUILDER"
for component in pind dind; do
  runtime="$REGISTRY/offline-paketo/runtime-$component:$ARCH-$VARIANT"
  src="$BUNDLE/$PLATFORM/images/runtime-$component-$VARIANT.tar"
  if ! podman image exists "$runtime" >/dev/null 2>&1; then
    if [ -f "$src" ]; then
      "$CNB" image load --cli auto --archive "$src"
    else
      echo "  ! 缺少 $src，跳过"
      continue
    fi
  fi
  image_list="$image_list $runtime"
done
podman save --format docker-archive -o "$DEST/images/images-$ARCH-$VARIANT.tar" $image_list

cp "$PB/pipeline.toml" "$DEST/project/pipeline.toml"
cp "$MANIFEST" "$DEST/assets.toml"
cp "$ROOT/docs/guides/bk-build-delivery.md" "$DEST/README.md"
(cd "$DEST" && find . -type f ! -name SHA256SUMS -print0 | sort -z | xargs -0 sha256sum > SHA256SUMS)
mkdir -p "$OUT/deliver"
tar -C "$OUT/deliver" -czf "$OUT/deliver/offline-paketo-bk-$VERSION-$ARCH-$VARIANT.tar.gz" "offline-paketo-bk-$VERSION-$ARCH-$VARIANT"
(cd "$OUT/deliver" && sha256sum "offline-paketo-bk-$VERSION-$ARCH-$VARIANT.tar.gz" > "offline-paketo-bk-$VERSION-$ARCH-$VARIANT.tar.gz.sha256")
echo "artifact: $OUT/deliver/offline-paketo-bk-$VERSION-$ARCH-$VARIANT.tar.gz"
