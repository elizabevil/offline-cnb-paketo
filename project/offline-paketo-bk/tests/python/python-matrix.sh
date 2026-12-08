#!/usr/bin/env bash
# Python 夹具离线构建矩阵（构建过程与缓存回归）
#
# 用法：
#   bash project/offline-paketo-bk/tests/python/python-matrix.sh              # 全量
#   bash project/offline-paketo-bk/tests/python/python-matrix.sh py-sdist     # 单个夹具
#
# 前置：builder 镜像已存在（just builder）、podman 可用、首次运行能联网取依赖。
# 隔离：缓存与产物都在 .cache/test-* 下，不碰生产缓存。
#
# 分工：
#   构建   → just build-offline / just build-online（项目 justfile）
#   依赖   → fixtures/py-wheels/（共享供给，已预置入库；仅 py-real 需现场取）
#   夹具   → fixtures/py-real/prepare.sh（microblog 现场拉取；其余夹具在仓库内）
#   断言   → lib.sh
#   本文件 → 用例编排
set -uo pipefail

ROOT=$(cd "$(dirname "$0")/../../../.." && pwd)
PB="$ROOT/project/offline-paketo-bk"
FX="$PB/fixtures"
HERE="$PB/tests/python"
SCRIPTS="$PB/scripts"
WHEELS="${BKS_TEST_WHEELS:-$ROOT/.cache/test-wheels}"
CACHE="${BKS_TEST_CACHE:-$ROOT/.cache/test-cache}"
OUT="${BKS_TEST_OUT:-$ROOT/.cache/test-out}"
LOG="${BKS_TEST_LOGS:-$ROOT/.cache/test-logs}"
SRC="${BKS_TEST_SRC:-$ROOT/.cache/test-src}"

pass=0 fail=0 skip=0
source "$HERE/lib.sh"

# ── 夹具定位 ────────────────────────────────────────────────────────────
# py-real 需现场拉取，其余是仓库内固定夹具
fixture_of() {
  if [ "$1" = "py-real" ]; then
    "$FX/py-real/prepare.sh" "$SRC"
  else
    printf '%s\n' "$FX/$1"
  fi
}

# ── 依赖 ────────────────────────────────────────────────────────────────
# 依赖预置在 fixtures/py-wheels/（各夹具共用一份，入库）；
# py-real 是上游真实项目，依赖需现场下载到 .cache/test-wheels。
wheels_of() {
  local f=$1
  if [ "$f" = "py-real" ]; then
    printf '%s\n' "$WHEELS/$f"
  else
    printf '%s\n' "$FX/py-wheels"
  fi
}

# 依赖未就绪（缺预置目录且下载失败）时，调用方记 SKIP
prepare_wheels() {
  local f=$1 dir wheels
  dir=$(fixture_of "$f") || return 1
  wheels=$(wheels_of "$f")
  [ -n "$(ls -A "$wheels" 2>/dev/null)" ] && return 0
  "$SCRIPTS/wheelhouse.sh" "$dir" "$wheels" "$f"
}

# ── 构建 ────────────────────────────────────────────────────────────────
# 宿主架构（与 builder 镜像名推导一致）
_arch() {
  case "$(uname -m)" in
    x86_64|amd64) echo amd64 ;;
    aarch64|arm64) echo arm64 ;;
    *) echo "$(uname -m)" ;;
  esac
}

# 缓存 target：与 buildpack 的 cache_target() 同规则（os-arch-libc）
_target_dir() {
  local os="${CNB_TARGET_OS:-linux}" arch libc
  arch="${CNB_TARGET_ARCH:-$(_arch)}"
  case "$arch" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
  esac
  libc="${CNB_TARGET_LIBC:-${BKS_BUILDER_LIBC:-gnu}}"
  printf '%s-%s-%s' "$os" "$arch" "$libc"
}

