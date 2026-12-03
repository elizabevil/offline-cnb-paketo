#!/usr/bin/env bash
# Python 夹具离线构建矩阵（构建过程与缓存回归）
#
# 用法：
#   bash test/python-matrix.sh            # 全量
#   bash test/python-matrix.sh py-pure    # 单个夹具
#
# 前置：builder 镜像已存在（just builder）、podman 可用、能联网下载 wheel。
# 依赖：PASS=预期成功，XFAIL=已知缺口（当前实现不支持，修好后转 PASS）。
set -uo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
PB="$ROOT/project/offline-paketo-bk"
FX="$PB/fixtures"
WHEELS="${BKS_TEST_WHEELS:-$ROOT/.cache/test-wheels}"
CACHE="${BKS_CACHE_HOST_DIR:-$ROOT/.cache/cnb-cache}"
MIRROR="$CACHE/targets/linux-amd64-gnu/pymirror"

pass=0 fail=0 xfail=0
ok()   { printf '  PASS   %s\n' "$1"; pass=$((pass+1)); }
no()   { printf '  FAIL   %s\n' "$1"; fail=$((fail+1)); }
xf()   { printf '  XFAIL  %s\n' "$1"; xfail=$((xfail+1)); }

# ── wheel 准备（幂等：已有则跳过）──────────────────────────────────────────
prepare_wheels() {
  local f=$1 dst="$WHEELS/$1"
  [ -n "$(ls -A "$dst" 2>/dev/null)" ] && return 0
  mkdir -p "$dst"
  local reqs=("$FX/$f/app/requirements.txt")
  [ -f "$FX/$f/worker/requirements.txt" ] && reqs+=("$FX/$f/worker/requirements.txt")
  pip3 download -q --only-binary=:all: \
    --platform manylinux_2_28_x86_64 --platform manylinux2014_x86_64 \
    --python-version 3.11 --implementation cp --abi cp311 \
    "${reqs[@]/#/-r}" -d "$dst" >/dev/null 2>&1
}

# ── 构建（真断网 + 离线安装）──────────────────────────────────────────────
build() {
  local f=$1 log="$ROOT/.cache/test-logs/$1.log"
  mkdir -p "$(dirname "$log")"
  ( cd "$PB" && BKS_WHEELS_DIR="$WHEELS/$f" BKS_BUILD_ENV="UV_NO_INDEX=1" \
    BKS_CONTAINER_NETWORK=none S_MART_SRC="$FX/$f" \
    timeout 1800 just package >"$log" 2>&1 )
}

has() { grep -q "$2" "$ROOT/.cache/test-logs/$1.log"; }

case_ok() {
  local f=$1
  prepare_wheels "$f"
  if build "$f"; then ok "$f 构建成功"; else no "$f 构建失败"; return; fi
  has "$f" "find-links: .*local-" && ok "$f find-links 指向 local-<hash>" || no "$f find-links 未指向 local-<hash>"
  has "$f" "no-index: true" && ok "$f 离线模式生效" || no "$f 未走离线模式"
}

case_reuse() {
  local f=$1 before after
  before=$(ls -d "$MIRROR"/local-* 2>/dev/null | wc -l)
  build "$f" || { no "$f 复用构建失败"; return; }
  after=$(ls -d "$MIRROR"/local-* 2>/dev/null | wc -l)
  [ "$before" = "$after" ] && ok "$f 二次构建复用缓存" || no "$f 二次构建新增目录（$before→$after）"
}

case_staging() {
  local f=$1 src dst n
  src=$(find "$WHEELS/$f" -name '*.whl' | wc -l)
  dst=$(grep -oE 'local-[0-9a-f]{12}' "$ROOT/.cache/test-logs/$f.log" | head -1)
  n=$(find "$MIRROR/$dst" -name '*.whl' 2>/dev/null | wc -l)
  [ "$src" = "$n" ] && ok "$f 缓存 wheel 数与源一致（$n）" || no "$f 缓存 wheel 数 $n ≠ 源 $src"
}

case_xfail() {
  local f=$1
  prepare_wheels "$f"
  if build "$f"; then ok "$f 已支持 sdist（转为 PASS）"; else xf "$f sdist 依赖离线构建（已知缺口）"; fi
}

echo "== builder =="
script/bin/cnb-linux-amd64 image exists --cli auto --image "localhost/offline-paketo-bk/builder:amd64-debian-gnu" >/dev/null 2>&1 \
  && ok "builder 镜像存在" || { echo "  ✗ 缺少 builder，请先 just builder"; exit 1; }

targets=("$@")
[ ${#targets[@]} -eq 0 ] && targets=(py-pure py-native py-multi py-sdist py-real)

for f in "${targets[@]}"; do
  echo "== $f =="
  case "$f" in
    py-sdist|py-real) case_xfail "$f" ;;
    *) case_ok "$f"; case_staging "$f"; case_reuse "$f" ;;
  esac
done

echo
echo "PASS=$pass FAIL=$fail XFAIL=$xfail"
[ "$fail" -eq 0 ]
