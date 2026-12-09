#!/bin/sh
set -eu

component="${1:?component}"
variant="${2:?variant}"
platform="${3:-linux-amd64}"
registry="${REGISTRY:-localhost}"
arch="${platform#linux-}"
# 镜像 tag 形状：<arch>-<variant>-<libc>（PRT-004 §六）；runtime sidecar 恒为 gnu。
libc="${LIBC:-gnu}"
dir=$(cd "$(dirname "$0")" && pwd)
project=$(cd "$dir/../.." && pwd)
root=$(cd "$project/../.." && pwd)

archive="$root/bundle/$platform/images/runtime-$component-$variant.tar"
sh "$project/docker/runtime/load.sh" "$component" "$archive"

case "$component" in
  pind) image="$registry/offline-paketo/runtime-pind:$arch-$variant-$libc" ;;
  dind) image="$registry/offline-paketo/runtime-dind:$arch-$variant-$libc" ;;
  *) echo "unknown component: $component" >&2; exit 2 ;;
esac
"${CNB_BIN:-$root/script/bin/cnb-linux-amd64}" image exists --cli "${CONTAINER_CLI:-auto}" --image "$image" || { echo "missing image: $image" >&2; exit 1; }

ws=$(mktemp -d)
name="cnb-image-test-$component-$variant-$$"
cleanup() { "${CNB_BIN:-$root/script/bin/cnb-linux-amd64}" image rm --cli "${CONTAINER_CLI:-auto}" --name "$name" >/dev/null 2>&1 || true; rm -rf "$ws"; }
trap cleanup EXIT INT TERM

"${CNB_BIN:-$root/script/bin/cnb-linux-amd64}" image run --cli "${CONTAINER_CLI:-auto}" --detach --name "$name" --privileged --mount "$ws:/cnb/work" --image "$image" >/dev/null

socket="$ws/run/podman.sock"
[ "$component" = dind ] && socket="$ws/run/docker.sock"
i=0
while [ ! -S "$socket" ]; do
  i=$((i + 1))
  [ "$i" -le 30 ] || { echo "socket timeout: $socket" >&2; "${CNB_BIN:-$root/script/bin/cnb-linux-amd64}" image logs --cli "${CONTAINER_CLI:-auto}" --name "$name" >&2; exit 1; }
  sleep 1
done

if [ "$component" = pind ]; then
  podman --remote --url "unix://$socket" info --format '{{.Host.Arch}} {{.Store.GraphDriverName}}'
else
  docker -H "unix://$socket" info --format '{{.ServerVersion}} {{.Driver}}'
fi

echo "ok: $component/$variant"
