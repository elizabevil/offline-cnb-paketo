# 架构与执行流程

> 状态：**当前实现**。

本文是**当前实现**的架构总览与两条案例，不描述历史方案。执行细节见 [DES-012-pipeline.md](DES-012-pipeline.md)，数据流与失败归属见 [DES-021-build-chain.md](../projects/offline-paketo-bk/DES-021-build-chain.md)。

运行时概念（layout/daemon、outer/inner、pind/dind、singleton）见 [DES-027-concepts.md](../runtime/DES-027-concepts.md)。

## 0. 一页总览

```mermaid
flowchart LR
    CFG["配置<br/>pipeline.toml"] --> CNB["cnb 工具<br/>plan / run / materials"]
    ASSET["物料<br/>assets.toml → bundle/"] --> CNB
    CNB --> OUTER["Outer runtime<br/>podman / docker"]
    OUTER --> BUILDER["builder 容器<br/>lifecycle + buildpacks"]
    OUTER --> SIDECAR["sidecar（可选）<br/>pind / dind"]
    BUILDER --socket--> SIDECAR
    BUILDER --> INNER["Inner runtime"]
    INNER --> PROD["产物<br/>builder 镜像 或 s-mart.tar.gz"]
```

运行时拓扑：

| 模式 | outer | inner | sidecar |
|---|---|---|---|
| host | 宿主机 | 宿主机 | 无 |
| pind | 宿主机 | sidecar Podman | 有 |
| dind | 宿主机 | sidecar Dockerd | 有 |

非 root 方案选择见 [DES-028-rootless-recommendation.md](../runtime/DES-028-rootless-recommendation.md)。

## 1. 分层

```
┌─────────────────────────────────────────────────────────────┐
│ 配置层  project/<name>/pipeline.toml                         │
│         stages（argv 列表）+ spec.checks + [spec.project]     │
├─────────────────────────────────────────────────────────────┤
│ 物料层  project/assets.toml → project/assets.lock.toml → bundle/<platform>/   │
│         cnb materials lock / sync / verify                    │
├─────────────────────────────────────────────────────────────┤
│ 工具层  cnb（Go）                                             │
│         pipeline plan/run · materials fetch/verify · image · check · generate│
├─────────────────────────────────────────────────────────────┤
│ 运行时  podman / docker                                       │
│         lifecycle（detector/builder/analyzer/exporter）       │
└─────────────────────────────────────────────────────────────┘
```

| 层 | 事实来源 | 谁维护 |
|---|---|---|
| 配置 | `project/*/pipeline.toml` | 人（项目根的基准） |
| 物料 | `project/assets.toml`（版本/URL）+ `project/assets.lock.toml`（哈希） | 人写声明，工具算哈希（物料根的基准） |
| 工具 | `script/tools/cnb` | 代码 + `just tools` |
| 运行时 | 容器 CLI + builder 镜像内的 lifecycle | 镜像构建时固定 |

`cnb` 不解析容器命令行语义：它只做占位符展开与顺序执行，**stage 的 argv 原样交给 execve**。

