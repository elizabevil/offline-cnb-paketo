# offline-paketo-bk 使用说明

> 本目录只放**使用**。需求、架构、决策在
> [`docs/design/projects/offline-paketo-bk/`](../../../docs/design/projects/offline-paketo-bk/README.md)。

## 入口

在仓库根执行：

```bash
just --justfile project/offline-paketo-bk/justfile <recipe>
```

| 目的 | 命令 | 详细 |
|---|---|---|
| 构建 builder | `just builder [debian\|distroless]` | — |
| 打包应用 | `just package /path/to/app` | [packaging.md](packaging.md) |
| 测试 runtime | `just test-runtime <component> <runtime_variant> <builder_variant> <export>` | [tests/README.md](../tests/README.md) |
| 对外交付 | `just deliver <version> <variant>` | [BK 交付包](../../../docs/guides/bk-build-delivery.md) |

## 文档

- [packaging.md](packaging.md) — 打包协议、环境变量与参数
- [../tests/README.md](../tests/README.md) — 测试入口与参数
- [../../../docs/guides/bk-build-delivery.md](../../../docs/guides/bk-build-delivery.md) — 对外交付包
