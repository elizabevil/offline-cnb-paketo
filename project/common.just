# 两个项目共享的无副作用入口。
# 依赖调用方定义：_cnb、_dir、_root、_profile、_manifest、component、variant。
# 参数约定：不声明位置参数；具名参数写在 recipe 名之前（just 顶层变量覆盖），
#           例如 `just component=pind variant=distroless image-test`。

# 只打印执行计划
plan *args:
    @{{_cnb}} pipeline plan {{_profile}} {{args}}

# 下载 + 校验 + 解包
fetch *ids:
    @{{_cnb}} materials fetch --file {{_manifest}} {{ids}}

# 校验物料与 pipeline
verify:
    @{{_cnb}} materials verify --file {{_manifest}}
    @{{_cnb}} check --scope pipeline {{_dir}}

# 项目静态校验
check:
    @{{_cnb}} check --scope pipeline --scope materials --assets {{_manifest}} {{_dir}}

# 生成/刷新锁文件
lock *ids:
    @{{_cnb}} materials lock {{ids}} --file {{_manifest}}

# 打印占位符解析值
vars:
    @{{_cnb}} pipeline variables {{_profile}}

# 同步 order.toml 中 asset 提供的 buildpack 版本
generate-order:
    @{{_cnb}} generate buildpack-order --dir {{_root}}/buildpacks/paketo --order {{_order}} --assets {{_manifest}}

# 生成 buildpacks 的 CNB 布局
# 共享脚本注入（<src>/common → 引用它的 bin/_<name>）与 vendored 官方二进制合并
# （<src>/../vendor）都由 `cnb buildpack layout` 完成，保证 CLI 单独执行时产物完整。
layout:
    @{{_cnb}} buildpack layout --dir {{_root}}/buildpacks/paketo --out {{_dir}}/.build/buildpacks

# 单个 runtime 变体的镜像测试
#   just image-test                                 默认（component/variant 各自兜底）
#   just component=dind variant=distroless image-test
image-test:
    @{{_dir}}/tests/images/runtime-{{component}}-{{variant}}.sh

# 跑 tests/images/ 下全部变体
images-test:
    @set -eu; for f in {{_dir}}/tests/images/runtime-*.sh; do echo "== $f"; "$f"; done