# 解释器预热：真断网构建要求 CPython 已在缓存里；全新缓存必须先联网预热一次。
# 用在线 recipe（原先误用 build-offline：网络 none + UV_NO_INDEX=1，新缓存必然失败）
ensure_interpreter() {
  local install="$CACHE/targets/$(_target_dir)/python/install"
  if [ -n "$(ls -A "$install" 2>/dev/null)" ]; then
    ok "解释器已就绪（$install）"
    return 0
  fi
  echo "  · 缓存无 CPython，联网预热一次"
  mkdir -p "$LOG" "$OUT/warmup" "$CACHE"
  if ( cd "$PB" && just build-online "$FX/py-pure" "$OUT/warmup" ) >"$LOG/warmup.log" 2>&1; then
    ok "解释器预热完成"
  else
    no "解释器预热失败（见 $LOG/warmup.log）"
    return 1
  fi
}

# 离线构建：真断网 + 离线安装 + 独立缓存
build() {
  local f=$1 dir wheels
  dir=$(fixture_of "$f") || return 1
  [ -n "$dir" ] || return 1
  wheels=$(wheels_of "$f")
  mkdir -p "$LOG" "$OUT/$f" "$CACHE"
  ( cd "$PB" && just build-offline "$dir" "$wheels" "$OUT/$f" ) >"$LOG/$f.log" 2>&1
}

# 在线构建：不提供 wheel 目录，uv 从索引下载并写自己的缓存
build_online() {
  local f=$1 dir
  dir=$(fixture_of "$f") || return 1
  mkdir -p "$LOG" "$OUT/$f" "$CACHE"
  ( cd "$PB" && just build-online "$dir" "$OUT/$f-online" ) >"$LOG/$f-online.log" 2>&1
}

# ── 用例 ────────────────────────────────────────────────────────────────
case_ok() {
  local f=$1 wheels
  wheels=$(wheels_of "$f")
  prepare_wheels "$f" || { sk "$f 依赖未就绪（网络或仓库不可用）"; return; }
  ctx "wheels=$wheels files=$(ls -A "$wheels" 2>/dev/null | wc -l)" \
      "builder=$_builder_image" "target=$(_target_dir)" "log=$LOG/$f.log"
  if build "$f"; then ok "$f 构建成功"; else no "$f 构建失败"; log_tail "$f" 30; return; fi
  if has "$f" "no-index: true"; then
    ok "$f 离线模式生效（$(grep_line "$f" 'no-index: .*')）"
  else
    no "$f 未走离线模式"; log_tail "$f" 20
  fi
  if has "$f" "find-links: /cnb/wheels"; then
    ok "$f find-links 指向挂载的 wheel 目录（$(grep_line "$f" 'find-links: .*')）"
  else
    no "$f find-links 未指向 /cnb/wheels（实际：$(grep_line "$f" 'find-links: .*')）"; log_tail "$f" 20
  fi
}

case_online() {
  local f=$1 uvdir
  build_online "$f" || { no "$f 在线构建失败"; return; }
  ok "$f 在线构建成功"
  uvdir="$CACHE/targets/$(_target_dir)/python/uv"
  [ -n "$(find "$uvdir" -type f -print -quit 2>/dev/null)" ] \
    && ok "$f uv 缓存已写入" || no "$f uv 缓存为空"
  ctx "builder=$_builder_image" "target=$(_target_dir)" "log=$LOG/$f-online.log"
  if has "$f-online" "Download"; then
    ok "$f 首次在线构建有下载"
  else
    sk "$f 首次构建未触发下载（缓存已热，非在线路径未走通）"
  fi
}

