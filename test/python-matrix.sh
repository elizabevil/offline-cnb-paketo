#!/usr/bin/env bash
# Python 夹具离线构建矩阵（构建过程与缓存回归）
#
# 用法：
#   bash test/python-matrix.sh              # 全量
#   bash test/python-matrix.sh py-sdist     # 单个夹具
#
# 前置：builder 镜像已存在（just builder）、podman 可用、首次运行能联网下载 wheel。
# 约定：夹具的 app/sdists.txt（可选）列出只有源码包的依赖，用于下载与过滤。
set -uo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
PB="$ROOT/project/offline-paketo-bk"
FX="$PB/fixtures"
WHEELS="${BKS_TEST_WHEELS:-$ROOT/.cache/test-wheels}"
CACHE="${BKS_CACHE_HOST_DIR:-$ROOT/.cache/cnb-cache}"
MIRROR="$CACHE/targets/linux-amd64-gnu/pymirror"
LOG="$ROOT/.cache/test-logs"

pass=0 fail=0
ok() { printf '  PASS   %s\n' "$1"; pass=$((pass+1)); }
no() { printf '  FAIL   %s\n' "$1"; fail=$((fail+1)); }
has() { grep -q "$2" "$LOG/$1.log"; }

app_dirs() {
  local f=$1 d
  for d in "$FX/$f/app" "$FX/$f/web" "$FX/$f/worker"; do
    [ -d "$d" ] && printf '%s\n' "$d"
  done
}

# ── web 准备（幂等：目录非空则跳过）──────────────────────────────────────
prepare_wheels() {
  local f=$1 dst="$WHEELS/$1" tmp app
  [ -n "$(ls -A "$dst" 2>/dev/null)" ] && return 0
  mkdir -p "$dst"
  tmp=$(mktemp -d)
  local wheel_reqs=()
  while read -r app; do
    [ -f "$app/requirements.txt" ] || continue
    local out="$tmp/$(basename "$app").txt"
    if [ -f "$app/sdists.txt" ]; then
      grep -hvF -f "$app/sdists.txt" "$app/requirements.txt" >"$out"
    else
      cp "$app/requirements.txt" "$out"
    fi
    wheel_reqs+=(-r "$out")
  done < <(app_dirs "$f")
  pip3 download -q --only-binary=:all: \
    --platform manylinux_2_28_x86_64 --platform manylinux2014_x86_64 \
    --python-version 3.11 --implementation cp --abi cp311 \
    "${wheel_reqs[@]}" -d "$dst" >/dev/null 2>&1
  # 源码包（sdist-only 依赖）
  while read -r app; do
    [ -f "$app/sdists.txt" ] || continue
    pip3 download -q --no-deps --no-binary=:all: -r "$app/sdists.txt" -d "$dst" >/dev/null 2>&1
  done < <(app_dirs "$f")
  # 源码包的构建后端：离线构建隔离需要
  pip3 download -q --only-binary=:all: \
    --platform manylinux_2_28_x86_64 --platform manylinux2014_x86_64 \
    --python-version 3.11 --implementation cp --abi cp311 \
    setuptools wheel -d "$dst" >/dev/null 2>&1
  rm -rf "$tmp"
}

# ── 构建（真断网 + 离线安装）──────────────────────────────────────────────
build() {
  local f=$1
  mkdir -p "$LOG"
  ( cd "$PB" && BKS_WHEELS_DIR="$WHEELS/$f" BKS_BUILD_ENV="UV_NO_INDEX=1" \
    BKS_CONTAINER_NETWORK=none S_MART_SRC="$FX/$f" \
    timeout 1800 just package >"$LOG/$f.log" 2>&1 )
}

case_ok() {
  local f=$1
  prepare_wheels "$f"
  if build "$f"; then ok "$f 构建成功"; else no "$f 构建失败"; return; fi
  has "$f" "find-links: .*local-" && ok "$f find-links 指向 local-<hash>" || no "$f find-links 未指向 local-<hash>"
  has "$f" "no-index: true" && ok "$f 离线模式生效" || no "$f 未走离线模式"
}

case_staging() {
  local f=$1 src dst n hash
  hash=$(grep -oE 'local-[0-9a-f]{12}' "$LOG/$f.log" | head -1)
  src=$(find "$WHEELS/$f" -name '*.whl' | wc -l)
  n=$(find "$MIRROR/$hash" -name '*.whl' 2>/dev/null | wc -l)
  [ "$src" = "$n" ] && ok "$f 缓存 wheel 数与源一致（$n）" || no "$f 缓存 wheel 数 $n ≠ 源 $src"
  src=$(find "$WHEELS/$f" -name '*.tar.gz' -o -name '*.zip' | wc -l)
  if [ "$src" -gt 0 ]; then
    n=$(find "$MIRROR/$hash" -name '*.tar.gz' -o -name '*.zip' 2>/dev/null | wc -l)
    [ "$src" = "$n" ] && ok "$f 缓存 sdist 数与源一致（$n）" || no "$f 缓存 sdist 数 $n ≠ 源 $src"
  fi
}

case_reuse() {
  local f=$1 before after
  before=$(ls -d "$MIRROR"/local-* 2>/dev/null | wc -l)
  build "$f" || { no "$f 复用构建失败"; return; }
  after=$(ls -d "$MIRROR"/local-* 2>/dev/null | wc -l)
  [ "$before" = "$after" ] && ok "$f 二次构建复用缓存" || no "$f 二次构建新增目录（$before→$after）"
}

echo "== builder =="
"$ROOT/script/bin/cnb-linux-amd64" image exists --cli auto \
  --image "localhost/offline-paketo-bk/builder:amd64-debian-gnu" >/dev/null 2>&1 \
  && ok "builder 镜像存在" || { echo "  ✗ 缺少 builder，请先 just builder"; exit 1; }

targets=("$@")
[ ${#targets[@]} -eq 0 ] && targets=(py-pure py-native py-multi py-sdist py-real)

for f in "${targets[@]}"; do
  echo "== $f =="
  case_ok "$f"
  case_staging "$f"
  case_reuse "$f"
done

echo
echo "PASS=$pass FAIL=$fail"
[ "$fail" -eq 0 ]
