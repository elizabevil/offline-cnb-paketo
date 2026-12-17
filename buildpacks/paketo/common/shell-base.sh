# shell-base：所有 buildpack 共用的基础函数（镜像内 /cnb/share/shell/shell-base.sh）
#
# 只定义函数，不产生副作用；调用方负责 POSIX sh 的 set -eu 与日志口径。
#
# 目前提供：
#   resolve_app_dir  定位应用目录（CNB_APP_DIR → cwd → /workspace → /app）
#   cache_target     缓存 target（linux-<arch>-<libc>）
#   shell_arch       壳架构（容器内 uname -m）
#   last_line        读文件最后一行

# distroless 只有 busybox：显式经 /bin/busybox 调 applet，不依赖 /bin/<applet> 链接。
# 宿主 binfmt_misc 没注册 P（preserve argv[0]）时，链接会被解析成 busybox，
# busybox 会把第一个参数当 applet 名（如 `tail -1` 报 `-1: applet not found`）。
if [ -x /bin/busybox ]; then
  for _bb_applet in arch awk basename cat cp dirname grep head id ln ls mkdir mv readlink rm sed sort tail tar timeout tr uname wc; do
    eval "${_bb_applet}() { /bin/busybox ${_bb_applet} \"\$@\"; }"
  done
  unset _bb_applet
fi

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

# 缓存 target linux-<arch>-<libc>：架构取容器内 uname -m（即 builder 镜像架构），
# libc 取镜像 ENV BP_BUILDER_LIBC，缺省探测。
cache_target() {
  printf 'linux-%s-%s\n' "$(shell_arch)" "$(_detect_libc)"
}

# 架构两轴：壳架构=容器实际 CPU（uname -m），工具链随它；
#           产物架构由构建命令决定（GOARCH / wheel 平台 / npm arch）。
# buildpack 不比较两者。
# 归一：x86_64/aarch64 → amd64/arm64
normalize_arch() {
  case "$1" in
    x86_64|amd64) printf '%s\n' amd64 ;;
    aarch64|arm64) printf '%s\n' arm64 ;;
    *) printf '%s\n' "$1" ;;
  esac
}

# 壳架构：容器内 uname -m（QEMU 下也是目标架构，不是宿主架构）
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
