#!/bin/sh
set -eu

component="${1:?component}"
variant="${2:?variant}"
platform="${3:-linux-amd64}"
# runtime sidecar 恒为 gnu。
libc="${LIBC:-gnu}"
dir=$(cd "$(dirname "$0")" && pwd)
project=$(cd "$dir/../.." && pwd)
root=$(cd "$project/../.." && pwd)

# 归档路径问本项目（读入的产物），镜像引用问上游项目（产出的身份）
CNBX_REPO_ROOT="$root"
. "$root/script/lib/protocol.sh"
coord="$platform/$variant/$libc"
archive=$(cnb_placeholder "$project/pipeline.toml" "$coord" "artifact.runtime-$component") || {
  echo "protocol has no artifact.runtime-$component for $coord" >&2; exit 1; }
image=$(cnb_placeholder "$root/project/offline-paketo/pipeline.toml" "$coord" "output.runtime-$component") || {
  echo "upstream protocol has no output.runtime-$component for $coord" >&2; exit 1; }
sh "$project/docker/runtime/load.sh" "$component" "$archive"
"${CNBX_BIN:-$root/script/bin/cnb-linux-amd64}" image exists --cli "${CONTAINER_CLI:-auto}" --image "$image" || { echo "missing image: $image" >&2; exit 1; }

ws=$(mktemp -d)
name="cnb-image-test-$component-$variant-$$"
cleanup() { "${CNBX_BIN:-$root/script/bin/cnb-linux-amd64}" image rm --cli "${CONTAINER_CLI:-auto}" --name "$name" >/dev/null 2>&1 || true; rm -rf "$ws"; }
trap cleanup EXIT INT TERM

"${CNBX_BIN:-$root/script/bin/cnb-linux-amd64}" image run --cli "${CONTAINER_CLI:-auto}" --detach --name "$name" --privileged --mount "$ws:/cnb/work" --image "$image" >/dev/null

socket="$ws/run/podman.sock"
[ "$component" = dind ] && socket="$ws/run/docker.sock"
i=0
while [ ! -S "$socket" ]; do
  i=$((i + 1))
  [ "$i" -le 30 ] || { echo "socket timeout: $socket" >&2; "${CNBX_BIN:-$root/script/bin/cnb-linux-amd64}" image logs --cli "${CONTAINER_CLI:-auto}" --name "$name" >&2; exit 1; }
  sleep 1
done

if [ "$component" = pind ]; then
  podman --remote --url "unix://$socket" info --format '{{.Host.Arch}} {{.Store.GraphDriverName}}'
else
  docker -H "unix://$socket" info --format '{{.ServerVersion}} {{.Driver}}'
fi

echo "ok: $component/$variant"
