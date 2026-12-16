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
| `/cnb/tools/cnb` | `cnb` 单二进制（layout/sbom/check/lifecycle 等） | dockerfile（bundle 物料） | buildpack 脚本（`CNBX_TOOL`）、entrypoint | ✅ |
| `/cnb/share/go/mirror` | Go SDK 下载源（一行文本） | dockerfile `RUN echo`（`BP_GO_MIRROR` 构建参数） | `go-dist` | ✅ |
| `/cnb/share/python/backends/<name>/<ver>/` | Python 构建后端物料（poetry-core、setuptools） | dockerfile（bundle 物料） | `python-sources.sh` 的 find-links | ✅ |
| `/cnb/share/shell/<name>.sh` | 共享 shell 库（shell-base / python-sources / uv） | dockerfile（`COPY --from=shell`，源 `buildpacks/paketo/common/`） | 各 buildpack 的 `bin/build` | ✅ |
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
| `/layers/cache/` | 跨构建缓存（`CNB_CACHE_DIR`），布局见 [DES-004-cache-layout.md](DES-004-cache-layout.md) | `BKS_CACHE_HOST_DIR` | 读写 |
| `/cnb/share/wheels/` | 本地 wheel/sdist 目录（`BKS_WHEELS_DIR`），注入 `BKS_PY_WHEELS_ROOT`；真实项目的包根 `pkgs/` 也通过 `BKS_WHEELS_DIR=<pkg>/pkgs` 显式传入（平台不自动识别） | `BKS_WHEELS_DIR` | **只读** |
| `/cnb/share/runtimes/` | 挂载的本地运行时（`<lang>/<version>/`） | `BKS_RUNTIME_HOST_DIR`（`BKS_CONTAINER_MOUNTS` 传入） | **只读** |

`CNB_APP_DIR` 可能是 `/workspace` 或 `/app`，所以 buildpack 一律用
`resolve_app_dir()`（`common/shell-base.sh`）解析，不要硬编码。

## 4. 归属边界

| 类别 | 路径 | 说明 |
|---|---|---|
| **CNB 规范路径** | `/cnb/lifecycle/`、`/cnb/buildpacks/`、`/cnb/order.toml`、`/cnb/process/` | 名字与语义由 CNB 规范决定，不可改名 |
| **本项目自建路径** | `/cnb/tools/`、`/cnb/share/` | 我们自己的约定，新增时登记到本文 |
| **挂载路径** | `/cnb/work`、`/workspace`、`/platform`、`/layers/cache`、`/cnb/share/wheels`、`/cnb/share/runtimes` | 由 bksmartpacker / justfile 决定，不进镜像 |

## 5. `/cnb/share`：本项目自有资产根

```
/cnb/share/shell/<name>.sh                     跨语言共享脚本
/cnb/share/<lang>/backends/<name>/<version>/   构建后端物料（python: poetry-core、setuptools）
/cnb/share/<lang>/mirror                       下载源配置（go：一行文本）
/cnb/share/runtimes/<lang>/<version>/          运行时资产（挂载；宿主根只有一个，保留 <lang> 二级）
```

**语言优先**：语言自己的资产放在 `/cnb/share/<lang>/` 下（`python/backends`、`go/mirror`），
读路径就能看出归属。唯一例外是**运行时挂载**：宿主只有一个运行时根目录
（`BKS_RUNTIME_HOST_DIR`），整体挂到 `/cnb/share/runtimes`，因此保留 `<lang>/<version>`
二级结构，避免为每种语言单独挂载、也避免覆盖 `/cnb/share/<lang>/` 下其它资产。

约定：`/cnb/share` 下全部**只读**、全部属于本项目，不与 CNB 规范路径混放。
新增子目录必须先在第 2/3 节登记。

**构建期挂载也遵守同一规则**：所有只读资产挂载统一在 `/cnb/share/*`
（`/cnb/share/wheels`、`/cnb/share/runtimes`），`/cnb` 顶层只保留 CNB 规范路径
（`lifecycle/`、`buildpacks/`、`order.toml`）、`tools/` 与 `share/`。

## 6. 共享 shell 库（已实施）

公共库由 builder 镜像铺在 `/cnb/share/shell/`，buildpack 直接 source：

```sh
CNBX_SHELL_DIR="${CNBX_SHELL_DIR:-/cnb/share/shell}"
. "${CNBX_SHELL_DIR}/shell-base.sh"
```

- 写入者：dockerfile `COPY --from=shell / /cnb/share/shell/`（build context `shell` = `buildpacks/paketo/common`）
- 读取者：所有 buildpack 的 `bin/build`（`cpython`、`pip`、`pip-install`、`poetry-install`、`go-build`、`go-dist`、`node-engine`、`npm-install`）
- `CNBX_SHELL_DIR` 仅用于宿主调试（指向仓库内 `buildpacks/paketo/common`），容器内不需要设置
- `cnb buildpack layout` **不再注入任何 `.sh`**；`buildpack.toml` 的 `shared-libs` 声明已删除

