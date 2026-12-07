#!/usr/bin/env bash
# 离线依赖供给：把应用目录的依赖变成可离线使用的 wheel 目录（wheelhouse）
#
# 用法：wheelhouse.sh <应用目录> <输出目录> [名称]
#   应用目录：含 requirements.txt / sdists.txt 的目录树
#   输出目录：wheelhouse 落点（会被 BKS_WHEELS_DIR 只读挂载进构建容器）
#
# 规则：
#   1. 应用目录下 private/ 里的 wheel 是本地供给（私库包，公网没有），直接复制
#   2. 其余依赖按 requirements.txt 从公网索引下载（wheel 优先）
#   3. sdists.txt 列出的按源码包下载
#   4. 已在本地供给里的包不再从公网下载
#
# 失败返回非 0（多为网络或索引不可用）。
set -euo pipefail

app_dir="${1:?missing app dir}"
dst="${2:?missing output dir}"
name="${3:-$(basename "$app_dir")}"

# Python 版本与平台标签：与 builder 内解释器一致
py_version=3.11
abi=cp311

mkdir -p "$dst"

# 1) 本地供给：私库 wheel 直接复制
if [ -d "$app_dir/private" ]; then
  cp -a "$app_dir/private"/*.whl "$dst/" 2>/dev/null || true
fi

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# 本地供给的包名单（由 wheel 文件名推导：去掉版本与标签段）
: >"$tmp/local.txt"
for w in "$dst"/*.whl; do
  [ -e "$w" ] || continue
  basename "$w" | sed -E 's/-[0-9].*$//' | tr '_' '-' >>"$tmp/local.txt"
done

# 2) 公网依赖：应用树里所有 requirements.txt
reqs=()
while read -r req; do
  out="$tmp/$(basename "$(dirname "$req")").txt"
  sdists="$(dirname "$req")/sdists.txt"
  if [ -f "$sdists" ]; then
    grep -hvF -f "$sdists" "$req" >"$out"
  else
    cp "$req" "$out"
  fi
  # 剔除本地供给的包（公网没有）
  grep -vF -f "$tmp/local.txt" "$out" >"$out.f" || true
  mv "$out.f" "$out"
  reqs+=(-r "$out")
done < <(find "$app_dir" -path "$app_dir/private" -prune -o -name requirements.txt -print | sort)

if [ ${#reqs[@]} -gt 0 ]; then
  pip3 download -q --only-binary=:all: \
    --platform manylinux_2_28_x86_64 --platform manylinux2014_x86_64 \
    --python-version "$py_version" --implementation cp --abi "$abi" \
    "${reqs[@]}" -d "$dst" >/dev/null 2>&1 || {
      echo "  ✗ $name wheel 下载失败" >&2
      exit 1
    }
fi

# 3) 源码包
while read -r lst; do
  pip3 download -q --no-deps --no-binary=:all: -r "$lst" -d "$dst" >/dev/null 2>&1 || {
    echo "  ✗ $name 源码包下载失败" >&2
    exit 1
  }
done < <(find "$app_dir" -path "$app_dir/private" -prune -o -name sdists.txt -print | sort)

[ -n "$(ls -A "$dst")" ] || { echo "  ✗ $name 未取到任何依赖" >&2; exit 1; }
