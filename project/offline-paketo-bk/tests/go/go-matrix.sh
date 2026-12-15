#!/usr/bin/env bash
# Go 夹具离线构建矩阵（构建过程与缓存回归）
#
# 用法：
#   bash project/offline-paketo-bk/tests/go/go-matrix.sh            # 默认：online + offline
#   BKS_MATRIX_FULL=1 bash .../go-matrix.sh                          # 追加 versions/private
#   bash .../go-matrix.sh go-deps                                    # 只跑指定夹具
#
# 前置：builder 镜像已存在（just builder）、podman 可用。
# 隔离：缓存与产物都在 .cache/{deps,project,runs}/* 下，不碰生产缓存。
#
# 分工：
#   构建   → just build-offline / just build-online（项目 justfile）
#   夹具   → fixtures/single（无外部依赖）、fixtures/go-deps（有外部模块）
#   断言   → tests/lib/matrix.sh（与 python/node 矩阵共用）
#   本文件 → Go 用例编排
#
# 离线语义（与 Python 不同，Go 没有 find-links）：
#   - SDK：go-dist 缓存 <cache>/targets/<t>/go/sdk/go<version>，日志「⏭️ 使用缓存的 Go SDK」
#   - 模块：go-build 用 GOMODCACHE=<cache>/shared/gomod，离线靠 GOPROXY=off + 预热缓存
#   - SDK 只下载一次：online 阶段负责下载，offline 阶段必须命中缓存
set -uo pipefail

# 计数器由共享脚手架的 ok/no/sk 累加
# shellcheck disable=SC2034
pass=0 fail=0 skip=0
# shellcheck source=/dev/null
source "$(cd "$(dirname "$0")/.." && pwd)/lib/matrix.sh"

GO_CACHE="$CACHE/targets/$(_target_dir)/go"
GO_SDK_DIR="$GO_CACHE/sdk"
GOMOD_CACHE="$CACHE/shared/gomod"

# ── 夹具 ────────────────────────────────────────────────────────────────
fixture_of() { printf '%s\n' "$FX/$1"; }

# ── 用例 ────────────────────────────────────────────────────────────────
# SDK 是否已预热（决定 offline 阶段能否成立）
_go_sdk_ready() {
  local v="$1"
  [ -x "$GO_SDK_DIR/go$v/bin/go" ] && return 0
  # 允许 major.minor 形式的目录（go-dist 会按前缀匹配）
  ls -d "$GO_SDK_DIR/go$v"* >/dev/null 2>&1
}

# online：首轮构建，负责把 SDK 与模块拉进持久缓存
case_online() {
  local f=$1 dir log="$1-online"
  dir=$(fixture_of "$f") || return 1
  ctx "fixture=$dir" "cache=$GO_CACHE" "log=$LOG/$log.log"
  if matrix_build_online "$log" "$dir"; then
    ok "$f 在线构建成功"
  else
    no "$f 在线构建失败"
    log_tail "$log" 30
    return
  fi
  if _go_sdk_ready 1.27.5; then
    ok "$f Go SDK 已落到持久缓存（$GO_SDK_DIR/go1.27.5）"
  else
    no "$f 在线构建后 SDK 仍不在缓存（$(ls "$GO_SDK_DIR" 2>/dev/null | tr '\n' ' ')）"
  fi
  # 只有带外部依赖的夹具（有 go.sum）才需要验证模块缓存
  if [ -f "$dir/go.sum" ]; then
    if [ -n "$(ls -A "$GOMOD_CACHE" 2>/dev/null)" ]; then
      ok "$f 模块缓存已写入（$(find "$GOMOD_CACHE" -maxdepth 2 -name '*.info' 2>/dev/null | wc -l) 个模块条目）"
    else
      no "$f 模块缓存为空，离线阶段将无法验证 GOPROXY=off"
    fi
  else
    sk "$f 无外部模块（无 go.sum），跳过模块缓存断言"
  fi
}

# offline：真断网 + GOPROXY=off，必须命中缓存且不再下载
case_offline() {
  local f=$1 dir log="$1"
  dir=$(fixture_of "$f") || return 1
  if ! _go_sdk_ready 1.27.5; then
    sk "$f SDK 未预热，跳过离线验证（先跑 online 阶段）"
    return
  fi
  ctx "builder=${_builder_image:-}" "target=$(_target_dir)" "log=$LOG/$log.log"
  if matrix_build_offline "$log" "$dir" "" "GOPROXY=off"; then
    ok "$f 离线构建成功（GOPROXY=off + 断网）"
  else
    no "$f 离线构建失败"
    log_tail "$log" 30
    return
  fi
  if has "$log" "使用缓存的 Go SDK"; then
    ok "$f 命中 SDK 缓存（$(grep_line "$log" '使用缓存的 Go SDK.*')）"
  else
    no "$f 离线构建未命中 SDK 缓存"
    log_tail "$log" 20
  fi
  if has "$log" "⬇️"; then
    no "$f 离线构建仍尝试下载 SDK（$(grep_line "$log" '⬇️.*')）"
  else
    ok "$f 离线构建没有触发下载"
  fi
}

