#!/usr/bin/env bash
# 生产一个 runtime sidecar 变体。只属于 offline-paketo。
set -euo pipefail

COMPONENT="${1:-pind}"
VARIANT="${2:-debian}"
PLATFORM="${PLATFORM:-linux-amd64}"
ARCH="${PLATFORM#linux-}"
DIR=$(cd "$(dirname "$0")/.." && pwd)
ROOT=$(cd "$DIR/../.." && pwd)
BUNDLE="${BUNDLE_DIR:-$ROOT/bundle}"
REGISTRY="${REGISTRY:-localhost}"
CNB="${CNB_BIN:-$ROOT/script/bin/cnb-linux-amd64}"
RUNTIME_BASE="${RUNTIME_BASE:?RUNTIME_BASE required}"
PODMAN_VERSION="${PODMAN_STATIC_VERSION:-}"
DOCKER_VERSION="${DOCKER_VERSION:-}"
BUSYBOX_VERSION="${BUSYBOX_VERSION:-}"
DISTROLESS_VERSION="${DISTROLESS_VERSION:-}"
IMAGES="$BUNDLE/$PLATFORM/images"
TAG="$REGISTRY/offline-paketo/runtime-$COMPONENT:$ARCH-$VARIANT"
ARTIFACT="$IMAGES/runtime-$COMPONENT-$VARIANT.tar"

case "$COMPONENT" in pind|dind) ;; *) echo "unsupported component: $COMPONENT" >&2; exit 2 ;; esac
case "$VARIANT" in debian|distroless) ;; *) echo "unsupported variant: $VARIANT" >&2; exit 2 ;; esac

mkdir -p "$IMAGES"
if [ "$COMPONENT" = pind ]; then
  test -f "$BUNDLE/$PLATFORM/binaries/podman-static/$PODMAN_VERSION/podman-linux-$ARCH.tar.gz" || {
    echo "missing podman-static bundle" >&2; exit 1; }
fi
if [ "$COMPONENT" = dind ]; then
  test -f "$BUNDLE/$PLATFORM/binaries/docker/$DOCKER_VERSION/docker/dockerd" || {
    echo "missing docker bundle" >&2; exit 1; }
fi
if [ "$VARIANT" = distroless ]; then
  test -f "$BUNDLE/$PLATFORM/binaries/distroless-static/$DISTROLESS_VERSION/distroless-static-debian13.tar" || {
    echo "missing distroless-static bundle" >&2; exit 1; }
  test -f "$BUNDLE/$PLATFORM/binaries/busybox-static/$BUSYBOX_VERSION/busybox" || {
    echo "missing busybox-static bundle" >&2; exit 1; }
  "$CNB" image load --cli auto --archive "$BUNDLE/$PLATFORM/binaries/distroless-static/$DISTROLESS_VERSION/distroless-static-debian13.tar" >/dev/null
fi

args=(
  image build --cli auto
  --platform "linux/$ARCH"
  --file "$DIR/docker/variants/$VARIANT/runtime-$COMPONENT.dockerfile"
  --tag "$TAG"
  --build-arg "BUNDLE_ARCH=$PLATFORM"
  --build-context "bundle=$BUNDLE"
  --build-context "runtime=$DIR/docker/runtime"
  --context "$DIR"
)
if [ "$VARIANT" = distroless ]; then
  args+=(--build-arg "BASE_IMAGE_TAG=gcr.io/distroless/static-$DISTROLESS_VERSION:latest" --build-arg "BUSYBOX_VERSION=$BUSYBOX_VERSION")
else
  args+=(--build-arg "BASE_IMAGE_TAG=$RUNTIME_BASE" --build-arg "BUSYBOX_VERSION=$BUSYBOX_VERSION")
fi
if [ "$COMPONENT" = pind ]; then
  args+=(--build-arg "PODMAN_STATIC_VERSION=$PODMAN_VERSION" --build-arg "PODMAN_STATIC_ARCH=$ARCH")
else
  args+=(--build-arg "DOCKER_VERSION=$DOCKER_VERSION")
fi

"$CNB" "${args[@]}"
"$CNB" image save --cli auto --image "$TAG" --archive "$ARTIFACT"
(cd "$IMAGES" && sha256sum "$(basename "$ARTIFACT")" > "$(basename "$ARTIFACT").sha256")
echo "artifact: $ARTIFACT"