路径链条（详见 [DES-012-pipeline.md](DES-012-pipeline.md#1-路径链条project--assets--bundle)）：
`pipeline.toml` --(`assets`)--> `assets.toml` --(`[bundle].path`)--> `bundle/`。

### 1.1 平台与架构

三个概念：

| 概念 | 是什么 | 权威来源 | 谁用 |
|---|---|---|---|
| **壳架构** | builder 镜像架构，即容器实际 CPU | `image inspect` 的 `Platform` | 固定容器平台、缓存 target、告警比较 |
| **产物架构** | 编译产物的架构 | 构建命令（`GOARCH` / wheel 平台 / npm arch） | buildpack 不推导，只回显 |
| **目标平台** | 本次构建声明的目标平台 | `--platform` → `CNB_TARGET_OS/ARCH` | lifecycle |

- 壳架构决定工具链（SDK / 解释器 / 运行时）与缓存 target：工具链要在壳里跑，必须同架构。
- 产物架构由构建命令决定；与壳架构不同属交叉编译，合法。
- 目标平台只是声明，不决定缓存 target；与壳架构不一致时只告警。

平台命名有三套（`amd64` / `x86_64` / `linux-amd64` 等），不要试图统一，见 [DES-007 §5](DES-007-constraints.md#五平台命名请接受三套命名不要试图统一)。

数据流：

```text
builder 镜像
 ├ arch ───────────────► bksmartpacker: e.builderPlatform
 │                        ├ 容器运行平台 --platform
 │                        ├ 缓存 target <arch>
 │                        └ 与 --platform 比 arch：不同 → 告警（交叉编译合法）
 ├ BP_BUILDER_LIBC ─────► 缓存 target <libc>
 └ arch + libc ─────────► CNBX_CACHE_TARGET（platform env）
                            └ buildpack cache_target()

--platform
 ├ 有效时注入 CNB_TARGET_OS / CNB_TARGET_ARCH（lifecycle 读）
 └ fake run image 的 tag 与 import 平台
```

变量：

| 变量 | 写 | 读 |
|---|---|---|
| `CNB_TARGET_OS` / `CNB_TARGET_ARCH` | bksmartpacker（`--platform`） | lifecycle |
| `BP_BUILDER_LIBC` | builder 镜像 ENV | buildpack（`_detect_libc`） |
| `CNBX_CACHE_TARGET` | bksmartpacker（builder 镜像推导） | buildpack（`cache_target`） |
| `CNBX_SHELL_DIR` / `CNBX_TOOL` / `CNBX_RUNTIME_DIR` | 镜像 ENV / just | buildpack |
| `GOOS` / `GOARCH` / `CGO_ENABLED` | 构建命令 | go-build 只回显 |

缓存 target `linux-<arch>-<libc>` 只有一份：`<arch>` 取自 builder 镜像架构，
`<libc>` 取自镜像 ENV `BP_BUILDER_LIBC`；未下发时 buildpack 本地兜底计算。
变量全量登记见 [DES-009](DES-009-env-vars.md)。

已知缺口：未传 `--platform` 时，回退不一致 —— buildpack 用容器 `uname -m`、
fake runner 用运行时默认、`CNB_TARGET_*` 不注入。
待统一为「目标平台 = `--platform` 或壳架构」。

> `artifact.json` 的 `runtime.architecture` 是蓝鲸平台部署配置（`--architecture`
> 写入），不参与上述架构链。

## 2. 案例 A：offline-paketo（纯离线 builder）

目标：产出一个可离线使用的 CNB builder 镜像。

```mermaid
flowchart TD
    A["project/assets.toml<br/>声明 lifecycle/fnm/uv/cnb/procfile 版本"] -->|"cnb materials lock"| B["project/assets.lock.toml<br/>写入 url/size/sha256"]
    B -->|"just fetch 或 cnb materials fetch"| C["bundle/&lt;platform&gt;/<br/>archives + binaries"]
    C -->|"cnb pipeline plan<br/>展开占位符 → argv"| D["计划：base → builder 两条 podman build"]
    D -->|"cnb pipeline run"| E["podman build base.dockerfile<br/>--build-arg BASE_IMAGE=${spec.project.base}"]
    E --> F["镜像 localhost/offline-paketo/base:&lt;arch&gt;-&lt;variant&gt;"]
    F -->|"podman build builder.dockerfile<br/>--build-context bundle/buildpacks"| G["镜像 localhost/offline-paketo/builder:&lt;arch&gt;-&lt;variant&gt;-&lt;libc&gt;<br/>含 lifecycle + 自建 buildpacks"]
    G -->|"test/e2e/lifecycle.sh"| H["detector → builder → analyzer → exporter<br/>产出应用镜像 offline-test-&lt;case&gt;"]
```

| 步骤 a → b | 工具 | 用了什么功能 | 效果 |
|---|---|---|---|
| project/assets.toml → project/assets.lock.toml | `cnb materials lock` | 下载归档并计算 sha256/size，回填 lock | 版本可复现，哈希入库 |
| lock → bundle/ | `cnb materials fetch`（`just fetch`） | 按 lock 下载、解包、写 marker（三态幂等，见 [DES-007-constraints.md](DES-007-constraints.md)） | 离线物料落盘 |
| bundle + 配置 → 计划 | `cnb pipeline plan` | 占位符展开（`${spec.project.base}` 等）、路径绝对化 | 打印最终 argv，可审阅 |
| 计划 → 镜像 | `cnb pipeline run` | 按 stages 顺序执行 argv | 产出 base 与 builder 镜像 |
| builder → 应用镜像 | `test/e2e/lifecycle.sh` | 在容器内跑四阶段 | 验证 builder 可离线构建应用 |

## 3. 案例 B：offline-paketo-bk（蓝鲸 SmartPackage）

目标：产出蓝鲸侧的 `s-mart.tar.gz`（只含应用层）。

```mermaid
flowchart TD
    A["project/offline-paketo-bk/pipeline.toml"] -->|"just builder<br/>cnb pipeline run --until builder"| B["镜像 localhost/offline-paketo-bk/builder:&lt;arch&gt;-&lt;variant&gt;-&lt;libc&gt;"]
    C["fixtures/single<br/>app_desc.yaml + logo.png + 源码"] --> D["bksmartpacker --src"]
    B --> D
    D -->|"podman run builder<br/>REQUIRED_BUILDPACKS → order.toml"| E["detector → builder → analyzer → exporter<br/>CNB_RUN_IMAGE=fake run image"]
    E --> F["镜像层（仅应用层，无基础 OS）"]
    F -->|"image save + 打包"| G["dist/&lt;platform&gt;/s-mart.tar.gz"]
    G -->|"sha256sum"| H["s-mart.tar.gz.sha256"]
```

| 步骤 a → b | 工具 | 用了什么功能 | 效果 |
|---|---|---|---|
| 配置 → builder 镜像 | `cnb pipeline run --until builder` | 只执行到 builder stage | 复用同一套 plan，跳过打包 |
| builder + 夹具 → 容器构建 | `bksmartpacker --src` | 读 `app_desc.yaml`、生成 order、注入 `REQUIRED_BUILDPACKS` | 一次运行完成四阶段 |
| 构建结果 → 层归档 | bksmartpacker 内部 `image save` | 导出镜像层，run image 为 fake runner | 产物只含应用层 |
| 层归档 → s-mart | bksmartpacker 打包 | 生成 `.Version` + 层 tar | 蓝鲸可直接消费 |
| s-mart → 校验和 | `sha256sum`（just 里） | 记录哈希 | 发布时可校验 |

## 4. 两条案例的差异

| 维度 | offline-paketo | offline-paketo-bk |
|---|---|---|
| 产物 | builder 镜像 | `s-mart.tar.gz`（层） |
| 构建入口 | `just builder` | `just package` |
| 运行镜像 | `debian:trixie-slim` | `scratch`（只导出层） |
| buildpacks 来源 | `--build-context buildpacks`（builder.dockerfile 有 10 条 COPY） | 同左，另加 BK 契约 |
| 应用侧契约 | CNB 标准 | `app_desc.yaml` + `REQUIRED_BUILDPACKS` |
| 校验 | `cnb check --scope pipeline` + e2e 四阶段 | `bksmartpacker --inspect` + sha256 |

## 5. 命令与效果

完整命令列表与执行语义见 [DES-012-pipeline.md](DES-012-pipeline.md#5-常用命令)，本文不再重复。

## 6. 边界

| 不做 | 原因 |
|---|---|
| 解析容器命令行 | argv 就是事实，解析会漂移 |
| 为检查给 stage 加类型 | 会破坏"列表顺序即执行" |
| 维护脚手架/生成器 | 已删除 `cnb init`，避免与真实项目漂移 |
