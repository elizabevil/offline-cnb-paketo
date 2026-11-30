#!/bin/sh
set -eu

component="${1:?component}"
variant="${2:?variant}"
platform="${3:-linux-amd64}"
registry="${REGISTRY:-localhost}"
arch="${platform#linux-}"
dir=$(cd "$(dirname "$0")" && pwd)
project=$(cd "$dir/../.." && pwd)
root=$(cd "$project/../.." && pwd)
img="$root/bundle/$platform/images/runtime-$component-$variant.tar"

test -f "$img" || { echo "missing bundle: $img" >&2; exit 1; }
podman load -i "$img"
podman image exists "$registry/offline-paketo/runtime-$component:$arch-$variant" || {
  echo "missing image: offline-runtime-$component-$variant:$arch" >&2; exit 1; }

ws=$(mktemp -d)
name="cnb-image-test-$component-$variant-$$"
cleanup() { "${CNB_BIN:-$root/script/bin/cnb-linux-amd64}" image rm --cli "${CONTAINER_CLI:-auto}" --name "$name" >/dev/null 2>&1 || true; rm -rf "$ws"; }
trap cleanup EXIT INT TERM

podman run -d --name "$name" --privileged -v "$ws:/cnb/work" "$registry/offline-paketo/runtime-$component:$arch-$variant" >/dev/null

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
