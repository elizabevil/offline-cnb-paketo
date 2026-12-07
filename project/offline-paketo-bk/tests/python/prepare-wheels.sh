#!/usr/bin/env bash
# 为夹具准备本地 wheel 目录（离线构建的输入）
#
# 用法：prepare-wheels.sh <夹具名> <夹具目录> <wheel 输出目录>
#
# 规则：
#   1. 夹具目录下 private/ 里的 wheel 是固化产物，直接复制（私库包，公网没有）
#   2. 其余依赖按 requirements.txt 从公网索引下载（wheel 优先）
#   3. sdists.txt 列出的按源码包下载
#   4. 公网没有的包（私库包）自动从待下载清单剔除
#
# 失败返回非 0（多为网络或索引不可用，调用方据此记 SKIP）。
set -euo pipefail

name="${1:?missing fixture name}"
fixture="${2:?missing fixture dir}"
dst="${3:?missing output dir}"

# Python 版本与平台标签：与 builder 内解释器一致
py_version=3.11
abi=cp311

mkdir -p "$dst"

# 1) 固化产物：私库 wheel 直接复制
if [ -d "$fixture/private" ]; then
  cp -a "$fixture/private"/*.whl "$dst/" 2>/dev/null || true
fi

# 私库包名单（由 wheel 文件名推导：去掉版本与标签段）
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
: >"$tmp/local.txt"
for w in "$dst"/*.whl; do
  [ -e "$w" ] || continue
  basename "$w" | sed -E 's/-[0-9].*$//' | tr '_' '-' >>"$tmp/local.txt"
done

# 2) 收集依赖：夹具里所有 requirements.txt（排除 private/）
reqs=()
while read -r app; do
  out="$tmp/$(basename "$(dirname "$app")").txt"
  if [ -f "$(dirname "$app")/sdists.txt" ]; then
    grep -hvF -f "$(dirname "$app")/sdists.txt" "$app" >"$out"
  else
    cp "$app" "$out"
  fi
  # 剔除本地已提供的包（私库包公网没有）
  grep -vF -f "$tmp/local.txt" "$out" >"$out.f" || true
  mv "$out.f" "$out"
  reqs+=(-r "$out")
done < <(find "$fixture" -path "$fixture/private" -prune -o -name requirements.txt -print | sort)

if [ ${#reqs[@]} -gt 0 ]; then
  pip3 download -q --only-binary=:all: \
    --platform manylinux_2_28_x86_64 --platform manylinux2014_x86_64 \
    --python-version "$py_version" --implementation cp --abi "$abi" \
    "${reqs[@]}" -d "$dst" >/dev/null 2>&1 || {
      echo "  ✗ $name wheel 下载失败" >&2
      exit 1
    }
fi

# 3) 源码包（sdists.txt）
while read -r lst; do
  pip3 download -q --no-deps --no-binary=:all: -r "$lst" -d "$dst" >/dev/null 2>&1 || {
    echo "  ✗ $name 源码包下载失败" >&2
    exit 1
  }
done < <(find "$fixture" -path "$fixture/private" -prune -o -name sdists.txt -print | sort)

[ -n "$(ls -A "$dst")" ] || { echo "  ✗ $name 未取到任何依赖" >&2; exit 1; }
