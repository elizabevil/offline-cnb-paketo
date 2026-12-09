#!/usr/bin/env bash
# Node 夹具离线构建矩阵（构建过程与缓存回归）
#
# 用法：
#   bash project/offline-paketo-bk/tests/node/node-matrix.sh            # 默认：online + offline
#   BKS_MATRIX_FULL=1 bash .../node-matrix.sh                          # 追加 versions/private
#   bash .../node-matrix.sh node-express                               # 只跑指定夹具
#
# 前置：builder 镜像已存在（just builder）、podman 可用。
# 隔离：缓存与产物都在 .cache/{deps,project,runs}/* 下，不碰生产缓存。
#
# 分工：
#   构建   → just build-offline / just build-online（项目 justfile）
#   夹具   → fixtures/node-express（express + 传递依赖）、fixtures/node-private（私有包缺失）
#   断言   → tests/lib/matrix.sh（与 python/go 矩阵共用）
#   本文件 → Node 用例编排
#
# 离线语义（与 Python 不同，Node 没有 find-links）：
#   - Node 运行时：node-engine 缓存 <cache>/targets/<t>/node/node-versions，日志「⏭️ cache hit」
#   - 依赖：npm-install 用 npm_config_cache=<cache>/targets/<t>/npm；断网时靠
#     npm_config_offline=true（npm 原生支持，构建包不需要改代码）
set -uo pipefail

# 计数器由共享脚手架的 ok/no/sk 累加
# shellcheck disable=SC2034
pass=0 fail=0 skip=0
# shellcheck source=/dev/null
source "$(cd "$(dirname "$0")/.." && pwd)/lib/matrix.sh"

NODE_CACHE="$CACHE/targets/$(_target_dir)/node"
NPM_CACHE="$CACHE/targets/$(_target_dir)/npm"

# ── 夹具 ────────────────────────────────────────────────────────────────
fixture_of() { printf '%s\n' "$FX/$1"; }

