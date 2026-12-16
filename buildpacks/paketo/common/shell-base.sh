# shell-base：所有 buildpack 共用的基础函数（镜像内 /cnb/share/shell/shell-base.sh）
#
# 只定义函数，不产生副作用；调用方负责 POSIX sh 的 set -eu 与日志口径。
#
# 目前提供：
#   resolve_app_dir  定位应用目录（CNB_APP_DIR → cwd → /workspace → /app）
#   cache_target     应用轴缓存桶名（os-应用架构-libc，CNB target 语义）
#   env_cache_target 环境轴缓存桶名（os-环境架构-libc，工具链/解释器按它分桶）
#   shell_arch       环境架构（容器内 uname -m）
#   last_line        读文件最后一行（不依赖 tail 外部 applet）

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
  _ct_arch="${CNB_TARGET_ARCH:-}"
  [ -n "${_ct_arch}" ] || _ct_arch="$(shell_arch)"
  printf '%s-%s-%s\n' "${CNB_TARGET_OS:-linux}" "$(normalize_arch "${_ct_arch}")" "$(_detect_libc)"
}

# 环境轴缓存桶：工具链（Go SDK、Python 解释器、Node 运行时）按环境架构分桶。
# 工具链必须在构建环境里能跑，所以它跟环境走，不跟产物架构走。
env_cache_target() {
  printf '%s-%s-%s\n' "${CNB_TARGET_OS:-linux}" "$(shell_arch)" "$(_detect_libc)"
}

# ── 架构归属 ───────────────────────────────────────────────────────────
#   环境架构  shell_arch()  容器实际跑在什么 CPU 上（uname -m）——属于**环境**：
#                       工具链（Go SDK、Python 解释器、Node 运行时）必须与它
#                       同架构，否则在环境里根本跑不起来。
#   应用架构              属于**应用**：由构建命令决定，不由 buildpack 推导。
#                       Go 走 GOARCH/GOOS 环境变量做交叉编译，Python 走 wheel
#                       平台标记，Node 走 npm 的 arch 参数。
#                       buildpack 不比较两者，也不因两者不同而报错。
#
# 归一：x86_64/aarch64 → amd64/arm64
normalize_arch() {
  case "$1" in
    x86_64|amd64) printf '%s\n' amd64 ;;
    aarch64|arm64) printf '%s\n' arm64 ;;
    *) printf '%s\n' "$1" ;;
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
