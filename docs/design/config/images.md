# images.toml

> 状态：**当前实现**。
> 文件：`project/<name>/docker/variants/<variant>/images.toml`。

## 是什么

每个变体的一份**镜像清单/契约**，声明该变体有哪些镜像、对应哪个组件、如何得到或消费。

## 字段

```toml
schema = 2

[[image]]
id         = "runtime-pind-debian"   # 镜像唯一标识（目录/文档用）
component  = "runtime/pind"          # 组件：base / builder / runtime/pind / runtime/dind
default    = true                    # 是否为该组件的默认变体
mode       = "produce"               # produce（本变体构建）| consume（消费生产者产物）
dockerfile = "runtime-pind.dockerfile"  # 仅 produce：构建入口
artifact   = "runtime-pind-debian.tar"  # 仅 consume：离线产物
tests      = ["tests/images/runtime-pind-debian.sh"]  # 校验脚本
```

## 语义

| 字段 | 含义 |
|---|---|
| `id` | 镜像唯一标识，用于目录与文档，不决定镜像 tag |
| `component` | 属于哪个组件 |
| `default` | 该组件默认选哪个变体 |
| `mode` | `produce` 本变体构建；`consume` 使用生产者的离线产物 |
| `dockerfile` | produce 时的构建入口（相对 variants 目录） |
| `artifact` | consume 时的离线 `.tar` 产物名 |
| `tests` | 该镜像的校验脚本 |

## 功能范围

- 管「镜像清单与 produce/consume 契约」
- 供 `cnb check --scope images` 校验、`load.sh` / `cnb image load` 消费

不负责：

- 生成镜像 tag（tag = registry + 项目 + 组件 + arch + variant）
- 执行构建
