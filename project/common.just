# 两个项目共享的无副作用入口。
# 依赖调用方定义：_cnb、_dir、_root、_profile、_manifest、component、variant。
# 参数约定：不声明位置参数；具名参数写在 recipe 名之前（just 顶层变量覆盖），
#           例如 `just component=pind variant=distroless image-test`。

# 兜底：把 just 的原始报错换成可读提示。
# `just builder platform=linux-arm64` 里的 platform=... 会被 just 当成第二个 recipe 名，
# 报出 "justfile does not contain recipe `platform=linux-arm64`"，与真实原因无关。
# 所以每个零参 recipe 都声明 *args 并把它转到这里：有参数就明确报错。
_noargs name *a:
    @[ -z "{{a}}" ] || { \
      echo "  ✗ 具名参数要写在 recipe 名之前：just <name>=<value> {{name}}" >&2; \
      echo "    写在后面的 {{a}} 会被 just 当成第二个 recipe 名。" >&2; \
      echo "    可用的 <name> 见 just --list 中 {{name}} 的注释；也可用环境变量兜底。" >&2; \
      exit 2; }

# 只打印执行计划
[group('计划')]
plan *args:
    @{{_cnb}} pipeline plan {{_profile}} {{args}}

# 下载 + 校验 + 解包
[group('物料')]
fetch *asset-ids:
    @{{_cnb}} materials fetch --file {{_manifest}} {{asset-ids}}

# 校验物料与 pipeline
[group('物料')]
verify *args: (_noargs "verify" args)
    @{{_cnb}} materials verify --file {{_manifest}}
    @{{_cnb}} check --scope pipeline {{_dir}}

# 项目静态校验
[group('物料')]
check *args: (_noargs "check" args)
    @{{_cnb}} check --scope pipeline --scope materials --assets {{_manifest}} {{_dir}}

# 生成/刷新锁文件
[group('物料')]
lock *asset-ids:
    @{{_cnb}} materials lock {{asset-ids}} --file {{_manifest}}

# 打印占位符解析值
[group('计划')]
vars:
    @{{_cnb}} pipeline variables {{_profile}}

# 同步 order.toml 中 asset 提供的 buildpack 版本
[group('物料')]
generate-order *args: (_noargs "generate-order" args)
    @{{_cnb}} generate buildpack-order --dir {{_root}}/buildpacks/paketo --order {{_order}} --assets {{_manifest}}

# 生成 buildpacks 的 CNB 布局
# 共享脚本注入（<src>/common → 引用它的 bin/_<name>）与 vendored 官方二进制合并
# （<src>/../vendor）都由 `cnb buildpack layout` 完成，保证 CLI 单独执行时产物完整。
[group('物料')]
layout *args: (_noargs "layout" args)
    @{{_cnb}} buildpack layout --dir {{_root}}/buildpacks/paketo --out {{_dir}}/.build/buildpacks

# 单个 runtime 变体的镜像测试
#   just image-test                                 默认（component/variant 各自兜底）
#   just component=dind variant=distroless image-test
[group('镜像')]
image-test *args: (_noargs "image-test" args)
    @{{_dir}}/tests/images/runtime-{{component}}-{{variant}}.sh

# 跑 tests/images/ 下全部变体
[group('镜像')]
images-test *args: (_noargs "images-test" args)
    @set -eu; for f in {{_dir}}/tests/images/runtime-*.sh; do echo "== $f"; "$f"; done
