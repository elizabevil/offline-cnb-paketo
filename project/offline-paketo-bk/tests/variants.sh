#!/usr/bin/env bash
# 按 builder/runtime 变体组合执行 managed 测试。
set -euo pipefail

DIR=$(cd "$(dirname "$0")" && pwd)
APP="${BKS_APP:-}"
# 目标平台：显式给出用 CNBX_PLATFORM / PLATFORM，缺省宿主架构。
_host_arch() { case "$(uname -m)" in aarch64|arm64) echo arm64 ;; *) echo amd64 ;; esac; }
PLATFORM="${CNBX_PLATFORM:-${PLATFORM:-linux-$(_host_arch)}}"
COMPONENTS="${BKS_COMPONENTS:-pind dind}"
RUNTIME_VARIANTS="${BKS_RUNTIME_VARIANTS:-debian distroless}"
BUILDER_VARIANTS="${BKS_BUILDER_VARIANTS:-debian distroless}"

for builder in $BUILDER_VARIANTS; do
  for runtime in $RUNTIME_VARIANTS; do
    for component in $COMPONENTS; do
      echo "== builder=$builder runtime=$component/$runtime"
      BKS_APP="$APP" CNBX_PLATFORM="$PLATFORM" \
      BKS_TEST_MODE="$component" BKS_TEST_EXPORT=layout \
      BKS_RUNTIME_VARIANT="$runtime" BKS_BUILDER_VARIANT="$builder" \
        "$DIR/managed.sh"
    done
  done
done
