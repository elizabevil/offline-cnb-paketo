#!/usr/bin/env bash
# 文档校验：
#   1) 相对链接存在性
#   2) 文档里的 just 命令必须是真实存在的 recipe
#   3) 文件命名编号（<类型>-<三位序号>-<名称>.md）
# 规则见 docs/ai/AI-002-doc-standard.md「七、命名与编号」。
set -euo pipefail
cd "$(dirname "$0")/.."

tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT

# docs/reference/ 是上游材料快照，链接指向原仓库，不做存在性校验，也不要求编号。
# 其余仓库内 md 一律校验链接；编号只对文档目录（docs/ 与 project/*/docs/）要求。
list_docs() {
  git ls-files '*.md' | grep -v '^docs/reference/'
}

list_numbered() {
  { find docs -name '*.md' -type f -not -path 'docs/reference/*'
    find project -path '*/docs/*.md' -type f
  } | sort
}

# ── 1) 链接 ──────────────────────────────────────────────────────────────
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
done < <(list_docs)

# ── 2) just 命令必须存在 ─────────────────────────────────────────────────
# 只检查代码块与行内代码：英文散文里的 "just use a file" 不算命令。
# docs/archive/ 是历史记录，允许保留已删除的命令。
python3 - >> "$tmp" <<'PYEOF'
import json
import pathlib
import re
import subprocess

JUSTFILES = [
    "justfile", "script/justfile", "test/justfile",
    "project/offline-paketo/justfile",
    "project/offline-paketo-bk/justfile",
    "project/offline-paketo/fixtures/justfile",
    "project/offline-paketo-bk/fixtures/justfile",
    "script/tools/justfile",
    "script/tools/cnb/justfile",
    "script/tools/bksmartpacker_v3/justfile",
]
# 由其它 recipe / import 间接提供，但 --dump 里不出现的名字
EXTRA = {"test-e2e", "test-e2e-core", "test-e2e-all"}

recipes = set()
for jf in JUSTFILES:
    if not pathlib.Path(jf).exists():
        continue
    try:
        dump = subprocess.run(
            ["just", "--justfile", jf, "--dump", "--dump-format", "json"],
            capture_output=True, text=True, check=True,
        ).stdout
    except subprocess.CalledProcessError:
        continue
    data = json.loads(dump)
    recipes |= set(data.get("recipes", {})) | set(data.get("aliases", {}))
recipes |= EXTRA

SKIP = ("docs/reference/", "docs/archive/")
CMD = re.compile(r"\bjust(?: --justfile \S+)? +([a-z][a-z0-9-]*)(?![a-z0-9_=*<(\[-])")
FENCE = re.compile(r"^\s*```")
INLINE = re.compile(r"`([^`]+)`")

files = subprocess.run(["git", "ls-files", "*.md"], capture_output=True,
                       text=True, check=True).stdout.split()
for name in files:
    if name.startswith(SKIP) or not pathlib.Path(name).is_file():
        continue
    in_fence = False
    for lineno, line in enumerate(
        pathlib.Path(name).read_text(errors="replace").splitlines(), 1
    ):
        if FENCE.match(line):
            in_fence = not in_fence
            continue
        chunks = [line] if in_fence else [m.group(1) for m in INLINE.finditer(line)]
        for chunk in chunks:
            for m in CMD.finditer(chunk):
                if m.group(1) not in recipes:
                    print(f"PHANTOM {name}:{lineno} just {m.group(1)}")
PYEOF

# ── 3) 编号 ──────────────────────────────────────────────────────────────
# 类型码必须与目录身份一致；README.md 是索引、SKILL.md 是技能清单，不编号。
expected_code() {
  case "$1" in
    docs/archive/*)                          echo ARC ;;
    docs/proposals/*)                        echo PRP ;;
    docs/project/*)                          echo PROJ ;;
    docs/ai/*)                               echo AI ;;
    docs/guides/*)                           echo GUD ;;
    docs/design/config/*)                    echo CFG ;;
    docs/design/base/protocol/*)             echo PRT ;;
    docs/design/*)
      case "$1" in *requirements.md) echo REQ ;; *) echo DES ;; esac ;;
    project/*/docs/*)                        echo USE ;;
    *)                                       echo "" ;;
  esac
}

while IFS= read -r f; do
  base="$(basename "$f")"
  case "$base" in
    README.md|SKILL.md) continue ;;
  esac
  code="$(expected_code "$f")"
  if [ -z "$code" ]; then
    echo "UNCODED $f（无法判定类型）" >> "$tmp"
    continue
  fi
  if ! printf '%s' "$base" | grep -Eq "^${code}-[0-9]{3}-[a-z0-9][a-z0-9.-]*\.md$"; then
    echo "BADNAME $f（应为 ${code}-<三位序号>-<名称>.md）" >> "$tmp"
  fi
  printf '%s\t%s\n' "$code" "$(printf '%s' "${base#"$code"-}" | cut -c1-3)" >> "$tmp.codes"
done < <(list_numbered)

if [ -f "$tmp.codes" ]; then
  dup="$(sort "$tmp.codes" | uniq -d)"
  if [ -n "$dup" ]; then
    printf '%s\n' "$dup" | while IFS="$(printf '\t')" read -r code num; do
      echo "DUPNUM ${code}-${num}" >> "$tmp"
    done
  fi
  rm -f "$tmp.codes"
fi

if [ -s "$tmp" ]; then
  sort -u "$tmp"
  echo "doc-check: 校验失败" >&2
  exit 1
fi
echo "doc-check: links ok, commands ok, naming ok"