# Node 运行时是否已预热（决定 offline 阶段能否成立）
_node_ready() {
  ls -d "$NODE_CACHE"/node-versions/*/installation/bin/node >/dev/null 2>&1
}

# ── 用例 ────────────────────────────────────────────────────────────────
# online：首轮构建，把 Node 运行时与 npm 依赖拉进持久缓存
case_online() {
  local f=$1 dir log="$1-online"
  dir=$(fixture_of "$f") || return 1
  ctx "fixture=$dir" "cache=$NODE_CACHE" "npm_cache=$NPM_CACHE" "log=$LOG/$log.log"
  if matrix_build_online "$log" "$dir"; then
    ok "$f 在线构建成功"
  else
    no "$f 在线构建失败"
    log_tail "$log" 30
    return
  fi
  if has "$log" "node-engine complete: node"; then
    ok "$f 实际运行时版本（$(grep_line "$log" 'node-engine complete: node[0-9.]+')）"
  else
    no "$f 日志未报告运行时版本"
  fi
  if _node_ready; then
    ok "$f Node 运行时已落到持久缓存（$(ls "$NODE_CACHE"/node-versions 2>/dev/null | tr '\n' ' ')）"
  else
    no "$f 在线构建后 Node 运行时仍不在缓存"
  fi
  if [ -n "$(ls -A "$NPM_CACHE" 2>/dev/null)" ]; then
    ok "$f npm 缓存已写入（$NPM_CACHE）"
  else
    no "$f npm 缓存为空，离线阶段将无法验证"
  fi
}

# offline：真断网 + npm_config_offline=true，必须命中缓存
case_offline() {
  local f=$1 dir log="$1"
  dir=$(fixture_of "$f") || return 1
  if ! _node_ready; then
    sk "$f Node 运行时未预热，跳过离线验证（先跑 online 阶段）"
    return
  fi
  ctx "builder=${_builder_image:-}" "target=$(_target_dir)" "log=$LOG/$log.log"
  if matrix_build_offline "$log" "$dir" "" "npm_config_offline=true"; then
    ok "$f 离线构建成功（断网 + npm_config_offline=true）"
  else
    no "$f 离线构建失败"
    log_tail "$log" 30
    return
  fi
  if has "$log" "cache hit"; then
    ok "$f 命中 Node 运行时缓存（$(grep_line "$log" 'cache hit.*')）"
  else
    no "$f 未命中 Node 运行时缓存"
    log_tail "$log" 20
  fi
  if has "$log" "npm-install complete"; then
    ok "$f npm 依赖从缓存安装完成"
  else
    no "$f npm 安装未完成"
    log_tail "$log" 20
  fi
}

# 重复构建：验证缓存稳定
case_repeat() {
  local f=$1 dir log="$1-repeat"
  dir=$(fixture_of "$f") || return 1
  if matrix_build_offline "$log" "$dir" "" "npm_config_offline=true"; then
    ok "$f 重复离线构建成功"
  else
    no "$f 重复离线构建失败"
    log_tail "$log" 30
  fi
}

# ── 多 Node 版本（BKS_MATRIX_FULL=1 才跑） ──────────────────────────────
# 每个 major 用其最新 patch；每个版本只下载一次运行时（online 预热 → offline 命中缓存）
NODE_VERSIONS=(18.20.4 20.19.0 22.21.0)
case_versions() {
  local f=node-express dir v log_online log_off
  dir=$(fixture_of "$f") || return 1
  ctx "fixture=$dir" "versions=${NODE_VERSIONS[*]}" "cache=$NODE_CACHE"
  for v in "${NODE_VERSIONS[@]}"; do
    echo "-- $f @ node$v"
    log_online="$f-$v-online"
    log_off="$f-$v"
    if matrix_build_online "$log_online" "$dir" "BP_NODE_VERSION=$v"; then
      ok "node$v 在线构建成功（运行时首轮下载）"
    else
      no "node$v 在线构建失败"
      log_tail "$log_online" 25
      continue
    fi
    if has "$log_online" "node-engine complete: node$v"; then
      ok "node$v 版本被正确解析（$(grep_line "$log_online" 'node-engine complete: node[0-9.]+')）"
    else
      no "node$v 实际版本不符（$(grep_line "$log_online" 'node-engine complete: node[0-9.]+')）"
    fi
    if matrix_build_offline "$log_off" "$dir" "" "npm_config_offline=true BP_NODE_VERSION=$v"; then
      if has "$log_off" "node-engine complete: node$v"; then
        ok "node$v 离线构建命中正确的运行时（$(grep_line "$log_off" 'cache hit:.*node-versions/v[0-9.]+')）"
      else
        no "node$v 离线构建解析到错误版本（$(grep_line "$log_off" 'node-engine complete: node[0-9.]+')）"
      fi
    else
      no "node$v 离线构建失败"
      log_tail "$log_off" 25
    fi
  done

  local n
  n=$(ls -d "$NODE_CACHE"/node-versions/v1[0-9]* "$NODE_CACHE"/node-versions/v2[0-9]* 2>/dev/null | wc -l)
  if [ "$n" -ge 3 ]; then
    ok "缓存中并存 ${n} 个 Node 运行时（$(ls "$NODE_CACHE"/node-versions 2>/dev/null | tr '\n' ' ')）"
  else
    no "缓存只有 ${n} 个 Node 运行时，版本未共存"
  fi

  # 只请求 major（18）时应命中该 major 的最新 patch（缓存里是 18.20.4）
  if matrix_build_offline "$f-minor" "$dir" "" "npm_config_offline=true BP_NODE_VERSION=18"; then
    if has "$f-minor" "node-engine complete: node18.20.4"; then
      ok "只请求 18 时命中缓存的 18.20.4（该 major 最新 patch）"
    else
      no "只请求 18 未命中 18.20.4（$(grep_line "$f-minor" 'node-engine complete: node[0-9.]+')）"
    fi
  else
    no "只请求 18 构建失败"
    log_tail "$f-minor" 25
  fi

  # 降级：最后构建的是 22.x，回到 18.20.4 必须命中缓存
  if matrix_build_offline "$f-downgrade" "$dir" "" "npm_config_offline=true BP_NODE_VERSION=18.20.4" \
     && has "$f-downgrade" "cache hit"; then
    ok "降级回 18.20.4 正确（命中缓存）"
  else
    no "降级回 18.20.4 失败"
    log_tail "$f-downgrade" 25
  fi
}

# ── 私有包缺失（BKS_MATRIX_FULL=1 才跑） ───────────────────────────────
# 私有 registry 在断网下不可达，断言报错点名缺失的包
case_private() {
  local f=node-private dir
  dir=$(fixture_of "$f") || return 1
  ctx "fixture=$dir" "log=$LOG/$f.log"
  if matrix_build_offline "$f" "$dir" "" "npm_config_offline=true"; then
    no "$f 缺私有包时构建未失败"
    log_tail "$f" 25
    return
  fi
  if has "$f" "@fixture-private/missing"; then
    ok "$f 缺私有包时报错点名包名（$(grep_line "$f" '@fixture-private/missing[^ ]*')）"
  else
    no "$f 报错未点名包名"
    log_tail "$f" 25
  fi
}

# ── 主流程 ──────────────────────────────────────────────────────────────
matrix_require_builder

targets=("$@")
[ ${#targets[@]} -eq 0 ] && targets=(node-express)

# 阶段一：在线（下载 Node 运行时 + npm 装包）
echo
echo "== phase online =="
for f in "${targets[@]}"; do
  echo "-- $f"
  case_online "$f" || true
done

# 阶段二：离线（真断网 + npm_config_offline）
echo
echo "== phase offline =="
for f in "${targets[@]}"; do
  echo "-- $f"
  case_offline "$f"
  case_repeat "$f"
done

# 阶段三/四：多版本与私有包（默认不跑）
if [ "${BKS_MATRIX_FULL:-}" = "1" ]; then
  echo
  echo "== phase versions =="
  case_versions
  echo
  echo "== phase private =="
  case_private
fi

matrix_summary
