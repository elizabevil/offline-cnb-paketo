# =============================================================================
# offline-paketo-bk: 最终 builder 镜像（BK 对齐，无 pack 依赖）
# 单镜像包含：lifecycle + 4 个 buildpack + 运行时工具 + CNB 元数据
# 
# 供 bksmartpacker 直接使用：
#   bksmartpacker --builder-image localhost/offline-paketo-bk/builder:amd64-debian
# =============================================================================

ARG BASE_IMAGE_TAG

FROM ${BASE_IMAGE_TAG}

# pack 要求：构建容器使用的非 root 用户/组
ENV CNB_USER_ID=1000
ENV CNB_GROUP_ID=1000
ARG FNM_VERSION
ARG JQ_VERSION
ARG LIFECYCLE_VERSION
ARG PACK_VERSION
ARG POETRY_CORE_VERSION
ARG SETUPTOOLS_VERSION
ARG UV_VERSION
ARG YQ_VERSION
ARG XH_VERSION

ARG BUNDLE_ARCH
ARG APP_DIR=/app

# ═══════════════════════════════════════════════════════════
# CNB Lifecycle（detector, builder, analyzer, exporter, launcher）
# ═══════════════════════════════════════════════════════════
COPY --from=bundle /${BUNDLE_ARCH}/binaries/lifecycle/${LIFECYCLE_VERSION}/ /cnb/lifecycle/

# 构建期镜像源默认值（可用 --build-arg 覆盖；运行时可用同名环境变量覆盖）
# 优先级：运行时平台 env > 镜像 ENV > buildpack 内置兜底
ARG BP_GO_MIRROR=https://mirrors.aliyun.com/golang/
ARG GOPROXY=https://goproxy.cn,direct
ARG UV_PYTHON_INSTALL_MIRROR=https://gh-proxy.com/https://github.com/astral-sh/python-build-standalone/releases/download
ARG UV_INDEX_URL=https://pypi.tuna.tsinghua.edu.cn/simple
ARG FNM_NODE_DIST_MIRROR=https://npmmirror.com/mirrors/node/
ARG NPM_CONFIG_REGISTRY=https://registry.npmmirror.com
ARG TARGET_LIBC
ENV BP_GO_MIRROR=${BP_GO_MIRROR} \
    GOPROXY=${GOPROXY} \
    UV_PYTHON_INSTALL_MIRROR=${UV_PYTHON_INSTALL_MIRROR} \
    UV_INDEX_URL=${UV_INDEX_URL} \
    FNM_NODE_DIST_MIRROR=${FNM_NODE_DIST_MIRROR} \
    NPM_CONFIG_REGISTRY=${NPM_CONFIG_REGISTRY} \
    CNB_TARGET_LIBC=${TARGET_LIBC}
# 文件兜底（Go 历史约定，保留）
RUN mkdir -p /cnb/share/go && \
    echo "${BP_GO_MIRROR}" > /cnb/share/go/mirror

# cnb CLI（本地构建物料）：作为 lifecycle 执行器
ARG CNB_VERSION
COPY --from=bundle /${BUNDLE_ARCH}/binaries/cnb/${CNB_VERSION}/cnb /cnb/tools/cnb
COPY --from=bundle /${BUNDLE_ARCH}/binaries/cnb/${CNB_VERSION}/cnb.buildinfo.json /cnb/tools/cnb.buildinfo.json
RUN chmod +x /cnb/tools/cnb

# ═══════════════════════════════════════════════════════════
# 共享 shell 库（只读，buildpack 直接 source）
# ═══════════════════════════════════════════════════════════
COPY --from=shell / /cnb/share/shell/
# COPY 会保留源文件权限；统一放宽为 a+rX，避免源文件 0600 时构建用户读不到
RUN chmod -R a+rX /cnb/share/shell

# ═══════════════════════════════════════════════════════════
# Buildpacks（完全离线，本地打包）
# ═══════════════════════════════════════════════════════════

# procfile 来自物料（官方多架构 release 包）
ARG PROCFILE_VERSION
ARG BUILDPACK_ARCH
COPY --from=bundle /${BUNDLE_ARCH}/binaries/procfile/${PROCFILE_VERSION}/buildpack.toml /cnb/buildpacks/paketo-buildpacks_procfile/${PROCFILE_VERSION}/buildpack.toml
COPY --from=bundle /${BUNDLE_ARCH}/binaries/procfile/${PROCFILE_VERSION}/linux/${BUILDPACK_ARCH}/ /cnb/buildpacks/paketo-buildpacks_procfile/${PROCFILE_VERSION}/