# 重复构建：验证缓存稳定（不清缓存再来一次）
case_repeat() {
  local f=$1 dir log="$1-repeat"
  dir=$(fixture_of "$f") || return 1
  if matrix_build_offline "$log" "$dir" "" "GOPROXY=off"; then
    ok "$f 重复离线构建成功"
  else
    no "$f 重复离线构建失败"
    log_tail "$log" 30
  fi
}

# ── 多 Go 版本（BKS_MATRIX_FULL=1 才跑） ────────────────────────────────
# 规则：只维护"每个 minor 的最新 patch"，不测中间版本。
# 每个版本只下载一次 SDK（online 预热 → offline 命中缓存）。
GO_VERSIONS=(1.25.14 1.26.11 1.27.5)
case_versions() {
  local f=go-versions dir v log_online log_off
  dir=$(fixture_of "$f") || return 1
  ctx "fixture=$dir" "versions=${GO_VERSIONS[*]}" "cache=$GO_SDK_DIR"
  for v in "${GO_VERSIONS[@]}"; do
    echo "-- $f @ go$v"
    log_online="$f-$v-online"
    log_off="$f-$v"
    if matrix_build_online "$log_online" "$dir" "BP_GO_VERSION=$v"; then
      ok "go$v 在线构建成功（SDK 首轮下载）"
    else
      no "go$v 在线构建失败"
      log_tail "$log_online" 25
      continue
    fi
    if has "$log_online" "go-dist complete: go$v"; then
      ok "go$v 版本被正确解析（$(grep_line "$log_online" 'go-dist complete: go[0-9.]+')）"
    else
      no "go$v 实际版本不符（$(grep_line "$log_online" 'go-dist complete: go[0-9.]+')）"
    fi
    if matrix_build_offline "$log_off" "$dir" "" "GOPROXY=off GOTOOLCHAIN=local BP_GO_VERSION=$v"; then
      if has "$log_off" "Go: go$v"; then
        ok "go$v 离线构建成功（go-build 实际使用 $(grep_line "$log_off" 'Go: go[0-9.]+')）"
      else
        ok "go$v 离线构建成功（命中 SDK 缓存）"
      fi
      if has "$log_off" "downloading go1\\."; then
        no "go$v 离线构建仍在下载工具链（$(grep_line "$log_off" 'downloading go1[^ ]*')）"
      else
        ok "go$v 没有触发工具链下载（GOTOOLCHAIN=local）"
      fi
    else
      no "go$v 离线构建失败"
      log_tail "$log_off" 25
    fi
  done

  local n
  n=$(ls -d "$GO_SDK_DIR"/go1.2* 2>/dev/null | wc -l)
  if [ "$n" -ge 3 ]; then
    ok "缓存中并存 ${n} 份 Go SDK（$(ls "$GO_SDK_DIR" | tr '\n' ' ')）"
  else
    no "缓存只有 ${n} 份 SDK，版本未共存"
  fi

  # 降级：最后构建的是 1.27.5，回到 1.25.14 必须命中缓存
  if matrix_build_offline "$f-downgrade" "$dir" "" "GOPROXY=off GOTOOLCHAIN=local BP_GO_VERSION=1.25.14" \
     && has "$f-downgrade" "go-dist complete: go1.25.14"; then
    ok "降级回 1.25.14 正确"
  else
    no "降级回 1.25.14 失败（$(grep_line "$f-downgrade" 'go-dist complete: go[0-9.]+')）"
    log_tail "$f-downgrade" 25
  fi

  # 只请求 minor（1.25）时解析到该 minor 的最新 patch（缓存里是 1.25.14）
  if matrix_build_offline "$f-minor" "$dir" "" "GOPROXY=off GOTOOLCHAIN=local BP_GO_VERSION=1.25"; then
    if has "$f-minor" "go-dist complete: go1.25.14"; then
      ok "只请求 1.25 时解析到最新 patch 1.25.14"
    else
      no "只请求 1.25 未解析到 1.25.14（$(grep_line "$f-minor" 'go-dist complete: go[0-9.]+')）"
    fi
  else
    no "只请求 1.25 构建失败"
    log_tail "$f-minor" 25
  fi
}

# ── 私有模块缺失（BKS_MATRIX_FULL=1 才跑） ─────────────────────────────
# 私有模块在断网 + GOPROXY=off 下必然拿不到，断言报错点名模块路径
case_private() {
  local f=go-private dir
  dir=$(fixture_of "$f") || return 1
  ctx "fixture=$dir" "log=$LOG/$f.log"
  if matrix_build_offline "$f" "$dir" "" "GOPROXY=off GOPRIVATE=example.com/private"; then
    no "$f 缺私有模块时构建未失败"
    log_tail "$f" 25
    return
  fi
  if has "$f" "example.com/private/lib"; then
    ok "$f 缺私有模块时报错点名模块（$(grep_line "$f" 'example\.com/private/lib[^ ]*')）"
  else
    no "$f 报错未点名模块"
    log_tail "$f" 25
  fi
}

