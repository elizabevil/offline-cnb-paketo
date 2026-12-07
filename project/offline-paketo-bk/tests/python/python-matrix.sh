#!/usr/bin/env bash
# Python 夹具离线构建矩阵（构建过程与缓存回归）
#
# 用法：
#   bash project/offline-paketo-bk/tests/python/python-matrix.sh              # 全量
#   bash project/offline-paketo-bk/tests/python/python-matrix.sh py-sdist     # 单个夹具
#   BKS_TEST_UPDATE_HASHES=1 bash .../python-matrix.sh   # 重建哈希清单
#
# 前置：builder 镜像已存在（just builder）、podman 可用、首次运行能联网取依赖。
# 隔离：缓存与产物都在 .cache/test-* 下，不碰生产缓存。
# 夹具：py-real 不存第三方源码，按 microblog.sha 钉住的提交现场拉取。
set -uo pipefail

ROOT=$(cd "$(dirname "$0")/../../.." && pwd)
PB="$ROOT/project/offline-paketo-bk"
FX="$PB/fixtures"
WHEELS="${BKS_TEST_WHEELS:-$ROOT/.cache/test-wheels}"
CACHE="${BKS_TEST_CACHE:-$ROOT/.cache/test-cache}"
OUT="$ROOT/.cache/test-out"
LOG="$ROOT/.cache/test-logs"
SRC="$ROOT/.cache/test-src"
MIRROR="$CACHE/targets/linux-amd64-gnu/pymirror"
HASHES="$ROOT/project/offline-paketo-bk/tests/python/wheel-hashes"

pass=0 fail=0 skip=0
ok() { printf '  PASS   %s\n' "$1"; pass=$((pass+1)); }
no() { printf '  FAIL   %s\n' "$1"; fail=$((fail+1)); }
sk() { printf '  SKIP   %s\n' "$1"; skip=$((skip+1)); }
has() { grep -q "$2" "$LOG/$1.log"; }

app_dirs() {
  local d
  for d in "$1/app" "$1/web" "$1/worker"; do [ -d "$d" ] && printf '%s\n' "$d"; done
}

# ── py-real：按钉住的提交拉取 microblog 并组装夹具 ─────────────────────────
prepare_pyreal() {
  local sha work fixture
  sha=$(tr -d '[:space:]' <"$FX/py-real/microblog.sha")
  work="$SRC/microblog-$sha"
  if [ ! -d "$work/app" ]; then
    rm -rf "$work.tmp" "$work"
    mkdir -p "$work.tmp"
    git -C "$work.tmp" init -q
    git -C "$work.tmp" remote add origin https://github.com/miguelgrinberg/microblog.git
    local i
    for i in 1 2 3; do
      git -C "$work.tmp" fetch -q --depth 1 origin "$sha" && break
      echo "    · 拉取 microblog 失败（第 $i 次），重试" >&2
      sleep 5
    done
    git -C "$work.tmp" rev-parse -q --verify FETCH_HEAD >/dev/null || return 1
    git -C "$work.tmp" checkout -q FETCH_HEAD || return 1
    mkdir -p "$work"
    cp -r "$work.tmp/app" "$work.tmp/requirements.txt" "$work.tmp/config.py" \
          "$work.tmp/microblog.py" "$work.tmp/babel.cfg" "$work/" || return 1
    rm -rf "$work.tmp"
  fi
  fixture="$SRC/py-real"
  rm -rf "$fixture"
  mkdir -p "$fixture/app"
  cp "$FX/py-real/app_desc.yaml" "$fixture/"
  cp -r "$work/app" "$work/config.py" "$work/microblog.py" "$work/babel.cfg" "$fixture/app/"
  cp "$work/requirements.txt" "$fixture/app/"
  cp "$FX/py-real/app/sdists.txt" "$fixture/app/"
  # 上游 0.9.1 已下架，钉到可用版本
  sed -i 's/^Flask-Mail==0.9.1$/Flask-Mail==0.10.0/' "$fixture/app/requirements.txt"
  printf 'web: python microblog.py\n' >"$fixture/app/Procfile"
  printf '%s\n' "$fixture"
}

fixture_of() {
  if [ "$1" = "py-real" ]; then prepare_pyreal; else printf '%s\n' "$FX/$1"; fi
}

# ── 依赖下载与校验 ────────────────────────────────────────────────────────
verify_hashes() {
  local f=$1 dst=$2 manifest="$HASHES/$1.sha256"
  mkdir -p "$HASHES"
  if [ "${BKS_TEST_UPDATE_HASHES:-0}" = "1" ] || [ ! -f "$manifest" ]; then
    ( cd "$dst" && sha256sum * >"$manifest" ) && printf '  · 哈希清单已写入 %s\n' "${manifest#$ROOT/}"
    return 0
  fi
  ( cd "$dst" && sha256sum -c --quiet "$manifest" ) >/dev/null 2>&1 \
    && ok "$f 依赖哈希校验通过" || no "$f 依赖哈希不匹配（确认无篡改后 BKS_TEST_UPDATE_HASHES=1）"
}

