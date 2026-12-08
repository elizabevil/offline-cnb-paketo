#!/usr/bin/env bash
# 断言与日志 helper（由 python-matrix.sh source；计数器变量由调用方定义）
#
# ok/no/sk 会累加 pass/fail/skip 三个计数器，调用方需先初始化：
#   pass=0 fail=0 skip=0

ok() { printf '  PASS   %s\n' "$1"; pass=$((pass+1)); }
no() { printf '  FAIL   %s\n' "$1"; fail=$((fail+1)); }
sk() { printf '  SKIP   %s\n' "$1"; skip=$((skip+1)); }

# ctx <键>=<值> ...：打印用例上下文（builder、平台、日志路径等），可审计
ctx() {
  local kv
  for kv in "$@"; do
    printf '         %s\n' "$kv"
  done
}

# log_tail <日志名> [行数]：失败时打印日志尾部，便于定位
log_tail() {
  local name="$1" n="${2:-30}"
  [ -f "$LOG/$name.log" ] || return 0
  printf '         ── %s 末尾 %s 行 ──\n' "$LOG/$name.log" "$n" >&2
  tail -n "$n" "$LOG/$name.log" >&2
}

# grep_line <日志名> <正则>：打印命中行（断言的实际值，而非仅布尔）
grep_line() {
  grep -oE "$2" "$LOG/$1.log" 2>/dev/null | head -1
}

# has <日志名> <正则>：日志中是否命中
has() { grep -q "$2" "$LOG/$1.log"; }

# find_links <日志名>：取出 find-links 行（用于比较两次构建是否一致）
find_links() { grep -oE 'find-links: .*' "$LOG/$1.log" | head -1; }
