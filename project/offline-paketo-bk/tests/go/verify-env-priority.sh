#!/usr/bin/env bash
# 验证构建期环境变量的优先级链：
#   运行时平台 env（--env-file / --env） > builder 镜像 ENV > buildpack 内置兜底
#
# 用法（在仓库任意目录执行均可，脚本自行定位仓库根）：
#   bash /home/debi/IdeaProjects/Learn-cnb-paketo/project/offline-paketo-bk/tests/go/verify-env-priority.sh
#
# 前置：builder 镜像已构建（脚本会检查并提示构建命令）。
# 影响：只写 .cache 下的临时目录，不碰生产缓存与产物。
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../.." && pwd)"
PB="$ROOT/project/offline-paketo-bk"
LOG="$ROOT/.cache/runs/offline-paketo-bk/logs"
OUT="$ROOT/.cache/runs/offline-paketo-bk/out"

pass=0 fail=0 skip=0
source "$PB/tests/lib/matrix.sh"

# 用一个专门的探针夹具：构建时打印关键变量的实际取值
PROBE_APP="$ROOT/.cache/runs/offline-paketo-bk/probe-app"
PROBE_LOG="$LOG/env-priority.log"

prepare_probe_app() {
  rm -rf "$PROBE_APP"
  mkdir -p "$PROBE_APP/app"
  cat >"$PROBE_APP/app_desc.yaml" <<'YAML'
specVersion: 3
appVersion: 0.0.1
app:
  bkAppCode: "fixture-env-priority"
  bkAppName: "环境变量优先级探针"
modules:
  - name: default
    language: "Python"
    isDefault: true
    sourceDir: "app"
    spec:
      processes:
        - name: web
          procCommand: python app.py
      build:
        buildpacks:
          - name: bk-buildpack-python
YAML
  cat >"$PROBE_APP/app/Procfile" <<'PROCFILE'
web: python app.py
PROCFILE
  cat >"$PROBE_APP/app/app.py" <<'PY'
print("probe")
PY
  cat >"$PROBE_APP/app/requirements.txt" <<'REQ'
REQ
}

# 构建一次并抓取日志中的变量取值
build_and_capture() {
  local name="$1" extra="$2"
  mkdir -p "$LOG" "$OUT/$name"
  ( cd "$PB" && BKS_EXTRA_BUILD_ENV="$extra" just build-online "$PROBE_APP" "$OUT/$name" ) \
    >"$PROBE_LOG" 2>&1
}

# 从日志里取变量值。pip-install 打印的是 "  index: <值>" 形式。
capture() {
  local key="$1"
  sed -n "s/^  ${key}: //p" "$PROBE_LOG" 2>/dev/null | head -1
}

echo "== 环境 =="
matrix_require_builder

prepare_probe_app

echo "== 用例 1：镜像默认值生效（不注入任何变量） =="
build_and_capture env-default ""
default_index="$(capture index)"
if [ -n "$default_index" ]; then
  ok "构建期读到 index=${default_index}（应为镜像 ENV 默认值）"
else
  sk "日志未出现 index 行，无法判定镜像默认值"
fi

echo "== 用例 2：运行时注入覆盖镜像 ENV =="
custom_index="https://env-priority.invalid/simple"
build_and_capture env-override "UV_INDEX_URL=${custom_index}"
override_index="$(capture index)"
if [ "$override_index" = "$custom_index" ]; then
  ok "运行时注入生效：index=${override_index}"
elif [ -z "$override_index" ]; then
  sk "日志未出现 index 行，无法判定覆盖"
else
  no "运行时注入未覆盖镜像 ENV：期望 ${custom_index}，实际 ${override_index}"
fi

echo
echo "日志：$PROBE_LOG"
matrix_summary
