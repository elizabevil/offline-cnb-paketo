# Builder 镜像目录结构

> 状态：**当前实现**。本文是 builder 镜像内文件系统的唯一清单。
> 新增/调整路径前必须先改本表，否则不允许出现在镜像里。

## 1. 规则

1. **一个路径只归一个写入者**：dockerfile / pipeline stage / `cnb` 命令 / buildpack / lifecycle，五选一
2. **只读与可写必须写明**：构建期由 bksmartpacker 挂载的路径标"挂载"，镜像内置的标"镜像"
3. **不新增未登记的顶层目录**：`/cnb/` 下只认本文列出的子目录
4. 与 CNB 规范冲突的命名不可接受（例如把共享库放进 `/cnb/buildpacks/` 会被 lifecycle 当成 buildpack 扫描）

## 2. 镜像内置路径

镜像构建入口：`project/offline-paketo-bk/docker/variants/<variant>/builder.dockerfile`
（debian 与 distroless 两份内容一致，仅 `BASE_IMAGE_TAG` 不同，因此路径完全一致）。

| 路径 | 内容 | 写入者 | 读取者 | 入镜像 |
|---|---|---|---|---|
| `/cnb/lifecycle/` | detector/analyzer/restorer/builder/exporter/launcher | dockerfile（bundle 物料） | lifecycle 入口 | ✅ |
| `/cnb/lifecycle/entrypoint.sh` | 容器入口，转调 `cnb lifecycle run` | dockerfile（`docker/common/`） | 容器 ENTRYPOINT | ✅ |
| `/cnb/order.toml` | 全局 detect 顺序 | `just generate-order`（`cnb generate buildpack-order`）→ `docker/common/order.toml` → dockerfile COPY | lifecycle detector | ✅ |
| `/cnb/buildpacks/<id>/<ver>/` | 自研组件布局（含 `bin/_*.sh` 注入结果） | `cnb buildpack layout` 产出目录 → dockerfile `COPY --from=buildpacks` | lifecycle detect/build | ✅ |
| `/cnb/buildpacks/paketo-buildpacks_procfile/<ver>/` | 官方 procfile 组件 | dockerfile（bundle 物料） | lifecycle detect/build | ✅ |
| `/cnb/tools/cnb` | `cnb` 单二进制（layout/sbom/check/lifecycle 等） | dockerfile（bundle 物料） | buildpack 脚本（`CNB_TOOL`）、entrypoint | ✅ |
| `/cnb/go-mirror` | Go SDK 下载源（一行文本） | dockerfile `RUN echo`（`BP_GO_MIRROR` 构建参数） | `go-dist` | ✅ |
| `/cnb/python-backends/<name>/<ver>/` | Python 构建后端物料（poetry-core、setuptools） | dockerfile（bundle 物料） | `python-sources.sh` 的 find-links | ✅ |
| `/usr/local/bin/{fnm,uv,uvx,jq,yq,xh,pack}` | 运行时与辅助工具 | dockerfile（bundle 物料） | buildpack（`uv.sh`、`go-dist`、`node-engine`）、`cnb` | ✅ |
| `/layers`、`/layers/output`、`/app` | lifecycle 工作目录与应用目录（空目录 + 属主 cnb） | dockerfile `RUN mkdir` | lifecycle | ✅ |

## 3. 构建期挂载（不进镜像）

由 `bksmartpacker`（及 `just` 传入的额外挂载）在启动构建容器时绑定：

| 路径 | 内容 | 来源 | 权限 |
|---|---|---|---|
| `/cnb/work/` | 单次构建工作区：`source/source.tgz`、`layers/`、`platform/`、`run/`、`out/`、`tmp/` | `BKS_WORKSPACE_HOST_DIR`，未设置则临时目录 | 读写 |
| `/workspace` | 应用源码目录（buildpack 的 `CNB_APP_DIR` 常见取值） | 工作区 `app/` 子目录 | 读写 |
| `/app` | lifecycle 默认 app 目录（镜像内创建；`CNB_APP_DIR` 优先） | 镜像目录 | 读写 |
| `/platform/` | platform env、`env/` 下的构建变量 | 工作区 `platform/` | **只读** |
| `/layers/cache/` | 跨构建缓存（`CNB_CACHE_DIR`），布局见 [cache-layout.md](cache-layout.md) | `BKS_CACHE_HOST_DIR` | 读写 |
| `/cnb/wheels/` | 本地 wheel/sdist 目录（`BKS_WHEELS_DIR`），注入 `BKS_PY_WHEELS_ROOT` | `BKS_WHEELS_DIR` | **只读** |
| `/cnb/runtimes/` | 挂载的本地运行时（`<lang>/<version>/`） | `BKS_RUNTIME_HOST_DIR`（`BKS_CONTAINER_MOUNTS` 传入） | **只读** |

`CNB_APP_DIR` 可能是 `/workspace` 或 `/app`，所以 buildpack 一律用
`resolve_app_dir()`（`common/shell-base.sh`）解析，不要硬编码。

## 4. 归属边界

| 类别 | 路径 | 说明 |
|---|---|---|
| **CNB 规范路径** | `/cnb/lifecycle/`、`/cnb/buildpacks/`、`/cnb/order.toml`、`/cnb/process/` | 名字与语义由 CNB 规范决定，不可改名 |
| **本项目自建路径** | `/cnb/tools/`、`/cnb/go-mirror`、`/cnb/python-backends/` | 我们自己的约定，新增时登记到本文 |
| **挂载路径** | `/cnb/work`、`/workspace`、`/platform`、`/layers/cache`、`/cnb/wheels`、`/cnb/runtimes` | 由 bksmartpacker / justfile 决定，不进镜像 |

## 5. 待定：共享 shell 库的落点

现状：公共 shell 库靠 `buildpack.toml` 的 `metadata.shared-libs` 声明，由
`cnb buildpack layout` 复制到各组件 `bin/_<name>.sh`。这条被判定为
"`cnb` 直接操作 `.sh`，不合适"。

方案 A（待实施）：镜像内提供只读共享目录，buildpack 直接 `source`：

```
/cnb/share/shell/{shell-base,python-sources,uv}.sh
```

- 写入者：dockerfile（`COPY buildpacks/paketo/common/`）
- 读取者：所有 buildpack 的 `bin/build`
- 权限：只读（镜像内，`/cnb` 整体 root 所有）
- 随之删除：`metadata.shared-libs` 声明与 `cnb` 的注入逻辑

**该路径尚未批准，批准后才落地并更新本文第 2 节。**

## 6. 相关文档

- [cache-layout.md](cache-layout.md)：`/layers/cache` 的 target 布局
- [cnb-binaries.md](cnb-binaries.md)：`/cnb/tools/cnb` 单二进制边界
- [buildpack-package.md](../config/buildpack-package.md)：`/cnb/buildpacks` 布局规则
- [architecture.md](../projects/offline-paketo-bk/architecture.md)：项目整体流程
