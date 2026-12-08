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
  local install
  install="$CACHE/targets/$(_target_dir)/python/install"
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

# 离线构建并注入额外构建期变量（用于验证 BP_* 开关）
build_with_env() {   # $1=日志/产物名 $2=应用目录 $3=wheel 目录 $4=额外 env
  local name=$1 dir=$2 wheels=$3 extra=$4
  mkdir -p "$LOG" "$OUT/$name" "$CACHE"
  ( cd "$PB" && BKS_EXTRA_BUILD_ENV="$extra" just build-offline "$dir" "$wheels" "$OUT/$name" ) \
    >"$LOG/$name.log" 2>&1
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

# uv 缓存文件数：用来判断在线构建是否真的从索引取了包
# （uv 在非 TTY 下不打印 "Download" 进度，日志断言不可靠）
_uv_cache_files() {
  find "$1" -type f 2>/dev/null | wc -l | tr -d ' '
}

case_online() {
  local f=$1 uvdir before after
  uvdir="$CACHE/targets/$(_target_dir)/python/uv"
  before="$(_uv_cache_files "$uvdir")"
  build_online "$f" || { no "$f 在线构建失败"; return; }
  ok "$f 在线构建成功"
  after="$(_uv_cache_files "$uvdir")"
  ctx "builder=$_builder_image" "target=$(_target_dir)" "log=$LOG/$f-online.log" \
      "uv 缓存文件 ${before} → ${after}"
  # 在线构建没有挂 wheel 目录，find-links 只有解释器自带与 python-backends，
  # 因此"构建成功且未启用 no-index"就证明依赖是从索引解析的；
  # 不能用 "Download" 日志判断（uv 在非 TTY 下不打印下载进度）。
  if has "$f-online" "no-index: true"; then
    no "$f 在线构建却启用了离线模式（意外注入了 UV_NO_INDEX 或 find-links）"
  else
    ok "$f 在线路径走索引（未启用 no-index）"
  fi
  if [ "${after}" -gt 0 ]; then
    ok "$f uv 缓存已写入（${after} 个文件）"
  else
    no "$f uv 缓存为空，在线构建没有走索引"
  fi
}

# 私库缺包：只给公网依赖，构建必须失败并点名缺的包
case_private_missing() {
  local f=py-private partial log
  partial="$WHEELS/py-private-public"
  log="$LOG/$f-missing.log"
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

# ── 移除解释器捆绑 setuptools ───────────────────────────────────────────
# 构建后端统一由物料 /cnb/python-backends/setuptools 提供；设了
# BP_CPYTHON_RM_SETUPTOOLS 后，解释器层那份被删掉，sdist 仍应能离线构建
# （隔离环境从物料取 setuptools）。用 py-sdist 做基线正是为了证明这一点。
case_rm_setuptools() {
  local f=py-sdist name=py-sdist-rm-setuptools dir wheels
  dir=$(fixture_of "$f") || return 1
  wheels=$(wheels_of "$f")
  if ! build_with_env "$name" "$dir" "$wheels" "BP_CPYTHON_RM_SETUPTOOLS=1"; then
    no "$name 移除 setuptools 后构建失败"
    log_tail "$name" 30
    return
  fi
  ok "$name 移除 setuptools 后构建成功（sdist 后端来自物料）"
  if has "$name" "已从解释器层移除 setuptools"; then
    ok "$name 日志确认已移除解释器层 setuptools"
  else
    no "$name 日志未出现移除记录"
    log_tail "$name" 20
  fi
  if has "$name" "no-index: true"; then
    ok "$name 仍是离线构建"
  else
    no "$name 未走离线模式"
  fi
}

# ── 多 Python 版本共存 ──────────────────────────────────────────────────
# Python 各 minor 版本互不兼容（ABI、wheel tag、ensurepip 内容都不同），
# 因此按 3.11 / 3.12 / 3.13 / 3.14 逐个覆盖，每个 minor 由 uv 解析到最新 patch。
# 同一个缓存里同时放这些解释器，验证：
#   1. 每个版本都按 app_desc 的 BP_CPYTHON_VERSION 命中自己的解释器
#   2. 版本切换（升序 + 降级回最低版本）不会复用上一个版本的解释器
#      —— cpython 层是 cache=true，被恢复后若只判断「层里已有 python3」就会沿用旧版本
#   3. 所有版本在 install/ 下共存
# 基线夹具选 py-poetry：依赖只有 py3 纯 wheel（idna），各版本都能离线装；
# 换成 py-sdist 会掺进「3.12 起 ensurepip 不再带 setuptools」这个独立问题。
# 版本列表可用 BKS_PY_VERSIONS 覆盖（默认 "3.11 3.12 3.13 3.14"）。
_py_versions() {
  local -a arr
  read -r -a arr <<< "${BKS_PY_VERSIONS:-3.11 3.12 3.13 3.14}"
  printf '%s\n' "${arr[@]}"
}

version_fixture() {   # $1=基线夹具名 $2=版本 → 输出改造后的夹具目录
  local base=$1 ver=$2 src dst
  src=$(fixture_of "$base") || return 1
  dst="$SRC/$base-$ver"
  rm -rf "$dst"
  mkdir -p "$(dirname "$dst")"
  cp -a "$src" "$dst" || return 1
  # 只改 BP_CPYTHON_VERSION 的 value 行（紧跟 name 行之后的那一行）
  sed -i '/name: BP_CPYTHON_VERSION/{n;s/value: ".*"/value: "'"$ver"'"/}' "$dst/app_desc.yaml" || return 1
  grep -q "value: \"$ver\"" "$dst/app_desc.yaml" || return 1
  printf '%s\n' "$dst"
}

# 按显式目录构建（不走 fixture_of 的夹具名约定）
build_dir() {   # $1=日志/产物名 $2=应用目录 $3=wheel 目录
  local name=$1 dir=$2 wheels=$3
  mkdir -p "$LOG" "$OUT/$name" "$CACHE"
  ( cd "$PB" && just build-offline "$dir" "$wheels" "$OUT/$name" ) >"$LOG/$name.log" 2>&1
}

cache_has_python() {   # $1=main.minor，如 3.13
  local ver=$1 d install
  install="$CACHE/targets/$(_target_dir)/python/install"
  for d in "$install"/cpython-"$ver".*; do
    [ -d "$d" ] && return 0
  done
  return 1
}

case_multi_version() {
  local base=py-poetry wheels v dir name first=""
  local -a avail=()
  wheels=$(wheels_of "$base")

  # 逐个版本联网预热解释器（首次需要下载；不可用则只跳过该版本，不中断用例）
  for v in $(_py_versions); do
    if ! dir=$(version_fixture "$base" "$v"); then
      sk "多版本：$v 夹具生成失败"
      continue
    fi
    mkdir -p "$LOG" "$OUT/py-poetry-$v-warm"
    if ! ( cd "$PB" && just build-online "$dir" "$OUT/py-poetry-$v-warm" ) \
        >"$LOG/py-poetry-$v-warm.log" 2>&1; then
      sk "多版本：$v 解释器不可用（预热失败），跳过该版本"
      continue
    fi
    avail+=("$v")
    ok "多版本：$v 解释器预热完成（$(grep_line "py-poetry-$v-warm" 'cpython complete: .*')）"
  done

  if [ ${#avail[@]} -eq 0 ]; then
    sk "多版本：没有可用的解释器版本"
    return
  fi

  # 依次离线构建：相邻两次天然构成一次版本切换；末尾再降级回最低版本
  for v in "${avail[@]}"; do
    [ -z "$first" ] && first=$v
    name="py-poetry-$v"
    if ! build_dir "$name" "$SRC/$base-$v" "$wheels"; then
      no "多版本：请求 $v 构建失败"
      log_tail "$name" 30
      continue
    fi
    if has "$name" "cpython complete: python${v}."; then
      ok "多版本：请求 $v → $(grep_line "$name" 'cpython complete: .*')"
    else
      no "多版本：请求 $v → 实际 $(grep_line "$name" 'cpython complete: .*')"
    fi
  done

  # 降级：最高版本之后再切回最低版本，同样不能被旧层黏住
  if [ ${#avail[@]} -gt 1 ]; then
    name="py-poetry-$first"
    if ! build_dir "$name" "$SRC/$base-$first" "$wheels"; then
      no "多版本：降级回 $first 构建失败"
    elif has "$name" "cpython complete: python${first}."; then
      ok "多版本：降级回 $first 正确"
    else
      no "多版本：降级回 $first → 实际 $(grep_line "$name" 'cpython complete: .*')"
    fi
  fi

  # 共存：每个预热成功的版本都要在缓存里
  for v in "${avail[@]}"; do
    if cache_has_python "$v"; then
      ok "多版本：缓存中存在 $v 解释器"
    else
      no "多版本：缓存缺少 $v 解释器（$CACHE/targets/$(_target_dir)/python/install）"
    fi
  done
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

explicit_targets=$#
targets=("$@")
[ ${#targets[@]} -eq 0 ] && targets=(py-pure py-native py-multi py-sdist py-poetry py-real py-private)
# 多版本共存用例：默认全量跑；只指定个别夹具时，仅当目标含 py-poetry 才跑
run_versions=0
run_strip=0
if [ "$explicit_targets" -eq 0 ]; then
  run_versions=1
  run_strip=1
else
  for f in "${targets[@]}"; do
    [ "$f" = "py-poetry" ] && run_versions=1
    [ "$f" = "py-sdist" ] && run_strip=1
  done
fi

# 阶段一：在线（下载依赖 + 预热解释器）
echo
echo "== phase online =="
for f in "${targets[@]}"; do
  # 私库包不在公网索引，在线构建对它没有意义
  [ "$f" = "py-private" ] && continue
  # 包根 pkgs / 应用内 vendor 的支持方案待定，先不纳入常规阶段
  if [ "$f" = "py-pkgs" ] || [ "$f" = "py-vendor" ]; then
    sk "$f 尚未接入矩阵（离线依赖目录支持方案待定）"
    continue
  fi
  echo "-- $f"
  case_online "$f" || true
done

# 阶段二：离线（断网 + UV_NO_INDEX + wheel 挂载）
echo
echo "== phase offline =="
for f in "${targets[@]}"; do
  if [ "$f" = "py-pkgs" ] || [ "$f" = "py-vendor" ]; then
    sk "$f 尚未接入矩阵（离线依赖目录支持方案待定）"
    continue
  fi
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

# 阶段四：多 Python 版本共存
if [ "$run_versions" = "1" ]; then
  echo
  echo "== phase versions =="
  case_multi_version
fi


# 阶段五：移除解释器捆绑 setuptools（BP_CPYTHON_RM_SETUPTOOLS）
if [ "$run_strip" = "1" ]; then
  echo
  echo "== phase strip =="
  case_rm_setuptools
fi

echo
echo "PASS=$pass FAIL=$fail SKIP=$skip"
[ "$fail" -eq 0 ]
