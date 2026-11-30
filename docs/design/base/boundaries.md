# 功能边界

> 目的：先确定“谁负责什么”，再决定实现和任务拆分。
> 跨层新增入口必须先更新本文档。

## 1. 分层职责

| 层 | 只负责 | 不负责 |
|---|---|---|
| `justfile` | 用户入口、参数默认值、转发 | 构建逻辑、运行时分支、镜像操作 |
| `cnb` | 编排、运行时抽象、配置解析、契约校验 | 部署、s-mart 打包、业务构建 |
| `pipeline.toml` | 唯一构建执行顺序、stage 选择 | 元数据描述、运行时实现 |
| `images.toml` | 镜像组件/变体目录 | 构建命令、参数、执行 |
| `Dockerfile` | 单镜像构建 | 版本选择、registry、构建顺序 |
| `assets.toml/lock` | 物料版本与哈希 | 构建参数、镜像 tag |
| `buildpacks/` | buildpack 资源 | builder 组装 |
| `offline-paketo` | 通用构建、runtime 生产、契约定义 | BK 打包、BK 专属工具 |
| `offline-paketo-bk` | BK 定制、runtime 消费、s-mart 打包 | runtime 生产 |
| `tests/` | 验证 | 生产逻辑 |
| `scripts/sh` | 薄 shim、CI 入口 | 复杂运行时分支 |

## 2. 数据流

```text
assets.toml / lock
  → cnb 解析
  → pipeline stage
  → Dockerfile
  → image
```

```text
offline-paketo
  → runtime artifact
  → offline-paketo-bk load
  → offline-paketo-bk s-mart
```

## 3. 明确禁止

- `images.toml` 里写构建命令
- `justfile` 里写第二套构建逻辑
- shell 里判断 podman/docker
- BK 生产 runtime
- `cnb` 负责部署或 s-mart 打包
- `project check` 要求 stage/asset 完全对称
- `just image` 成为第二构建入口

## 4. 任务归属

| 任务 | 归属 |
|---|---|
| `cnb image build` | `cnb/container` |
| 单镜像构建 | `pipeline --from/--until` |
| artifact 校验 | `cnb project check` |
| runtime 生产 | `offline-paketo pipeline` |
| runtime 消费 | `offline-paketo-bk pipeline` |
| SOPS 打包 | BK 测试/打包流程 |
| arm64 | pipeline platform |
| `just image` | 取消 |

## 5. 判断规则

新增功能前先问：

1. 这是“描述”还是“执行”？
2. 是否需要新的跨层入口？
3. 是否已有层可以承担？
4. 是否会让两个层同时负责同一件事？

结论：

```text
just 只转发
cnb 做抽象与校验
pipeline 做执行
images.toml 只描述
Dockerfile 只构建
offline 生产
BK 消费
```
