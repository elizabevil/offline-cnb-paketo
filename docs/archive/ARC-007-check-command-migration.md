# cnb check 命令迁移记录

> 状态：**历史**。当前实现见 [`docs/design/base/DES-005-check-command.md`](../design/base/DES-005-check-command.md)。

## 迁移表

| 现有 | 迁移 |
|---|---|
| `cnb project check` | `cnb check <project>` |
| `cnb buildpack check` | `cnb check --scope buildpack` |
| `cnb buildpack order`（只检查） | `cnb check --scope buildpack` |
| `cnb buildpack order --write` | `cnb generate buildpack-order` |
| `cnb config check` | `cnb check --scope config` |
| `cnb materials validate` | `cnb check --scope materials` |
| `cnb pipeline profile validate` | `cnb check --scope pipeline` |
| `cnb lint` | 删除，代码 lint 交给 `golangci-lint` |

迁移后命令面：

```text
cnb check
cnb generate
cnb materials fetch
cnb materials verify
cnb image
cnb pipeline
```
