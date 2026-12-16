#!/usr/bin/env bash
# 推荐的非 root managed runtime 测试入口。
set -euo pipefail

MODE="${BKS_TEST_MODE:-pind}"
EXPORT="${BKS_TEST_EXPORT:-layout}"
DIR=$(cd "$(dirname "$0")" && pwd)
PB=$(cd "$DIR/.." && pwd)
ROOT=$(cd "$PB/../.." && pwd)
APP="${BKS_APP:-$PB/fixtures/single}"
# 目标平台：显式给出用 CNBX_PLATFORM / PLATFORM，缺省宿主架构。
_host_arch() { case "$(uname -m)" in aarch64|arm64) echo arm64 ;; *) echo amd64 ;; esac; }
PLATFORM="${CNBX_PLATFORM:-${PLATFORM:-linux-$(_host_arch)}}"
ARCH="${PLATFORM#linux-}"
REGISTRY="${REGISTRY:-localhost}"
CACHE="${BKS_CACHE_HOST_DIR:-$ROOT/.cache/project/offline-paketo-bk/cache}"
RUNTIME_VARIANT="${BKS_RUNTIME_VARIANT:-debian}"
BUILDER_VARIANT="${BKS_BUILDER_VARIANT:-debian}"
BUILDER_LIBC="${BKS_BUILDER_LIBC:-gnu}"
WS="/tmp/cnb-managed-$MODE-$EXPORT-$$"
trap 'rm -rf "$WS"' EXIT
OUT="$ROOT/.cache/tests/offline-paketo-bk/$PLATFORM"
BPS="${BPS_BIN:-$ROOT/script/bin/bksmartpacker-linux-amd64}"
mkdir -p "$WS" "$OUT"

case "$MODE" in
  pind) IMAGE="$REGISTRY/offline-paketo/runtime-pind:$ARCH-$RUNTIME_VARIANT"; INNER="podman" ;;
  dind) IMAGE="$REGISTRY/offline-paketo/runtime-dind:$ARCH-$RUNTIME_VARIANT"; INNER="docker" ;;
  *) echo "unsupported BKS_TEST_MODE: $MODE" >&2; exit 2 ;;
esac
case "$EXPORT" in layout|daemon) ;; *) echo "unsupported BKS_TEST_EXPORT: $EXPORT" >&2; exit 2 ;; esac

if ! podman image exists "$IMAGE" 2>/dev/null; then
  echo "missing $IMAGE; run: producer runtime recipe" >&2
  exit 1
fi
BUILDER="$REGISTRY/offline-paketo-bk/builder:$ARCH-$BUILDER_VARIANT-$BUILDER_LIBC"
if ! podman image exists "$BUILDER" 2>/dev/null; then
  echo "missing $BUILDER; run: just variant=<debian|distroless> builder" >&2
  exit 1
fi

echo "mode=$MODE export=$EXPORT app=$APP platform=$PLATFORM runtime=$RUNTIME_VARIANT builder=$BUILDER_VARIANT"
extra_env=()
[ "$MODE" = dind ] && extra_env+=(BKS_INNER_CONTAINER_CLI="${BKS_INNER_CONTAINER_CLI:-/tmp/dockerbin/docker}")
env -u BKS_DOCKER_HOST_SOCK -u BKS_CONTAINER_MOUNTS \
  BKS_RUNTIME_MODE="$MODE" BKS_RUNTIME_DRIVER=managed \
  BKS_RUNTIME_IMAGE="$IMAGE" BKS_WORKSPACE_HOST_DIR="$WS" BKS_CACHE_HOST_DIR="$CACHE" \
  BKS_CONTAINER_CLI=podman "${extra_env[@]}" \
  BKS_BUILDER_USER=1000:1000 BKS_BUILDER_USERNS=keep-id \
  CNBX_PLATFORM="$PLATFORM" BKS_IMAGE_EXPORT_MODE="$EXPORT" BKS_CONTAINER_NETWORK=host \
  "$BPS" --src "$APP" --builder-image "$BUILDER" \
  --dest "$OUT/s-mart-$MODE-$EXPORT-$ARCH-$RUNTIME_VARIANT-$BUILDER_VARIANT.tar.gz" --timeout 30m
echo "artifact: $OUT/s-mart-$MODE-$EXPORT-$ARCH-$RUNTIME_VARIANT-$BUILDER_VARIANT.tar.gz"
