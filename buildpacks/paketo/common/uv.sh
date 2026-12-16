#!/bin/sh
# 构建期 uv 唯一契约（单一真源）
#
# 由 builder 镜像铺到 /cnb/share/shell/uv.sh，buildpack 脚本里的统一写法：
#   CNBX_SHELL_DIR="${CNBX_SHELL_DIR:-/cnb/share/shell}"
#   . "${CNBX_SHELL_DIR}/uv.sh"
#
# 统一的内容：
#   1. target（os-arch-libc）计算 —— 取代各脚本里的重复实现
#   2. uv 可执行文件定位（UV_BIN > PATH > 常见路径）
#   3. uv 缓存目录：<cache>/targets/<target>/python/uv，构建期所有 buildpack 共用一个
#   4. 下载超时与 Python 运行时镜像
#   5. 唯一执行入口 uv_run
#   6. UV_LIBC 固定为目标 libc：uv 自行探测 libc 依赖 /bin/sh 等二进制带 ELF
#      解释器，distroless 的 busybox 是静态链接，探测会直接失败
#
# 方言：POSIX sh。builder 的 distroless 变体只有 busybox ash，没有 bash。
# 退出码：函数失败返回非 0，由调用方决定是否致命；不使用 exit。

# ── target：os-arch-libc ────────────────────────────────────────────────
# 与 cache-layout 契约一致：同一 target 才能复用 <cache>/targets/<target>。

# ── uv 可执行文件 ───────────────────────────────────────────────────────
# 公共库由 builder 镜像铺在 /cnb/share/shell（宿主调试可用 CNBX_SHELL_DIR 覆盖）
CNBX_SHELL_DIR="${CNBX_SHELL_DIR:-/cnb/share/shell}"
# shellcheck source=/dev/null
. "${CNBX_SHELL_DIR}/shell-base.sh"

uv_bin() {
  if [ -n "${UV_BIN:-}" ]; then
    printf '%s\n' "${UV_BIN}"
    return 0
  fi
  _uv_cand="$(command -v uv 2>/dev/null || true)"
  if [ -n "${_uv_cand}" ]; then
    printf '%s\n' "${_uv_cand}"
    return 0
  fi
  for _uv_cand in /usr/local/bin/uv /cnb/tools/uv; do
    if [ -x "${_uv_cand}" ]; then
      printf '%s\n' "${_uv_cand}"
      return 0
    fi
  done
  return 1
}

# ── 统一缓存目录 ────────────────────────────────────────────────────────
# 契约见 docs/design/base/DES-004-cache-layout.md：
#   targets/<t>/python/uv   uv 自管缓存（构建期所有 buildpack 共用这一个）
#   targets/<t>/python/install   cpython 解释器，与本函数无关
uv_cache_dir() {
  printf '%s/targets/%s/python/uv\n' "${CNB_CACHE_DIR:-/layers/cache}" "$(cache_target)"
}

# ── 统一环境 + 唯一执行入口 ─────────────────────────────────────────────
# 所有构建期 uv 调用都必须经 uv_run / uv_run_timeout；
# 环境只在这里设置一次，调用方显式设置的 UV_CACHE_DIR / UV_HTTP_TIMEOUT 优先。
uv_init() {
  if [ -n "${_uv_ready:-}" ]; then return 0; fi
  _uv_exe="$(uv_bin)" || {
    echo "  ✗ 未找到 uv 可执行文件：设置 UV_BIN 或把 uv 放进 PATH" >&2
    return 1
  }
  UV_CACHE_DIR="${UV_CACHE_DIR:-$(uv_cache_dir)}"
  UV_HTTP_TIMEOUT="${UV_HTTP_TIMEOUT:-60}"
  # 缓存挂在 /layers/cache（宿主卷），venv 在 /layers（overlay），两者不同文件系统，
  # 硬链接必然失败并退化为复制 + 打 warning。这里显式用 copy，行为确定、日志干净。
  UV_LINK_MODE="${UV_LINK_MODE:-copy}"
  # uv 在 Linux 上通过解析 /bin/sh 等二进制的 ELF 解释器判断 glibc/musl；
  # distroless builder 的 /bin/sh 是指向静态 busybox 的软链，没有 PT_INTERP，
  # 会导致 `uv python install` 报 "Failed to determine the libc"。
  # 这里直接把已知的目标 libc 交给 uv（UV_LIBC=gnu|musl），跳过探测。
  if [ -z "${UV_LIBC:-}" ]; then
    UV_LIBC="$(_detect_libc)"
  fi
  export UV_CACHE_DIR UV_HTTP_TIMEOUT UV_LINK_MODE UV_LIBC
  _uv_ready=1
}