# py-private 的依赖：私库包按真实形态造一个 wheel（PyPI 上不存在），公网包照常下载
prepare_private_wheels() {
  local dst="$WHEELS/py-private"
  [ -n "$(ls -A "$dst" 2>/dev/null)" ] && return 0
  mkdir -p "$dst"
  python3 - "$dst" <<'PYEOF'
import base64, hashlib, pathlib, sys, zipfile
out = pathlib.Path(sys.argv[1]) / 'cw_cornerstone-0.6.39-py3-none-any.whl'
files = {
 'cw_cornerstone/__init__.py': '__version__ = "0.6.39"\n',
 'cw_cornerstone-0.6.39.dist-info/METADATA': 'Metadata-Version: 2.1\nName: cw-cornerstone\nVersion: 0.6.39\n',
 'cw_cornerstone-0.6.39.dist-info/WHEEL': 'Wheel-Version: 1.0\nRoot-Is-Purelib: true\nTag: py3-none-any\n',
}
records = []
for name, body in files.items():
    digest = base64.urlsafe_b64encode(hashlib.sha256(body.encode()).digest()).rstrip(b'=').decode()
    records.append(f"{name},sha256={digest},{len(body)}")
records.append("cw_cornerstone-0.6.39.dist-info/RECORD,,")
files['cw_cornerstone-0.6.39.dist-info/RECORD'] = "\n".join(records) + "\n"
with zipfile.ZipFile(out, 'w', zipfile.ZIP_DEFLATED) as z:
    for name, body in files.items():
        info = zipfile.ZipInfo(name, date_time=(1980, 1, 1, 0, 0, 0))
        info.compress_type = zipfile.ZIP_DEFLATED
        info.external_attr = 0o100644 << 16
        z.writestr(info, body)
PYEOF
  pip3 download -q --only-binary=:all: \
    --platform manylinux_2_28_x86_64 --platform manylinux2014_x86_64 \
    --python-version 3.11 --implementation cp --abi cp311 \
    requests==2.32.3 idna==3.20 -d "$dst" >/dev/null 2>&1
}

prepare_wheels() {
  local f=$1 dst="$WHEELS/$1" dir tmp app
  if [ "$f" = "py-private" ]; then prepare_private_wheels; verify_hashes "$f" "$dst"; return 0; fi
  [ -n "$(ls -A "$dst" 2>/dev/null)" ] && { verify_hashes "$f" "$dst"; return 0; }
  dir=$(fixture_of "$f") || { no "$f 夹具准备失败"; return 1; }
  mkdir -p "$dst"
  tmp=$(mktemp -d)
  local reqs=()
  while read -r app; do
    [ -f "$app/requirements.txt" ] || continue
    if [ -f "$app/sdists.txt" ]; then
      grep -hvF -f "$app/sdists.txt" "$app/requirements.txt" >"$tmp/$(basename "$app").txt"
    else
      cp "$app/requirements.txt" "$tmp/$(basename "$app").txt"
    fi
    reqs+=(-r "$tmp/$(basename "$app").txt")
  done < <(app_dirs "$dir")
  pip3 download -q --only-binary=:all: \
    --platform manylinux_2_28_x86_64 --platform manylinux2014_x86_64 \
    --python-version 3.11 --implementation cp --abi cp311 \
    "${reqs[@]}" -d "$dst" >/dev/null 2>&1 || { rm -rf "$tmp"; no "$f wheel 下载失败"; return 1; }
  while read -r app; do
    [ -f "$app/sdists.txt" ] || continue
    pip3 download -q --no-deps --no-binary=:all: -r "$app/sdists.txt" -d "$dst" >/dev/null 2>&1 \
      || { rm -rf "$tmp"; no "$f 源码包下载失败"; return 1; }
  done < <(app_dirs "$dir")
  rm -rf "$tmp"
  [ -n "$(ls -A "$dst")" ] || { no "$f 未取到任何依赖"; return 1; }
  verify_hashes "$f" "$dst"
}

# ── 解释器预热 ────────────────────────────────────────────────────────────
# 真断网构建要求 CPython 已在缓存里；全新缓存必须先联网预热一次。
ensure_interpreter() {
  local install="$CACHE/targets/linux-amd64-gnu/python/install"
  [ -n "$(ls -A "$install" 2>/dev/null)" ] && return 0
  echo "  · 缓存无 CPython，联网预热一次"
  mkdir -p "$LOG" "$OUT/warmup" "$CACHE"
  ( cd "$PB" && BKS_WHEELS_DIR="$WHEELS/py-pure" BKS_BUILD_ENV="UV_NO_INDEX=1" \
    BKS_CACHE_HOST_DIR="$CACHE" S_MART_OUT="$OUT/warmup" S_MART_SRC="$FX/py-pure" \
    timeout 1800 just package >"$LOG/warmup.log" 2>&1 )
}

