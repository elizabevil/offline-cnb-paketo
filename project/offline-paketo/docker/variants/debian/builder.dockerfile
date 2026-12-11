# =============================================================================
# offline-paketo: 离线 CNB Builder 镜像
# 内含 lifecycle + 自建 Procfile/Node/Python buildpack
# -----------------------------------------------------------------------------
# 依赖: 需要先构建 base 镜像 (base.dockerfile) 或指定基础镜像
# -----------------------------------------------------------------------------
# 构建方式:
#   docker build -t localhost/offline-paketo/builder:<arch>-debian -f docker/Dockerfile . \
#     --build-arg BASE_IMAGE_TAG=localhost/offline-paketo/base:<arch>-debian
#
#   一步构建（自动先构建 base）:
#   just docker-build
# -----------------------------------------------------------------------------
# 使用方式:
#   pack build my-app --builder localhost/offline-paketo/builder:<arch>-debian
# =============================================================================

# ═════════════════════════════════════════════════════════════════════════
# 构建参数（默认值来自 scripts/config.just）
# ═════════════════════════════════════════════════════════════════════════
ARG BASE_IMAGE_TAG

# ── 基于 base 镜像构建最终 builder ──────────────────────────────────────
FROM ${BASE_IMAGE_TAG} AS final

# pack 要求：构建容器使用的非 root 用户/组
ENV CNB_USER_ID=1000
ENV CNB_GROUP_ID=1000
ARG FNM_VERSION
ARG LIFECYCLE_VERSION
ARG UV_VERSION

ARG BUNDLE_ARCH

# ── CNB Lifecycle ─────────────────────────────────────────────────────────
COPY --from=bundle /${BUNDLE_ARCH}/binaries/lifecycle/${LIFECYCLE_VERSION}/ /cnb/lifecycle/

# cnb CLI（本地构建物料）：作为 lifecycle 执行器
ARG CNB_VERSION
COPY --from=bundle /${BUNDLE_ARCH}/binaries/cnb/${CNB_VERSION}/cnb /cnb/tools/cnb
RUN chmod +x /cnb/tools/cnb

# ── 运行时工具（fnm → Node, uv/uvx → Python） ────────────
COPY --from=bundle /${BUNDLE_ARCH}/binaries/fnm/${FNM_VERSION}/fnm       /usr/local/bin/fnm
COPY --from=bundle /${BUNDLE_ARCH}/binaries/uv/${UV_VERSION}/uv        /usr/local/bin/uv
COPY --from=bundle /${BUNDLE_ARCH}/binaries/uv/${UV_VERSION}/uvx       /usr/local/bin/uvx

# ── 离线工具与构建后端的版本（来自物料清单） ─────────────────
ARG XH_VERSION
ARG PACK_VERSION
ARG POETRY_CORE_VERSION
ARG SETUPTOOLS_VERSION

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

# ── 自研离线 Buildpacks（用本地 Go SDK / fnm / uv，不联网） ───────────────

# procfile 来自物料（官方多架构 release 包）
ARG PROCFILE_VERSION
ARG BUILDPACK_ARCH
COPY --from=bundle /${BUNDLE_ARCH}/binaries/procfile/${PROCFILE_VERSION}/buildpack.toml /cnb/buildpacks/paketo-buildpacks_procfile/${PROCFILE_VERSION}/buildpack.toml
COPY --from=bundle /${BUNDLE_ARCH}/binaries/procfile/${PROCFILE_VERSION}/linux/${BUILDPACK_ARCH}/ /cnb/buildpacks/paketo-buildpacks_procfile/${PROCFILE_VERSION}/

# ═══════════════════════════════════════════════════════════
# 共享 shell 库（只读，buildpack 直接 source）
# ═══════════════════════════════════════════════════════════
COPY --from=shell / /cnb/share/shell/
# COPY 会保留源文件权限；统一放宽为 a+rX，避免源文件 0600 时构建用户读不到
RUN chmod -R a+rX /cnb/share/shell

# ── 离线工具（xh：buildpack 下载 SDK 用） ───────────────────
COPY --from=bundle /${BUNDLE_ARCH}/binaries/xh/${XH_VERSION}/xh   /usr/local/bin/xh

# ── Python 构建后端（物料提供，sdist 构建隔离用） ─────────────
# uv 的构建隔离按 find-links 找构建后端；这里按 <lang>/backends/<name>/<version>/ 铺开，
# pip-install 会把每个子目录追加为 find-links。
COPY --from=bundle /${BUNDLE_ARCH}/binaries/poetry-core/${POETRY_CORE_VERSION}/ /cnb/share/python/backends/poetry-core/${POETRY_CORE_VERSION}/
COPY --from=bundle /${BUNDLE_ARCH}/binaries/setuptools/${SETUPTOOLS_VERSION}/ /cnb/share/python/backends/setuptools/${SETUPTOOLS_VERSION}/

# ── pack CLI（镜像头声明的 pack build 用法需要） ────────────
COPY --from=bundle /${BUNDLE_ARCH}/binaries/pack/${PACK_VERSION}/pack  /usr/local/bin/pack

# ── 全局 order（决定 detect 顺序） ───────────────────────────────────────
COPY --from=buildpacks / /cnb/buildpacks/
RUN chmod +x /cnb/buildpacks/*/*/bin/* 2>/dev/null || true

COPY docker/common/order.toml /cnb/order.toml


# ── 统一入口脚本（单次 run 完成 detect→build→analyze→export） ──────────
COPY docker/common/lifecycle-entrypoint.sh /cnb/lifecycle/entrypoint.sh
RUN chmod +x /cnb/lifecycle/entrypoint.sh

# ── Platform 目录（buildpack 配置入口） ──────────────────────────────────
RUN mkdir -p /platform/env

# ── 非 root 用户（lifecycle detect/build 拒绝以 root 运行） ────────────
RUN mkdir -p /layers /workspace && \
    useradd -u 1000 -m cnb && \
    chown -R cnb:cnb /cnb /platform /layers /workspace
USER cnb

# ── OCI Labels ────────────────────────────────────────────────────────────
# stack.id / builder.stack 不声明：我们的 buildpack 是 composite（声明
# order），规范里 order 与 stacks 互斥；且实际 base 是 debian 13 trixie，
# 不是 bionic。stack 信息由 io.buildpacks.base.distro.* 表达。

# ── 环境变量 ──────────────────────────────────────────────────────────────
ENV PATH="/cnb/lifecycle:${PATH}"

# ── 入口（统一 pipeline，通过环境变量控制各步骤） ─────────────────────
ENTRYPOINT ["/cnb/lifecycle/entrypoint.sh"]
CMD []