uv_run() {
  uv_init || return 1
  uv_log_cmd uv "$@"
  "${_uv_exe}" "$@"
}

# 带超时执行：timeout 只能包裹外部命令，不能用 shell 函数，
# 因此这里直接调用已定位好的 uv 可执行文件。
# $1 = 超时秒数，其余为 uv 参数
uv_run_timeout() {
  _uv_to="${1:?missing timeout}"
  shift
  uv_init || return 1
  uv_log_cmd "timeout ${_uv_to} uv" "$@"
  timeout "${_uv_to}" "${_uv_exe}" "$@"
}

# 打印一行「环境变量 + 命令」，可直接复制运行。
# 不用 $*：buildpack 会把 IFS 设成换行+制表符，$* 会把命令拆成多行。
uv_log_cmd() {
  _ulc_head="$1"
  shift
  printf '  ·' >&2
  for _ulc_key in UV_CACHE_DIR UV_LIBC UV_LINK_MODE UV_HTTP_TIMEOUT \
    UV_PYTHON_INSTALL_DIR UV_PYTHON_INSTALL_MIRROR UV_INDEX_URL UV_EXTRA_INDEX_URL \
    UV_NO_INDEX UV_PYTHON_DOWNLOADS_JSON_URL UV_BIN; do
    eval "_ulc_val=\${${_ulc_key}:-}"
    [ -n "${_ulc_val}" ] || continue
    _ulc_print_assign "${_ulc_key}" "${_ulc_val}"
  done
  printf ' %s' "${_ulc_head}" >&2
  for _ulc_arg in "$@"; do
    _ulc_print_arg "${_ulc_arg}"
  done
  printf '\n' >&2
}

# 打印一个参数：只有 shell 安全字符时不加引号，否则用单引号包起来（可直接复制运行）。
_ulc_print_arg() {
  case "$1" in
    ""|*[!A-Za-z0-9_./:=@%+-]*) printf " '%s'" "$1" >&2 ;;
    *) printf ' %s' "$1" >&2 ;;
  esac
}

# 打印 KEY=VALUE；值需要时只给值加引号（KEY='VALUE' 才能被 shell 当成赋值）。
_ulc_print_assign() {
  case "$2" in
    ""|*[!A-Za-z0-9_./:=@%+-]*) printf " %s='%s'" "$1" "$2" >&2 ;;
    *) printf ' %s=%s' "$1" "$2" >&2 ;;
  esac
}

# ── uv python install 专用环境（仅 cpython buildpack 使用）──────────────
# $1 = 解释器落地目录（跨构建复用的持久缓存）
uv_python_install_setup() {
  _uv_dir="${1:?missing python install dir}"
  UV_PYTHON_INSTALL_DIR="${_uv_dir}"
  # 默认值来自 builder 镜像 ENV（可用 --build-arg 覆盖）；未提供时回退内置值
  UV_PYTHON_INSTALL_MIRROR="${UV_PYTHON_INSTALL_MIRROR:-https://gh-proxy.com/https://github.com/astral-sh/python-build-standalone/releases/download}"
  export UV_PYTHON_INSTALL_DIR UV_PYTHON_INSTALL_MIRROR
  if [ -n "${UV_PYTHON_DOWNLOADS_JSON_URL:-}" ]; then
    export UV_PYTHON_DOWNLOADS_JSON_URL
  fi
}
