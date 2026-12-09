# 功能边界

> 状态：**当前实现**。
> 本文只回答「谁负责什么」；实现细节与约束见相关文档，不在这里重复。
> 职责表按**生命周期**排序：声明 → 编排 → 执行 → 打包 → 项目角色 → 产物/验证。

## 职责表

| 阶段 | 主体 | 负责 | 不负责 | 关键任务 |
|---|---|---|---|---|
| 声明 | `assets.toml` / `assets.lock.toml` | 物料版本、URL、哈希 | 构建参数、镜像 tag | 物料来源唯一事实 |
| 声明 | `build-vars.toml` | 构建期环境变量注册与校验依据 | 注入、物料、流水线 | `cnb config` / `cnb check --scope config` |
| 声明 | `variables.toml` | buildpack 变量登记（default/defined_in） | 全构建期契约 | 文档与校验依据 |
| 声明 | `images.toml` | 每变体镜像清单（component/mode/dockerfile/artifact/tests） | 构建命令、镜像 tag 生成 | `cnb check --scope images` |
| 声明 | `order.toml` | buildpack 检测顺序 | 组件实现 | `cnb generate buildpack-order` |
| 声明 | `buildpack.toml` | 单个 buildpack 元数据与依赖 | 构建顺序 | `cnb buildpack layout` |
| 声明 | `pipeline.toml` | 唯一构建顺序、stage 选择 | 元数据描述、运行时实现 | 单镜像构建（`--from/--until`） |
| 编排 | `justfile` | 用户入口、参数默认值、转发 | 构建逻辑、运行时分支、镜像操作 | — |
| 编排 | `script/*.sh` | 薄 shim、CI 入口 | 复杂运行时分支 | CI 门禁 |
| 编排 | `cnb` | 编排、运行时抽象、配置解析、契约校验 | 部署、s-mart 打包、业务构建 | `cnb image build`、`cnb check`、`cnb materials` |
| 执行 | `Dockerfile` | 单镜像构建 | 版本选择、registry、构建顺序 | — |
| 执行 | `podman` / `docker` | 容器与镜像执行 | 配置、编排、契约 | outer/inner 运行时 |
| 执行 | lifecycle 二进制 | detect/build/analyze/export | 编排、物料、打包 | builder 内执行 |
| 执行 | `buildpacks/` | buildpack 资源 | builder 组装 | 仓库级资产 |
| 打包 | `bksmartpacker` | 读 `app_desc.yaml`、拆模块、注入构建环境、打包 `s-mart` | 构建 builder、生产 runtime | `just package` 的底层 |
| 项目角色 | `offline-paketo` | 通用构建、runtime 生产、契约定义 | BK 打包、BK 专属工具 | producer |
| 项目角色 | `offline-paketo-bk` | BK 定制、runtime 消费、s-mart 打包 | runtime 生产 | consumer |
| 产物/验证 | `bundle/` | 下载解压后的本地产物 | 入库 | 由 `cnb materials fetch` 重建 |
| 产物/验证 | `tests/` | 验证 | 生产逻辑 | — |

## 相关文档

边界背后的实现与约束，分别见：

- [DES-001-architecture.md](DES-001-architecture.md) — 两条案例与数据流
- [DES-007-constraints.md](DES-007-constraints.md) — 三态幂等、路径链条、平台命名、关键约定
- [DES-008-container-runtime.md](DES-008-container-runtime.md) — podman/docker 运行时抽象
- [config/](../config/README.md) — 各配置文件含义与功能范围
- [CFG-002-build-vars.md](../config/CFG-002-build-vars.md) — 构建变量注册表

## 判断规则

新增功能前先问：

1. 这是“描述”还是“执行”？
2. 是否需要新的跨层入口？
3. 是否已有层可以承担？
4. 是否会让两个层同时负责同一件事？
