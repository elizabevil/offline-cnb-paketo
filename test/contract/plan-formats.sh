#!/usr/bin/env bash
# 契约：计划两种格式都能渲染且非空（防输出格式回归）
source "$(dirname "$0")/../lib/common.sh"
CASE="contract/plan"
cfg="${REPO_ROOT}/project/offline-paketo/pipeline.toml"

for f in text json; do
  out="$("${CNB}" pipeline plan "${cfg}" --format "${f}" 2>&1 || true)"
  [ -n "${out}" ] && ok "format=${f} 非空" || bad "format=${f} 为空"
done

assert_contains "$("${CNB}" pipeline plan "${cfg}" --format json)" '"stages"' "json 含 stages"
# 阶段名带 target 后缀，--until/--from 才可能定位到单个 target
assert_contains "$("${CNB}" pipeline plan "${cfg}" --format text)" "@amd64-debian-gnu" "text 含 target 后缀阶段名"
assert_contains "$("${CNB}" pipeline plan "${cfg}" --format text --target arm64-debian-gnu)" "arm64-debian-gnu" "--target 过滤生效"
done_
