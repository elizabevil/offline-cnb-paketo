#!/bin/sh
# 构建期 uv 唯一契约（单一真源）
#
# 本文件不在仓库内直接 source：layout 阶段由 project/common.just 的 layout 配方
# 复制到每个「bin/build 里出现 _uv.sh」的 buildpack 的 bin/_uv.sh。
# buildpack 脚本里的统一写法：
#   . "$(cd "$(dirname -- "$0")" && pwd)/_uv.sh"
#
# 统一的内容：
#   1. target（os-arch-libc）计算 —— 取代各脚本里的重复实现
#   2. uv 可执行文件定位（UV_BIN > PATH > 常见路径）
#   3. uv 缓存目录：<cache>/targets/<target>/python/uv，构建期所有 buildpack 共用一个
#   4. 下载超时与 Python 运行时镜像
#   5. 唯一执行入口 uv_run
#
# 方言：POSIX sh。builder 的 distroless 变体只有 busybox ash，没有 bash。
# 退出码：函数失败返回非 0，由调用方决定是否致命；不使用 exit。

# ── target：os-arch-libc ────────────────────────────────────────────────
# 与 cache-layout 契约一致：同一 target 才能复用 <cache>/targets/<target>。
cache_target() {
  _uv_os="${CNB_TARGET_OS:-linux}"
  _uv_arch="${CNB_TARGET_ARCH:-$(uname -m)}"
  case "${_uv_arch}" in
    x86_64|amd64) _uv_arch=amd64 ;;
    aarch64|arm64) _uv_arch=arm64 ;;
  esac
  _uv_libc="${CNB_TARGET_LIBC:-}"
  if [ -z "${_uv_libc}" ]; then
    if [ -f /etc/alpine-release ]; then
      _uv_libc=musl
    else
      _uv_libc=gnu
      for _uv_c in /lib/ld-musl-*.so.1; do
        if [ -e "${_uv_c}" ]; then _uv_libc=musl; break; fi
      done
    fi
  fi
  printf '%s-%s-%s\n' "${_uv_os}" "${_uv_arch}" "${_uv_libc}"
}

# ── uv 可执行文件 ───────────────────────────────────────────────────────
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
# 契约见 docs/design/base/cache-layout.md：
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
  export UV_CACHE_DIR UV_HTTP_TIMEOUT
  _uv_ready=1
}

uv_run() {
  uv_init || return 1
  if [ "${BP_LOG_LEVEL:-}" = "debug" ]; then
    echo "  · debug: uv $*" >&2
  fi
  "${_uv_exe}" "$@"
}

# 带超时执行：timeout 只能包裹外部命令，不能用 shell 函数，
# 因此这里直接调用已定位好的 uv 可执行文件。
# $1 = 超时秒数，其余为 uv 参数
uv_run_timeout() {
  _uv_to="${1:?missing timeout}"
  shift
  uv_init || return 1
  if [ "${BP_LOG_LEVEL:-}" = "debug" ]; then
    echo "  · debug: timeout ${_uv_to} uv $*" >&2
  fi
  timeout "${_uv_to}" "${_uv_exe}" "$@"
}

# ── uv python install 专用环境（仅 cpython buildpack 使用）──────────────
# $1 = 解释器落地目录（跨构建复用的持久缓存）
uv_python_install_setup() {
  _uv_dir="${1:?missing python install dir}"
  UV_PYTHON_INSTALL_DIR="${_uv_dir}"
  UV_PYTHON_INSTALL_MIRROR="${UV_PYTHON_INSTALL_MIRROR:-https://gh-proxy.com/https://github.com/astral-sh/python-build-standalone/releases/download}"
  export UV_PYTHON_INSTALL_DIR UV_PYTHON_INSTALL_MIRROR
  if [ -n "${UV_PYTHON_DOWNLOADS_JSON_URL:-}" ]; then
    export UV_PYTHON_DOWNLOADS_JSON_URL
  fi
}
