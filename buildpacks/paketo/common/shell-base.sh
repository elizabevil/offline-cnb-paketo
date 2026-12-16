# shell-base：所有 buildpack 共用的基础函数（镜像内 /cnb/share/shell/shell-base.sh）
#
# 只定义函数，不产生副作用；调用方负责 POSIX sh 的 set -eu 与日志口径。
#
# 目前提供：
#   resolve_app_dir  定位应用目录（CNB_APP_DIR → cwd → /workspace → /app）
#   cache_target     应用轴缓存桶名（os-应用架构-libc）
#   env_cache_target 环境轴缓存桶名（os-环境架构-libc）
#   shell_arch       环境架构（容器内 uname -m）
#   last_line        读文件最后一行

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

# libc：BP_BUILDER_LIBC 优先，缺省按是否 musl 判断
_detect_libc() {
  if [ -n "${BP_BUILDER_LIBC:-}" ]; then printf '%s\n' "${BP_BUILDER_LIBC}"; return 0; fi
  if [ -f /etc/alpine-release ] || ls /lib/ld-musl-*.so.1 >/dev/null 2>&1; then
    printf '%s\n' musl
  else
    printf '%s\n' gnu
  fi
}

# 应用轴缓存桶：产物架构（CNB_TARGET_ARCH，缺省=环境架构）
cache_target() {
  _ct_arch="${CNB_TARGET_ARCH:-}"
  [ -n "${_ct_arch}" ] || _ct_arch="$(shell_arch)"
  printf '%s-%s-%s\n' "${CNB_TARGET_OS:-linux}" "$(normalize_arch "${_ct_arch}")" "$(_detect_libc)"
}

# 环境轴缓存桶：工具链按环境架构分桶（工具链得能在构建环境里跑）
env_cache_target() {
  printf '%s-%s-%s\n' "${CNB_TARGET_OS:-linux}" "$(shell_arch)" "$(_detect_libc)"
}

# 架构两轴：环境架构=容器实际 CPU（uname -m），工具链随它；
#           应用架构=产物架构，由构建命令决定（GOARCH / wheel 平台 / npm arch）。
# buildpack 不比较两者。
# 归一：x86_64/aarch64 → amd64/arm64
normalize_arch() {
  case "$1" in
    x86_64|amd64) printf '%s\n' amd64 ;;
    aarch64|arm64) printf '%s\n' arm64 ;;
    *) printf '%s\n' "$1" ;;
  esac
}

# 环境架构：容器内 uname -m（QEMU 下也是目标架构，不是宿主架构）
shell_arch() {
  normalize_arch "$(uname -m 2>/dev/null || echo unknown)"
}

# 读文件最后一行：纯 shell，不依赖 tail（applet 缺失时错误原因不能一起丢）
last_line() {
  _ll_last=""
  [ -f "${1:-}" ] || return 0
  while IFS= read -r _ll_line || [ -n "${_ll_line}" ]; do
    _ll_last="${_ll_line}"
  done < "${1}"
  printf '%s\n' "${_ll_last}"
}
