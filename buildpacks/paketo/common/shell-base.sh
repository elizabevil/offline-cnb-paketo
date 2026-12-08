# shell-base：所有 buildpack 共用的基础函数（镜像内 /cnb/share/shell/shell-base.sh）
#
# 只定义函数，不产生副作用；调用方负责 POSIX sh 的 set -eu 与日志口径。
#
# 目前提供：
#   resolve_app_dir  定位应用目录（CNB_APP_DIR → cwd → /workspace → /app）
#   cache_target     跨构建缓存的 target 目录名（os-arch-libc）

# 应用目录：优先 CNB_APP_DIR，其次常见挂载点（/workspace 或 /app）
resolve_app_dir() {
  if [ -n "${CNB_APP_DIR:-}" ]; then printf '%s\n' "${CNB_APP_DIR}"; return 0; fi
  # lifecycle 执行 buildpack 时 cwd 就是应用目录（/cnb/* 除外）
  case "$(pwd)" in
    /cnb/*) ;;
    *) pwd; return 0 ;;
  esac
  for _rad in /workspace /app; do
    [ -d "${_rad}" ] && { printf '%s\n' "${_rad}"; return 0; }
  done
  printf '%s\n' /workspace
}

# 跨构建缓存的 target：os-arch-libc（与 bksmartpacker 的缓存布局一致）
cache_target() {
  _ct_os="${CNB_TARGET_OS:-linux}"
  _ct_arch="${CNB_TARGET_ARCH:-$(uname -m)}"
  case "${_ct_arch}" in
    x86_64|amd64) _ct_arch=amd64 ;;
    aarch64|arm64) _ct_arch=arm64 ;;
  esac
  _ct_libc="${CNB_TARGET_LIBC:-}"
  if [ -z "${_ct_libc}" ]; then
    if [ -f /etc/alpine-release ] || ls /lib/ld-musl-*.so.1 >/dev/null 2>&1; then
      _ct_libc=musl
    else
      _ct_libc=gnu
    fi
  fi
  printf '%s-%s-%s\n' "${_ct_os}" "${_ct_arch}" "${_ct_libc}"
}
