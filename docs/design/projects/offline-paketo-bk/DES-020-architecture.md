# offline-paketo-bk 架构说明

> 状态：**当前实现**。
> 本文描述 `project/offline-paketo-bk` 的**当前实现**。
> 仓库级架构见 [`DES-001-architecture.md`](../../base/DES-001-architecture.md)，
运行时概念见 [`runtime-concepts.md`](../../runtime/DES-027-concepts.md)，
> 需求与验收见 [`REQ-001-requirements.md`](REQ-001-requirements.md)，
> 与 offline-paketo 的差异见 [`DES-022-delta-from-paketo.md`](DES-022-delta-from-paketo.md)。

## 一、定位

在 `offline-paketo`（纯 CNB 离线构建）之上增加蓝鲸平台契约：
builder 镜像内的入口脚本读取 `bksmartpacker` 注入的环境变量，
一次运行完成 detect → analyze → restore → build → export，导出时 run 镜像为 fake run image，
产物只含应用层，由 bksmartpacker 打包成 `s-mart.tar.gz`。

## 二、目录

```
project/offline-paketo-bk/
├── pipeline.toml                  # 流水线：base / builder 两条 stage
├── justfile                       # build / plan / fetch / verify / smart
├── docker/
│   ├── common/                    # lifecycle-entrypoint.sh / order.toml
│   ├── runtime/                   # 消费说明 + load.sh
│   └── variants/
│       ├── debian/                # base/builder Dockerfile
│       └── distroless/            # distroless builder Dockerfile
├── fixtures/
│   ├── single/                    # BK 结构：app_desc.yaml + logo.png + 源码
│   └── multi/                     # 多模块
├── dist/<platform>/               # s-mart.tar.gz 与 .sha256（不入库）
└── docs/
```

buildpack 组件在仓库级 `buildpacks/paketo/`，通过
`--build-context buildpacks=<repo>/buildpacks/paketo` 提供给 builder 构建。

## 三、执行流程

```mermaid
flowchart TD
    A["pipeline.toml"] -->|"just builder<br/>cnb pipeline run --until builder"| B["镜像 localhost/offline-paketo-bk/builder:&lt;arch&gt;-&lt;variant&gt;-&lt;libc&gt;"]
    C["fixtures/single<br/>app_desc.yaml"] --> D["bksmartpacker --src"]
    B --> D
    D -->|"podman run builder<br/>注入 REQUIRED_BUILDPACKS 等"| E["lifecycle-entrypoint.sh<br/>生成 order → lifecycle 阶段"]
    E -->|"CNBX_EXPORT_MODE=layout<br/>CNBX_LAYER_ARCHIVE=<group>.tar"| F["OCI layout → 层归档"]
    F -->|"复制 + 打包"| G["dist/&lt;platform&gt;/s-mart.tar.gz"]
    G --> H["sha256 校验和"]
```

常用命令：

```bash
just plan                 # 打印 stage 的最终 argv
just builder              # 只构建 builder 镜像
just fetch                # 同步物料
just src=/path/to/app package   # 只打包应用（builder 需已存在）
just package                # 使用默认 fixtures/single 打包
```

## 四、镜像

| stage | Dockerfile | 产物 tag | 内容 |
|---|---|---|---|
| base | `docker/variants/<variant>/base.dockerfile` | `localhost/offline-paketo-bk/base:<arch>-<variant>-<libc>` | debian: apt 源 + ca-certificates；distroless: 上游 distroless + busybox（物料）+ useradd |
| builder | `docker/variants/<variant>/builder.dockerfile` | `localhost/offline-paketo-bk/builder:<arch>-<variant>-<libc>` | lifecycle、cnb、jq/yq/pack、自研 buildpack |

与 offline-paketo 的差异：本项目 tag 前缀为 `offline-paketo-bk`，目录与变体结构保持一致。

base 阶段的网络依赖：

| 变体 | 是否需要网络 | 说明 |
|---|---|---|
| debian | 是 | `apt-get install ca-certificates`（trixie-slim 不带 CA 证书，在线构建需要 HTTPS）|
| distroless | **否** | busybox 来自 bundle 的 `busybox-static` 物料；CA 证书由上游 distroless 自带；无 apt |

## 五、BK 契约

`docker/common/lifecycle-entrypoint.sh` 只是转交控制权：

```sh
exec /cnb/tools/cnb lifecycle run "$@"
```

真正的编排在 Go（`cnb lifecycle run`）：

1. 读平台环境变量（`SOURCE_GET_URL` / `REQUIRED_BUILDPACKS` / `OUTPUT_IMAGE` …）
2. 按 `REQUIRED_BUILDPACKS` 生成 `order.toml`，名称映射到本仓库组件
3. 依次执行 detector / builder / analyzer / exporter
4. `CNB_RUN_IMAGE` 为 fake run image，使导出只含应用层

