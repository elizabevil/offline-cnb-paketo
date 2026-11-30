#!/usr/bin/env bash
# 按 builder/runtime 变体组合执行 managed 测试。
set -euo pipefail

DIR=$(cd "$(dirname "$0")" && pwd)
APP="${BKS_APP:-}"
PLATFORM="${BKS_PLATFORM:-linux-amd64}"
COMPONENTS="${BKS_COMPONENTS:-pind dind}"
RUNTIME_VARIANTS="${BKS_RUNTIME_VARIANTS:-debian distroless}"
BUILDER_VARIANTS="${BKS_BUILDER_VARIANTS:-debian distroless}"

for builder in $BUILDER_VARIANTS; do
  for runtime in $RUNTIME_VARIANTS; do
    for component in $COMPONENTS; do
      echo "== builder=$builder runtime=$component/$runtime"
      BKS_APP="$APP" BKS_PLATFORM="$PLATFORM" \
      BKS_TEST_MODE="$component" BKS_TEST_EXPORT=layout \
      BKS_RUNTIME_VARIANT="$runtime" BKS_BUILDER_VARIANT="$builder" \
        "$DIR/managed.sh"
    done
  done
done
