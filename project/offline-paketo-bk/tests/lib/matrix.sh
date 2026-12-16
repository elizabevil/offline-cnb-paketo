#!/usr/bin/env bash
# shellcheck disable=SC2034  # 本文件导出的路径变量由调用方使用
# 语言矩阵共享脚手架（被 tests/python、tests/go、tests/node 的 *-matrix.sh source）
#
# 提供：
#   - 路径与 target 推导（ROOT/PB/FX/CACHE/OUT/LOG…；os-arch-libc）
#   - 断言与日志 helper（ok/no/sk/ctx/log_tail/grep_line/has，计数器由调用方初始化）
#   - builder 镜像名推导与存在性检查
#   - 构建封装（真断网离线 / 联网在线），可注入额外构建期变量
#   - 结果汇总
#
# 调用方要求：先 `set -uo pipefail` 与 `pass=0 fail=0 skip=0`，再 source 本文件。

# ── 路径 ────────────────────────────────────────────────────────────────
# 这些变量给调用方使用（本文件内只用其中一部分）
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../.." && pwd)
PB="$ROOT/project/offline-paketo-bk"
FX="$PB/fixtures"
SCRIPTS="$PB/scripts"
CACHE="${BKS_TEST_CACHE:-$ROOT/.cache/project/offline-paketo-bk/matrix-cache}"
OUT="${BKS_TEST_OUT:-$ROOT/.cache/runs/offline-paketo-bk/out}"
LOG="${BKS_TEST_LOGS:-$ROOT/.cache/runs/offline-paketo-bk/logs}"
SRC="${BKS_TEST_SRC:-$ROOT/.cache/deps/upstream}"

# ── 断言 ────────────────────────────────────────────────────────────────
# 失败信息累积起来，末尾统一汇总（否则只能在上百行输出里翻）
MATRIX_FAILS=()

ok() { printf '  PASS   %s\n' "$1"; pass=$((pass+1)); }
no() {
  printf '  FAIL   %s\n' "$1"
  fail=$((fail+1))
  MATRIX_FAILS+=("$1")
}
sk() { printf '  SKIP   %s\n' "$1"; skip=$((skip+1)); }

# ctx <键>=<值> ...：打印用例上下文（builder、平台、日志路径等），可审计
ctx() {
  local kv
  for kv in "$@"; do printf '         %s\n' "$kv"; done
}

# log_tail <日志名> [行数]：失败时打印日志尾部
log_tail() {
  local name="$1" n="${2:-30}"
  [ -f "$LOG/$name.log" ] || return 0
  printf '         ── %s 末尾 %s 行 ──\n' "$LOG/$name.log" "$n" >&2
  tail -n "$n" "$LOG/$name.log" >&2
}

# grep_line <日志名> <正则>：打印命中行（断言的实际值，而非仅布尔）
grep_line() { grep -oE "$2" "$LOG/$1.log" 2>/dev/null | head -1; }

# has <日志名> <正则>：日志中是否命中
has() { grep -q "$2" "$LOG/$1.log"; }

# ── 平台 ────────────────────────────────────────────────────────────────
# 宿主架构（与 builder 镜像名推导一致）
_arch() {
  case "$(uname -m)" in
    x86_64|amd64) echo amd64 ;;
    aarch64|arm64) echo arm64 ;;
    *) echo "$(uname -m)" ;;
  esac
}

# 目标平台：显式给出用 CNBX_PLATFORM / PLATFORM，缺省宿主架构。
# 统一成 linux-<arch>（linux/arm64 与 linux-arm64 都接受）。
_platform() {
  local p="${CNBX_PLATFORM:-${PLATFORM:-linux-$(_arch)}}"
  printf '%s' "${p//\//-}"
}

# 缓存 target：与 buildpack 的 cache_target() 同规则（os-arch-libc）
_target_dir() {
  local os="${CNB_TARGET_OS:-linux}" arch libc
  arch="${CNB_TARGET_ARCH:-$(_platform)}"
  arch="${arch#linux-}"                # 允许写成 linux-arm64
  case "$arch" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
  esac
  libc="${BP_BUILDER_LIBC:-${BKS_BUILDER_LIBC:-gnu}}"
  printf '%s-%s-%s' "$os" "$arch" "$libc"
}

# builder 镜像名：与项目 justfile 同规则（REGISTRY / CNBX_PLATFORM / 变体 / libc）
matrix_builder_name() {
  local registry="${REGISTRY:-localhost}" arch target variant libc
  target="$(_platform)"
  arch="${target#linux-}"
  case "$arch" in
    amd64|arm64) ;;
    *) echo "  ✗ 不支持的平台: $target（仅 linux-amd64 / linux-arm64）" >&2; exit 2 ;;
  esac
  variant="${BKS_BUILDER_VARIANT:-debian}"
  libc="${BKS_BUILDER_LIBC:-gnu}"
  printf '%s/offline-paketo-bk/builder:%s-%s-%s\n' "$registry" "$arch" "$variant" "$libc"
}

# 校验 builder 存在；不存在直接退出（缺失时跑矩阵没有意义）
matrix_require_builder() {
  _builder_image="${BUILDER_IMAGE:-$(matrix_builder_name)}"
  "$ROOT/script/bin/cnb-linux-amd64" image exists --cli auto \
    --image "$_builder_image" >/dev/null 2>&1 \
    && ok "builder 镜像存在（${_builder_image}）" \
    || { echo "  ✗ 缺少 builder: ${_builder_image}"; echo "    先执行 just builder"; exit 1; }
}

# ── 构建 ────────────────────────────────────────────────────────────────
# 真断网离线构建。$1=日志名/产物名 $2=应用目录 $3=wheel 目录（可为空）$4=额外构建期变量
matrix_build_offline() {
  local name="$1" dir="$2" wheels="${3:-}" extra="${4:-}"
  mkdir -p "$LOG" "$OUT/$name" "$CACHE"
  ( cd "$PB" &&
    BKS_EXTRA_BUILD_ENV="$extra" just src="$dir" wheels="$wheels" out="$OUT/$name" build-offline ) \
    >"$LOG/$name.log" 2>&1
}

# 联网在线构建（不带 wheel 目录，由工具从索引/镜像下载）。
# $1=日志名/产物名 $2=应用目录 $3=额外构建期变量（可空，用于版本切换）
matrix_build_online() {
  local name="$1" dir="$2" extra="${3:-}"
  mkdir -p "$LOG" "$OUT/$name" "$CACHE"
  ( cd "$PB" &&
    BKS_EXTRA_BUILD_ENV="$extra" just src="$dir" out="$OUT/$name" build-online ) >"$LOG/$name.log" 2>&1
}

# ── 结果 ────────────────────────────────────────────────────────────────
matrix_summary() {
  echo
  if [ "${fail}" -gt 0 ] && [ "${#MATRIX_FAILS[@]}" -gt 0 ]; then
    echo "== 失败清单 =="
    _ms_i=0
    for _ms_m in "${MATRIX_FAILS[@]}"; do
      _ms_i=$((_ms_i + 1))
      printf '  %2d) %s\n' "${_ms_i}" "${_ms_m}"
    done
    echo
  fi
  echo "PASS=$pass FAIL=$fail SKIP=$skip"
  [ "$fail" -eq 0 ]
}
