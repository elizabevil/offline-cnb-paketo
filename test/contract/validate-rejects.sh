#!/usr/bin/env bash
# 契约：坏配置必须被拒绝（证明校验有效，而不是"写了没用"）
source "$(dirname "$0")/../lib/common.sh"
CASE="contract/validate"
tmp="$(mktemp -d)"; trap 'rm -rf "${tmp}"' EXIT

# 基线：最小可展开的 cnb/v2 配置（只有一条 shell 阶段，不碰物料与镜像）
cat > "${tmp}/base.toml" <<EOF
apiVersion = "cnb/v2"
kind = "Pipeline"

[metadata]
name = "bad"

[materials]
manifest = "${REPO_ROOT}/project/assets.toml"

[images]
output_registry = "localhost"

[[images.targets]]
id = "amd64-debian-gnu"
platform = "linux-amd64"
variant = "debian"
libc = "gnu"

[[images.upstreams]]
id = "debian"
multi_arch = false

[images.upstreams.platforms]
linux-amd64 = "debian:trixie-slim"
linux-arm64 = "debian:trixie-slim-linuxarm64"

[[images.variants]]
id = "debian"
base = "upstreams.debian"

[[stages.shell]]
name = "noop"
run = ["true"]
requires = ["base.toml"]
EOF

# 基线必须能通过，否则后面的"拒绝"没有意义
assert_ok "\"${CNB}\" pipeline plan '${tmp}/base.toml'" "基线配置可展开"

# v1 协议不再支持：必须是硬错误，不能降级解析
sed 's|"cnb/v2"|"cnb/v1"|' "${tmp}/base.toml" > "${tmp}/v1.toml"
assert_fail "\"${CNB}\" pipeline plan '${tmp}/v1.toml'" "apiVersion cnb/v1 应失败"

# 未声明的 variant
sed 's|variant = "debian"|variant = "ghost"|' "${tmp}/base.toml" > "${tmp}/variant.toml"
assert_fail "\"${CNB}\" pipeline plan '${tmp}/variant.toml'" "引用未声明的 variant 应失败"

# 未知 kind：没有 stages.bogus 这个组，字段无处可放 → 未知顶层键/结构不合法
sed 's|\[\[stages.shell\]\]|[[stages.bogus]]|' "${tmp}/base.toml" > "${tmp}/kind.toml"
assert_fail "\"${CNB}\" pipeline plan '${tmp}/kind.toml'" "未知 stage kind 应失败"

# needs 成环
cp "${tmp}/base.toml" "${tmp}/cycle.toml"
cat >> "${tmp}/cycle.toml" <<'EOF'

[[stages.shell]]
name = "a"
needs = ["b"]
run = ["true"]
requires = ["base.toml"]

[[stages.shell]]
name = "b"
needs = ["a"]
run = ["true"]
requires = ["base.toml"]
EOF
assert_fail "\"${CNB}\" pipeline plan '${tmp}/cycle.toml'" "needs 成环应失败"

# 引用不存在的镜像契约条目
sed 's|\[\[stages.shell\]\]|[[stages.image]]\nimage = "ghost"\ndockerfile = "x.dockerfile"|' "${tmp}/base.toml" > "${tmp}/image.toml"
assert_fail "\"${CNB}\" pipeline plan '${tmp}/image.toml'" "引用不存在的 image_id 应失败"

# 不存在的 target
assert_fail "\"${CNB}\" pipeline plan '${tmp}/base.toml' --target ghost" "未知 --target 应失败"
done_
