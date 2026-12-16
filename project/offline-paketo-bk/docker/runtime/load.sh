#!/bin/sh
set -eu

# 用法: load.sh <pind|dind> <archive>
#
# archive 由流水线传进来（脚本阶段的 argv 是 ${artifact.<id>}），路径的唯一
# 来源是 [[images]].artifact；脚本不再自己拼 bundle 路径。
component="${1:?missing component}"
archive="${2:?missing archive path}"

test -f "$archive" || { echo "missing runtime image: $archive" >&2; exit 1; }

if [ -f "$archive.sha256" ]; then
  (cd "$(dirname "$archive")" && sha256sum -c "$(basename "$archive").sha256")
fi

dir=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$dir/../../../.." && pwd)
cnb="${CNBX_BIN:-$root/script/bin/cnb-linux-amd64}"
exec "$cnb" image load --cli "${CONTAINER_CLI:-auto}" --archive "$archive"
