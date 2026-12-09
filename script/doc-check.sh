#!/usr/bin/env bash
# 文档校验：相对链接存在性（可扩展：状态标记、目录身份）。
set -euo pipefail
cd "$(dirname "$0")/.."

tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT

while IFS= read -r f; do
  links="$(grep -oE '\]\([^)#]+' "$f" 2>/dev/null || true)"
  [ -z "$links" ] && continue
  printf '%s\n' "$links" | sed 's/](//' | while IFS= read -r t; do
    case "$t" in
      http:*|https:*|/*|mailto:*) continue ;;
    esac
    p="$(dirname "$f")/$t"
    if [ ! -e "$p" ]; then
      echo "BROKEN $f -> $t" >> "$tmp"
    fi
  done
# docs/reference/ 是上游材料快照，链接指向原仓库，不做本地存在性校验。
done < <(find docs -name '*.md' -type f -not -path 'docs/reference/*' | sort)

if [ -s "$tmp" ]; then
  cat "$tmp"
  echo "doc-check: found broken links" >&2
  exit 1
fi
echo "doc-check: links ok"
