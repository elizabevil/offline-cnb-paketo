#!/bin/sh
# Python 组件共享函数库（pip-install / poetry-install 共用）
#
# 用法：. "$(cd "$(dirname -- "$0")" && pwd)/_python-sources.sh"
# 由 layout 从 buildpacks/paketo/common/python-sources.sh 注入
# （buildpack 的 bin/build 里出现 "_python-sources.sh" 才会被复制）。
# uv 契约见 _uv.sh。
#
# 约定：
#   - 函数只把结果写到 stdout；日志、告警写到 stderr
#   - 不依赖调用方的全局变量；不修改调用方的语义
#   - 失败返回非 0，由调用方决定是否致命
#
# 方言：POSIX sh（distroless builder 只有 busybox ash）。

# ── 应用目录 ────────────────────────────────────────────────────────────
# 优先 CNB_APP_DIR；其次当前目录（lifecycle 执行 buildpack 时 cwd 即应用目录，
# 排除 /cnb/* 这类 buildpack 自身目录）；最后退到常见挂载点。
resolve_app_dir() {
  if [ -n "${CNB_APP_DIR:-}" ]; then
    printf '%s\n' "${CNB_APP_DIR}"
    return 0
  fi
  _app_cwd="$(pwd)"
  case "${_app_cwd}" in
    /cnb/*) ;;
    *)
      printf '%s\n' "${_app_cwd}"
      return 0
      ;;
  esac
  for _app_cand in /workspace /app; do
    if [ -d "${_app_cand}" ]; then
      printf '%s\n' "${_app_cand}"
      return 0
    fi
  done
  printf '%s\n' /workspace
}

# ── 解释器定位 ──────────────────────────────────────────────────────────
# cpython 层把解释器树放在 <layers_root>/<buildpack_id>/python/bin。
find_python_bin() {
  _fp_root="${1:?missing layers root}"
  for _fp_bin in "${_fp_root}"/*/python/bin; do
    if [ -d "${_fp_bin}" ]; then
      printf '%s\n' "${_fp_bin}"
      return 0
    fi
  done
  return 1
}

# ── pip 分发物（pip 组件提供，唯一来源） ────────────────────────────────
# pip buildpack 把 pip wheel 放在 <layers>/<pip-bp>/pip/wheelhouse/。
# 下游建好 venv 后从这里装 pip，不再各自跑 ensurepip。
find_pip_wheelhouse() {
  _fw_root="${1:?missing layers root}"
  for _fw in "${_fw_root}"/*/pip/wheelhouse; do
    if [ -d "${_fw}" ]; then
      printf '%s\n' "${_fw}"
      return 0
    fi
  done
  return 1
}

# ── 包索引 ──────────────────────────────────────────────────────────────
resolve_index() {
  printf '%s\n' "${UV_INDEX_URL:-${PIP_INDEX_URL:-https://pypi.tuna.tsinghua.edu.cn/simple}}"
}

# ── find-links 来源解析 ─────────────────────────────────────────────────
# 优先级：
#   BP_PIP_FIND_LINKS   正式接口（空格分隔多目录）
#   PIP_FIND_LINKS      已废弃，仅告警兼容
#   BKS_PY_WHEELS_ROOT  平台注入
# 追加（始终）：
#   解释器自带的 ensurepip/_bundled —— 构建后端跟随解释器版本，
#   源码包离线构建的隔离环境直接从这里取 setuptools，不额外维护版本。
#   项目物料 /cnb/python-backends/<name>/<version>/ —— 解释器不自带的构建后端
#   （如 poetry-core），由 builder 镜像按物料铺开，这里逐个追加为 find-links。
#
# 输出：空格分隔的 find-links 目录列表（沿用 BP_PIP_FIND_LINKS 的既有契约）。
resolve_find_links() {
  _fl_app_dir="${1:?missing app dir}"
  _fl_py_bin="${2:?missing python bin}"

  _fl_list="${BP_PIP_FIND_LINKS:-}"
  if [ -z "${_fl_list}" ] && [ -n "${PIP_FIND_LINKS:-}" ]; then
    echo "  ⚠ PIP_FIND_LINKS 已废弃：请改用 BP_PIP_FIND_LINKS" >&2
    _fl_list="${PIP_FIND_LINKS}"
  fi
  if [ -z "${_fl_list}" ] && [ -d "${_fl_app_dir}/pkgs" ]; then
    echo "  ✗ 已移除 app/pkgs 自动探测：请用 BKS_WHEELS_DIR 或 BP_PIP_FIND_LINKS" >&2
    return 1
  fi
  if [ -z "${_fl_list}" ] && [ -n "${BKS_PY_WHEELS_ROOT:-}" ]; then
    _fl_list="${BKS_PY_WHEELS_ROOT}"
  fi

  for _fl_dir in "$(dirname -- "${_fl_py_bin}")"/lib/python*/ensurepip/_bundled; do
    if [ -d "${_fl_dir}" ]; then
      _fl_list="${_fl_list:+${_fl_list} }${_fl_dir}"
      break
    fi
  done

  # 项目维护的构建后端（物料）：builder 镜像按 <name>/<version>/ 铺开
  for _fl_dir in /cnb/python-backends/*/*; do
    if [ -d "${_fl_dir}" ]; then
      _fl_list="${_fl_list:+${_fl_list} }${_fl_dir}"
    fi
  done

  printf '%s\n' "${_fl_list}"
}