# ═══════════════════════════════════════════════════════════
# 全局 order（决定 detect 顺序）
# ═══════════════════════════════════════════════════════════
COPY --from=buildpacks / /cnb/buildpacks/
RUN chmod +x /cnb/buildpacks/*/*/bin/* 2>/dev/null || true

COPY docker/common/order.toml /cnb/order.toml

# ═══════════════════════════════════════════════════════════
# 运行时工具（fnm→Node, uv/uvx→Python）
# ═══════════════════════════════════════════════════════════
COPY --from=bundle /${BUNDLE_ARCH}/binaries/fnm/${FNM_VERSION}/fnm  /usr/local/bin/fnm
COPY --from=bundle /${BUNDLE_ARCH}/binaries/uv/${UV_VERSION}/uv   /usr/local/bin/uv
COPY --from=bundle /${BUNDLE_ARCH}/binaries/uv/${UV_VERSION}/uvx  /usr/local/bin/uvx

# ── 离线工具（jq, yq） ───────────────────────────────────────
COPY --from=bundle /${BUNDLE_ARCH}/binaries/jq/${JQ_VERSION}/jq   /usr/local/bin/jq
COPY --from=bundle /${BUNDLE_ARCH}/binaries/yq/${YQ_VERSION}/yq   /usr/local/bin/yq
COPY --from=bundle /${BUNDLE_ARCH}/binaries/xh/${XH_VERSION}/xh   /usr/local/bin/xh

# ── Docker CLI（bksmartpacker 镜像层推送用） ─────────────────

# ── Python 构建后端（物料提供，sdist 构建隔离用） ─────────────
# uv 的构建隔离按 find-links 找构建后端；这里按 <lang>/backends/<name>/<version>/ 铺开，
# pip-install 会把每个子目录追加为 find-links。
# 注意：解释器自带的 setuptools 不在这里，它走 ensurepip/_bundled。
COPY --from=bundle /${BUNDLE_ARCH}/binaries/poetry-core/${POETRY_CORE_VERSION}/ /cnb/share/python/backends/poetry-core/${POETRY_CORE_VERSION}/
COPY --from=bundle /${BUNDLE_ARCH}/binaries/setuptools/${SETUPTOOLS_VERSION}/ /cnb/share/python/backends/setuptools/${SETUPTOOLS_VERSION}/

# ── pack CLI（调试用，bksmartpacker 场景不需要） ────────────
COPY --from=bundle /${BUNDLE_ARCH}/binaries/pack/${PACK_VERSION}/pack  /usr/local/bin/pack

# ═══════════════════════════════════════════════════════════
# CNB 基础设施
# ═══════════════════════════════════════════════════════════
COPY docker/common/lifecycle-entrypoint.sh /cnb/lifecycle/entrypoint.sh
RUN chmod +x /cnb/lifecycle/entrypoint.sh
RUN mkdir -p /platform/env

# ═══════════════════════════════════════════════════════════
# cnb 非 root 用户：detect/build 拒绝以 root 运行
# export 需要 root → 默认 USER root，entrypoint 中用 su -c 降权
# ═══════════════════════════════════════════════════════════
RUN mkdir -p /layers /layers/output ${APP_DIR} && \
    useradd -u 1000 -m cnb 2>/dev/null || true && \
    chown -R root:root /cnb && \
    chown -R cnb:cnb /platform /layers ${APP_DIR} 2>/dev/null || true

# ═══════════════════════════════════════════════════════════
# OCI Labels（bksmartpacker / CNB 工具识别用）
# stack.id 不声明：我们的 buildpack 是 composite（声明 order），规范里
# order 与 stacks 互斥；且实际 base 是 debian 13 trixie，不是 bionic。
# stack 信息由 io.buildpacks.base.distro.* 表达。
# ═══════════════════════════════════════════════════════════

# ═══════════════════════════════════════════════════════════
# 环境变量 + 入口
# ═══════════════════════════════════════════════════════════
ENV PATH="/cnb/lifecycle:${PATH}"

ENTRYPOINT ["/cnb/lifecycle/entrypoint.sh"]
CMD []