# 环境变量优先级：运行时注入（platform env）> builder 镜像 ENV > buildpack 内置兜底
# 验 Go 侧两个镜像源变量：GOPROXY（模块代理，go-build 打印）与 BP_GO_MIRROR（SDK 下载源）
case_env_priority() {
  local f=go-deps dir custom_proxy="https://env-priority.invalid/custom"
  dir=$(fixture_of "$f") || { sk "env-priority 夹具缺失"; return; }
  ctx "fixture=$dir" "builder=${_builder_image:-}" "log=$LOG/$f-env-priority.log"

  # 第一次：不注入变量，应读到 builder 镜像 ENV 的默认值
  if ! matrix_build_online "$f-env-priority-default" "$dir" "BP_LOG_LEVEL=debug"; then
    no "env-priority 默认值构建失败"; log_tail "$f-env-priority-default" 30; return
  fi
  local default_proxy default_mirror
  default_proxy="$(grep_line "$f-env-priority-default" 'GOPROXY=[^ ]*' | head -1)"
  default_proxy="${default_proxy#GOPROXY=}"
  default_mirror="$(grep_line "$f-env-priority-default" 'mirror=[^ ]*' | head -1)"
  default_mirror="${default_mirror#mirror=}"
  if [ -n "$default_proxy" ]; then
    ok "env-priority 读到镜像默认值 GOPROXY=${default_proxy}"
  else
    sk "env-priority 日志未出现 GOPROXY，无法判定默认值"
  fi
  if [ -n "$default_mirror" ]; then
    ok "env-priority 读到镜像默认值 mirror=${default_mirror}"
  else
    sk "env-priority 日志未出现 mirror（需 BP_LOG_LEVEL=debug），无法判定默认值"
  fi

  # 第二次：注入两个变量，应覆盖镜像 ENV
  if ! matrix_build_online "$f-env-priority-override" "$dir" "BP_LOG_LEVEL=debug GOPROXY=${custom_proxy} BP_GO_MIRROR=https://env-priority.invalid/sdk"; then
    no "env-priority 覆盖构建失败"; log_tail "$f-env-priority-override" 30; return
  fi
  local override_proxy override_mirror
  override_proxy="$(grep_line "$f-env-priority-override" 'GOPROXY=[^ ]*' | head -1)"
  override_proxy="${override_proxy#GOPROXY=}"
  override_mirror="$(grep_line "$f-env-priority-override" 'mirror=[^ ]*' | head -1)"
  override_mirror="${override_mirror#mirror=}"
  if [ "$override_proxy" = "$custom_proxy" ]; then
    ok "env-priority 运行时注入覆盖镜像 ENV：GOPROXY=${override_proxy}"
  elif [ -z "$override_proxy" ]; then
    sk "env-priority 日志未出现 GOPROXY，无法判定覆盖"
  else
    no "env-priority GOPROXY 未被覆盖：期望 ${custom_proxy}，实际 ${override_proxy}"
  fi
  if [ "$override_mirror" = "https://env-priority.invalid/sdk" ]; then
    ok "env-priority 运行时注入覆盖镜像 ENV：mirror=${override_mirror}"
  elif [ -z "$override_mirror" ]; then
    sk "env-priority 日志未出现 mirror，无法判定覆盖"
  else
    no "env-priority BP_GO_MIRROR 未被覆盖：实际 ${override_mirror}"
  fi
}

# ── 主流程 ──────────────────────────────────────────────────────────────
matrix_require_builder

targets=("$@")
[ ${#targets[@]} -eq 0 ] && targets=(go-deps single)

# 阶段一：在线（下载 SDK + 拉模块；默认只跑这一轮，避免重复下载）
echo
echo "== phase online =="
for f in "${targets[@]}"; do
  echo "-- $f"
  case_online "$f" || true
done

# 阶段二：离线（真断网 + GOPROXY=off）
echo
echo "== phase offline =="
for f in "${targets[@]}"; do
  echo "-- $f"
  case_offline "$f"
  case_repeat "$f"
done

# 阶段三/四：多版本与私有模块（默认不跑，避免无谓的 SDK 下载与时长）
if [ "${BKS_MATRIX_FULL:-}" = "1" ]; then
  echo
  echo "== phase versions =="
  case_versions
  echo
  echo "== phase private =="
  case_private
fi

# 阶段五：环境变量优先级（运行时注入 > 镜像 ENV > 内置兜底）
echo
echo "== phase env-priority =="
case_env_priority

matrix_summary