# ── 构建（真断网 + 离线安装 + 独立缓存）──────────────────────────────────
build() {
  local f=$1 dir
  dir=$(fixture_of "$f") || return 1
  [ -n "$dir" ] || return 1
  mkdir -p "$LOG" "$OUT/$f" "$CACHE"
  ( cd "$PB" && BKS_WHEELS_DIR="$WHEELS/$f" BKS_BUILD_ENV="UV_NO_INDEX=1" \
    BKS_CONTAINER_NETWORK=none BKS_CACHE_HOST_DIR="$CACHE" \
    S_MART_OUT="$OUT/$f" S_MART_SRC="$dir" \
    timeout 1800 just package >"$LOG/$f.log" 2>&1 )
}

find_links() { grep -oE 'find-links: .*' "$LOG/$1.log" | head -1; }

case_ok() {
  local f=$1
  prepare_wheels "$f" || { sk "$f 依赖未就绪（网络或仓库不可用）"; return; }
  if build "$f"; then ok "$f 构建成功"; else no "$f 构建失败"; return; fi
  has "$f" "no-index: true" && ok "$f 离线模式生效" || no "$f 未走离线模式"
  has "$f" "find-links: /cnb/wheels" && ok "$f find-links 指向挂载的 wheel 目录" || no "$f find-links 未指向 /cnb/wheels"
}

# 在线构建：不提供 wheel 目录，uv 从索引下载并写自己的缓存
build_online() {
  local f=$1 dir
  dir=$(fixture_of "$f") || return 1
  mkdir -p "$LOG" "$OUT/$f" "$CACHE"
  ( cd "$PB" && BKS_CACHE_HOST_DIR="$CACHE" \
    S_MART_OUT="$OUT/$f-online" S_MART_SRC="$dir" \
    timeout 1800 just package >"$LOG/$f-online.log" 2>&1 )
}

case_online() {
  local f=$1 uvdir
  build_online "$f" || { no "$f 在线构建失败"; return; }
  ok "$f 在线构建成功"
  uvdir="$CACHE/targets/linux-amd64-gnu/python/uv"
  [ -n "$(find "$uvdir" -type f -print -quit 2>/dev/null)" ] \
    && ok "$f uv 缓存已写入" || no "$f uv 缓存为空"
  has "$f-online" "Download" && ok "$f 首次在线构建有下载" || sk "$f 首次构建未触发下载（可能已缓存）"
}

# 私库缺包：只给公网依赖，构建必须失败并点名缺的包
case_private_missing() {
  local f=$1 partial="$WHEELS/py-private-public" log="$LOG/$f-missing.log"
  mkdir -p "$partial"
  for name in requests certifi charset_normalizer idna urllib3; do
    cp "$WHEELS/$f"/${name}-*.whl "$partial"/ 2>/dev/null || true
  done
  local dir; dir=$(fixture_of "$f") || return 1
  ( cd "$PB" && BKS_WHEELS_DIR="$partial" BKS_BUILD_ENV="UV_NO_INDEX=1" \
    BKS_CONTAINER_NETWORK=none BKS_CACHE_HOST_DIR="$CACHE" \
    S_MART_OUT="$OUT/$f-missing" S_MART_SRC="$dir" \
    timeout 1800 just package >"$log" 2>&1 ) && { no "$f 缺私库包时未失败"; return; }
  grep -q "cw-cornerstone was not found" "$log" \
    && ok "$f 缺私库包时点名报错" || no "$f 缺包报错不可读"
}

# 复用：两次构建解析到同一个 find-links
case_reuse() {
  local f=$1 first second
  first=$(find_links "$f")
  build "$f" || { no "$f 复用构建失败"; return; }
  second=$(find_links "$f")
  [ -n "$first" ] && [ "$first" = "$second" ] && ok "$f 二次构建 find-links 保持一致" \
    || no "$f 二次构建 find-links 变化（$first → $second）"
}

echo "== 环境 =="
"$ROOT/script/bin/cnb-linux-amd64" image exists --cli auto \
  --image "localhost/offline-paketo-bk/builder:amd64-debian-gnu" >/dev/null 2>&1 \
  && ok "builder 镜像存在" || { echo "  ✗ 缺少 builder，请先 just builder"; exit 1; }
command -v podman >/dev/null 2>&1 || { echo "  ✗ 缺少 podman"; exit 1; }
ensure_interpreter

targets=("$@")
[ ${#targets[@]} -eq 0 ] && targets=(py-pure py-native py-multi py-sdist py-real py-private)

for f in "${targets[@]}"; do
  echo "== $f =="
  # 私库包不在公网索引，在线构建对它没有意义
  [ "$f" = "py-private" ] || case_online "$f" || true
  case_ok "$f"
  case_reuse "$f"
  [ "$f" = "py-private" ] && case_private_missing "$f"
done

echo
echo "PASS=$pass FAIL=$fail SKIP=$skip"
[ "$fail" -eq 0 ]
