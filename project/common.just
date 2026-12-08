# 两个项目共享的无副作用入口。
# 依赖调用方定义：_cnb、_dir、_root、_profile、_manifest。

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
# 共享脚本单一真源在 buildpacks/paketo/common/，layout 时复制进各 buildpack 的 bin/：
# buildpack 的 bin/build 里出现 _<name>.sh 就复制对应文件，不出现则不复制。
layout:
    @mkdir -p {{_dir}}/.build
    @{{_cnb}} buildpack layout --dir {{_root}}/buildpacks/paketo --out {{_dir}}/.build/buildpacks
    @set -eu; \
      for bp in {{_dir}}/.build/buildpacks/*/*/; do \
        [ -f "${bp}bin/build" ] || continue; \
        for src in {{_root}}/buildpacks/paketo/common/*.sh; do \
          [ -e "${src}" ] || continue; \
          name="_$(basename -- "${src}")"; \
          grep -qF -- "${name}" "${bp}bin/build" 2>/dev/null || continue; \
          install -m 0644 -- "${src}" "${bp}bin/${name}"; \
        done; \
      done
    @set -eu; \
      for src in {{_root}}/buildpacks/vendor/*/*/; do \
        [ -d "${src}" ] || continue; \
        name="$(basename -- "$(dirname -- "${src}")")"; \
        ver="$(basename -- "${src}")"; \
        dst="{{_dir}}/.build/buildpacks/${name}/${ver}"; \
        [ -d "${dst}" ] && continue; \
        mkdir -p "$(dirname -- "${dst}")"; \
        cp -a -- "${src}" "${dst}"; \
        echo "  + vendor ${name}:${ver}"; \
      done

# 单个 runtime 变体的镜像测试
image-test component variant:
    @{{_dir}}/tests/images/runtime-{{component}}-{{variant}}.sh

# 跑 tests/images/ 下全部变体
images-test:
    @set -eu; for f in {{_dir}}/tests/images/runtime-*.sh; do echo "== $f"; "$f"; done
