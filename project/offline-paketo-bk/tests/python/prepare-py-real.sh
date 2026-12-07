#!/usr/bin/env bash
# py-real 夹具准备：按钉住的提交拉取 microblog，并按夹具清单组装成可构建的应用目录
#
# 用法：prepare-py-real.sh <夹具目录> <工作目录>
#   夹具目录：fixtures/py-real（app_desc.yaml、files.txt、requirements.sed、app/）
#   工作目录：.cache/test-src（拉取与组装的落点）
# 输出：组装后的应用目录路径（stdout），失败返回非 0
#
# 为什么不入库：microblog 是第三方源码，只保留钉住的提交号，按需现场拉取；
# 需要复制哪些文件、版本如何替换，都固化在夹具目录里。
set -euo pipefail

fixture_dir="${1:?missing fixture dir}"
work_root="${2:?missing work root}"

sha=$(tr -d '[:space:]' <"$fixture_dir/microblog.sha")
work="$work_root/microblog-$sha"

# 源码只拉一次，后续复用
if [ ! -d "$work/app" ]; then
  rm -rf "$work.tmp" "$work"
  mkdir -p "$work.tmp"
  git -C "$work.tmp" init -q
  git -C "$work.tmp" remote add origin https://github.com/miguelgrinberg/microblog.git
  for i in 1 2 3; do
    git -C "$work.tmp" fetch -q --depth 1 origin "$sha" && break
    echo "    · 拉取 microblog 失败（第 $i 次），重试" >&2
    sleep 5
  done
  git -C "$work.tmp" rev-parse -q --verify FETCH_HEAD >/dev/null
  git -C "$work.tmp" checkout -q FETCH_HEAD
  mkdir -p "$work"
  # 按清单复制上游文件
  while read -r f; do
    case "$f" in ''|'#'*) continue ;; esac
    cp -r "$work.tmp/$f" "$work/"
  done <"$fixture_dir/files.txt"
  rm -rf "$work.tmp"
fi

# 组装成应用目录：app_desc.yaml + app/（上游文件 + 夹具自带的 Procfile、sdists.txt）
fixture="$work_root/py-real"
rm -rf "$fixture"
mkdir -p "$fixture/app"
cp "$fixture_dir/app_desc.yaml" "$fixture/"
while read -r f; do
  case "$f" in ''|'#'*) continue ;; esac
  if [ -d "$work/$f" ]; then
    cp -r "$work/$f" "$fixture/app/"
  else
    cp "$work/$f" "$fixture/app/"
  fi
done <"$fixture_dir/files.txt"
cp "$fixture_dir/app/Procfile" "$fixture/app/"
cp "$fixture_dir/app/sdists.txt" "$fixture/app/"

# 版本替换规则固化在夹具里
[ -f "$fixture_dir/requirements.sed" ] && sed -i -f "$fixture_dir/requirements.sed" "$fixture/app/requirements.txt"

printf '%s\n' "$fixture"
