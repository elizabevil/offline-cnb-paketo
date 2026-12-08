#!/usr/bin/env bash
# 为**未预置依赖**的夹具准备本地 wheel 目录
#
# 用法：wheelhouse.sh <夹具目录> <输出目录> [名称]
#   夹具目录：含 requirements.txt / sdists.txt 的目录树
#   输出目录：wheel 落点；已存在于其中的 wheel 视为本地供给，不再从公网下载
#
# 多数夹具的依赖已预置在 fixtures/py-wheels/（共享目录，入库），无需本脚本；
# 目前仅 py-real（上游真实项目，依赖现场拉取）使用。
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

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# 本地供给：输出目录里已有的 wheel（由文件名推导包名）
: >"$tmp/local.txt"
for w in "$dst"/*.whl; do
  [ -e "$w" ] || continue
  basename "$w" | sed -E 's/-[0-9].*$//' | tr '_' '-' >>"$tmp/local.txt"
done

# 公网依赖：夹具里所有 requirements.txt
reqs=()
while read -r req; do
  out="$tmp/$(basename "$(dirname "$req")").txt"
  sdists="$(dirname "$req")/sdists.txt"
  if [ -f "$sdists" ]; then
    grep -hvF -f "$sdists" "$req" >"$out"
  else
    cp "$req" "$out"
  fi
  # 剔除本地已有的包
  grep -vF -f "$tmp/local.txt" "$out" >"$out.f" || true
  mv "$out.f" "$out"
  reqs+=(-r "$out")
done < <(find "$app_dir" -name requirements.txt -print | sort)

if [ ${#reqs[@]} -gt 0 ]; then
  pip3 download -q --only-binary=:all: \
    --platform manylinux_2_28_x86_64 --platform manylinux2014_x86_64 \
    --python-version "$py_version" --implementation cp --abi "$abi" \
    "${reqs[@]}" -d "$dst" >/dev/null 2>&1 || {
      echo "  ✗ $name wheel 下载失败" >&2
      exit 1
    }
fi

# 源码包
while read -r lst; do
  pip3 download -q --no-deps --no-binary=:all: -r "$lst" -d "$dst" >/dev/null 2>&1 || {
    echo "  ✗ $name 源码包下载失败" >&2
    exit 1
  }
done < <(find "$app_dir" -name sdists.txt -print | sort)

[ -n "$(ls -A "$dst")" ] || { echo "  ✗ $name 未取到任何依赖" >&2; exit 1; }
