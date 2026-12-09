#!/usr/bin/env bash
# 门禁：子项目入口 justfile 不得声明位置参数。
#
# 背景：just 没有「recipe 后接具名参数」。`just builder platform=linux-arm64`
# 会被静默当成第一个位置参数，把 builder 的 variant 绑成 "platform=linux-arm64"，
# 报出「unsupported builder variant: platform=linux-arm64」这种误导性错误。
#
# 约定：入口 recipe 只暴露
#   具名参数 → 顶层变量覆盖，写在 recipe 名之前：just variant=distroless builder
#   兜底     → 同名环境变量：BKS_BUILDER_VARIANT=distroless just builder
# 详见 docs/design/base/protocol/PRT-003-subproject-contract.md §一·五
#
# 变参透传（*args / *ids）不算位置参数，允许保留。
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)

if ! command -v just >/dev/null 2>&1; then
  echo "  · 未安装 just，跳过参数约定检查"
  exit 0
fi

# project/common.just 是共享片段，依赖调用方变量，无法单独 dump；
# 它被 project/*/justfile import，检查入口文件即可覆盖其 recipe。
fail=0
for f in "$ROOT"/project/*/justfile; do
  [ -f "$f" ] || continue
  if ! dump=$(just --justfile "$f" --dump --dump-format json 2>&1); then
    printf '  ✗ justfile 解析失败: %s\n%s\n' "${f#"$ROOT"/}" "$dump" >&2
    fail=1
    continue
  fi
  if ! bad=$(printf '%s' "$dump" | python3 -c '
import json, sys
dump = json.load(sys.stdin)
for name, recipe in sorted(dump.get("recipes", {}).items()):
    if name.startswith("_"):
        continue
    for param in recipe.get("parameters") or []:
        if param.get("kind") == "singular":
            print(name, param["name"])
'); then
    printf '  ✗ 无法解析 just --dump 输出: %s\n' "${f#"$ROOT"/}" >&2
    fail=1
    continue
  fi
  if [ -n "$bad" ]; then
    echo "  ✗ 入口 recipe 不得声明位置参数（改用顶层变量覆盖 + 环境变量兜底）："
    printf '%s\n' "$bad" | sed "s|^|      ${f#"$ROOT"/}: |"
    fail=1
  fi
done

if [ "$fail" -ne 0 ]; then
  exit 1
fi
echo "  ✓ 子项目入口 justfile 无位置参数"