| 变量 | 含义 |
|---|---|
| `SOURCE_GET_URL` | 源码包地址（`file:///tmp/source.tgz`） |
| `REQUIRED_BUILDPACKS` | 参与构建的组件列表 |
| `OUTPUT_IMAGE` | 导出目标镜像 |
| `CNB_RUN_IMAGE` | 运行镜像（本项目为 fake run image） |
| `CACHE_IMAGE` | 可选缓存镜像 |

## 五·一、为什么还需要 bksmartpacker

`cnb` 能导出 OCI layout、也能把 layout 转 docker-archive，但它只解决**单个模块的镜像**。
`bksmartpacker` 解决的是**蓝鲸交付契约与多模块编排**，两者不重叠：

| 能力 | cnb / lifecycle | bksmartpacker |
|---|---|---|
| 读 `app_desc.yaml`、拆分模块 | ❌ | ✅ |
| 准备每个构建组的源码包（含应用级 Procfile） | ❌ | ✅ |
| 启动 builder 容器、注入 `SOURCE_GET_URL` 等契约 | ❌ | ✅ |
| detect → analyze → restore → build → export | ✅ | 调用方 |
| 收集 `logo.png` / `.Version` 标记 | ❌ | ✅ |
| 打包 `s-mart.tar.gz`（层 tgz + 元数据） | ❌ | ✅ |
| 缓存镜像（`CACHE_IMAGE`）推送/拉取 | ❌ | ✅ |

导出默认走 **OCI layout + 层归档**：容器内 exporter 写 layout，
`cnb` 再把镜像目录打包为 `<group>.tar`（`CNBX_LAYER_ARCHIVE`；v1 兼容模式为 `<module>.tgz`），
bksmartpacker 直接复制该文件进 s-mart。`BKS_IMAGE_EXPORT_MODE=daemon` 时才退回
`image save`（仅真 dockerd 适用）。

其中**不可替代**的是：

1. **s-mart 结构**（v2，默认）：`app_desc.yaml`、`.Version = cnb-image-layers`、`logo.png`、
   `artifact.json`、各构建组 `<group>.tar`（docker-save 格式）——由 BK 平台约定，`cnb` 不实现。
   > 兼容形态 **v1**（`--packaging-version v1`）每模块一个 `<module>.tgz`。
   > 详见 [ARC-022-v2-migration-scope.md](../../../archive/ARC-022-v2-migration-scope.md)。
2. **多模块编排**：一个 `app_desc.yaml` 可能有 web/worker 多个模块，每个模块各自构建并导出。
3. **缓存镜像**：跨构建复用 `/layers/cache` 的载体是镜像，需要工具负责 push/pull。

`cnb` 在其中的位置是"容器内的构建器"：builder 镜像里的 `cnb lifecycle run`
负责跑四阶段并把镜像交给 exporter；外层调度仍由 bksmartpacker 完成。

## 六、物料与运行时

- 物料来自仓库根 `assets.toml` / `assets.lock.toml`，`cnb materials fetch` 落到 `bundle/`
- 首次构建需要网络（Go SDK、Node、Python 由各自 buildpack 下载）；有 `/layers/cache` 后离线
- 可选挂载运行时（不打包进镜像）：

```bash
CNBX_RUNTIMES=/opt/cnb-runtimes just package
BKS_CACHE_HOST_DIR=.cache/project/offline-paketo-bk/cache just package
```

## 七、已知限制

| 限制 | 说明 |
|---|---|
| 首次构建联网 | 组件按"挂载运行时 → `/layers/cache` → 镜像源"取用，缓存为空时需要网络 |
| 单架构 | 镜像与产物按 `<arch>` 区分，跨架构分别构建 |
| 依赖 bksmartpacker | 打包与 `s-mart` 结构由外部工具决定，本仓库不实现 |
| 产物不入库 | `dist/` 为构建输出 |

## 八、历史

变更记录见 [`ARC-013-offline-paketo-bk-history.md`](../../../archive/ARC-013-offline-paketo-bk-history.md)，
pack 时代的流程见 [`ARC-003-bk-build-logic.md`](../../../archive/ARC-003-bk-build-logic.md)。


## 九、运行时

本项目可选使用 managed pind/dind sidecar，其概念、拓扑、导出模式与非 root 方案统一见
[`../../runtime/`](../../runtime/README.md)；测试矩阵见 [`../../../guides/runtime-tests/`](../../../guides/runtime-tests/README.md)。

本节不重复运行时细节。
