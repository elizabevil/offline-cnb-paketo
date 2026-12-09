# offline-paketo-bk 使用说明

> 本目录只放**使用**。需求、架构、决策在
> [`docs/design/projects/offline-paketo-bk/`](../../../docs/design/projects/offline-paketo-bk/README.md)。

## 入口

在仓库根执行：

```bash
just --justfile project/offline-paketo-bk/justfile <recipe>
```

调用形态（可调项写在 recipe 名之前，环境变量等价）、参数对照表与
`--list` / `--evaluate` / `--dry-run` 自查方法见
[GUD-012-just-invocation.md](../../../docs/guides/GUD-012-just-invocation.md)。

| 目的 | 命令 | 详细 |
|---|---|---|
| 构建 builder | `just builder` / `just variant=distroless builder` | — |
| 打包应用 | `just src=/path/to/app package` | [USE-001-packaging.md](USE-001-packaging.md) |
| 测试 runtime | `just test-runtime` / `just component=dind runtime_variant=distroless test-runtime` | [README.md](../tests/README.md) |
| 对外交付 | `just deliver` / `just deliver_version=1.0.0 variant=distroless deliver` | [BK 交付包](../../../docs/guides/GUD-004-bk-build-delivery.md) |

## 文档

- [USE-001-packaging.md](USE-001-packaging.md) — 打包协议、环境变量与参数
- [README.md](../tests/README.md) — 测试入口与参数
- [GUD-004-bk-build-delivery.md](../../../docs/guides/GUD-004-bk-build-delivery.md) — 对外交付包