# 私库缺包：只给公网依赖，构建必须失败并点名缺的包
case_private_missing() {
  local f=py-private partial="$WHEELS/py-private-public" log="$LOG/$f-missing.log"
  # 每次重建：避免上次残留让"缺包"用例提前满足依赖
  rm -rf "$partial"
  mkdir -p "$partial"
  for name in requests certifi charset_normalizer idna urllib3; do
    cp "$FX/py-wheels"/${name}-*.whl "$partial"/ 2>/dev/null || true
  done
  local dir; dir=$(fixture_of "$f") || return 1
  ctx "partial=$partial files=$(ls -A "$partial" | wc -l)" "log=$log"
  ( cd "$PB" && just build-offline "$dir" "$partial" "$OUT/$f-missing" ) >"$log" 2>&1 \
    && { no "$f 缺私库包时未失败"; log_tail "$f-missing" 20; return; }
  if grep -q "cw-cornerstone" "$log"; then
    ok "$f 缺私库包时点名报错（$(grep_line "$f-missing" '.*cw-cornerstone.*')）"
  else
    no "$f 缺包报错不可读"; log_tail "$f-missing" 20
  fi
}

# 重复构建：断网下再构建一次，验证挂载参数稳定且可重复构建
# （不再声称验证缓存复用——find-links 由挂载决定，恒定）
case_repeat_build() {
  local f=$1 first second
  first=$(find_links "$f")
  build "$f" || { no "$f 重复构建失败"; log_tail "$f" 20; return; }
  second=$(find_links "$f")
  [ -n "$first" ] && [ "$first" = "$second" ] \
    && ok "$f 重复构建成功且 find-links 稳定（$first）" \
    || no "$f 重复构建 find-links 变化（$first → $second）"
}

# ── 主流程 ──────────────────────────────────────────────────────────────
echo "== 环境 =="
command -v podman >/dev/null 2>&1 || { echo "  ✗ 缺少 podman"; exit 1; }
# builder 镜像名由项目 justfile 决定（BUILDER_IMAGE / REGISTRY / CNB_PLATFORM），
# 这里用同一套规则推导，避免两处各写一份。
_builder_name() {
  local registry="${REGISTRY:-localhost}" arch target variant libc
  target="${CNB_PLATFORM:-linux-$(_arch)}"
  target="${target//\//-}"            # linux/arm64 → linux-arm64
  arch="${target#linux-}"
  case "$arch" in
    amd64|arm64) ;;
    *) echo "  ✗ 不支持的平台: $target（仅 linux-amd64 / linux-arm64）" >&2; exit 2 ;;
  esac
  variant="${BKS_BUILDER_VARIANT:-debian}"   # 默认 debian，可选 distroless
  libc="${BKS_BUILDER_LIBC:-gnu}"
  printf '%s/offline-paketo-bk/builder:%s-%s-%s\n' "$registry" "$arch" "$variant" "$libc"
}
_builder_image="${BUILDER_IMAGE:-$(_builder_name)}"
"$ROOT/script/bin/cnb-linux-amd64" image exists --cli auto \
  --image "$_builder_image" >/dev/null 2>&1 \
  && ok "builder 镜像存在（${_builder_image}）" \
  || { echo "  ✗ 缺少 builder: ${_builder_image}"; echo "    先执行 just builder"; exit 1; }
ensure_interpreter

targets=("$@")
[ ${#targets[@]} -eq 0 ] && targets=(py-pure py-native py-multi py-sdist py-real py-private)

# 阶段一：在线（下载依赖 + 预热解释器）
echo
echo "== phase online =="
for f in "${targets[@]}"; do
  # 私库包不在公网索引，在线构建对它没有意义
  [ "$f" = "py-private" ] && continue
  echo "-- $f"
  case_online "$f" || true
done

# 阶段二：离线（断网 + UV_NO_INDEX + wheel 挂载）
echo
echo "== phase offline =="
for f in "${targets[@]}"; do
  echo "-- $f"
  case_ok "$f"
  case_repeat_build "$f"
done

# 阶段三：私库缺包（目标里含 py-private 才跑）
has_private=0
for f in "${targets[@]}"; do
  [ "$f" = "py-private" ] && has_private=1
done
if [ "$has_private" = "1" ]; then
  echo
  echo "== phase private =="
  case_private_missing "py-private"
fi

echo
echo "PASS=$pass FAIL=$fail SKIP=$skip"
[ "$fail" -eq 0 ]
