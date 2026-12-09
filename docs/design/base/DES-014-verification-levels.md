# 验收分层（L1–L6）

> 状态：**当前实现**。
> 操作步骤见 [`docs/guides/GUD-011-verify.md`](../../guides/GUD-011-verify.md)。

把「改完能否放心」拆成六层，由浅到深：

| 层 | 验什么 | 命令 | 失败意味着 |
|---|---|---|---|
| L1 结构 | lock 合法、脚手架可生成、脚本语法、Go 代码质量 | `just check` | 配置或代码本身有问题，别往下走 |
| L2 物料 | 归档哈希、解压标记、产物齐全 | `just verify` | 物料损坏/未解压/被手工改过 |
| L3 工具行为 | `cnb` 命令契约与退出码 | verify §3 | 输出格式变了，会悄悄打断依赖它的脚本 |
| L4 镜像格式 | layout / tar 往返一致 | `go test ./internal/spec/imagefmt/` | 格式转换漂移，改 imagefmt 时必跑 |
| L5 集成 | shell ↔ Go 的 marker 契约 | verify §5 | 自愈链路断了 |
| L6 构建级 | **应用能否真的构建出来**：Python 离线构建 | verify §6 | 构建链路断了（离线依赖供给、buildpack、缓存） |

L1–L5 验的是"零件是否正确"；L6 验的是"整条链是否走得通"。

## 分层原则

```text
L1 配置/代码质量（不依赖产物）
L2 物料完整性（依赖 bundle）
L3 cnb 命令契约（依赖工具）
L4 镜像格式往返（依赖 Go 测试）
L5 shell/Go 集成（依赖 bundle 与 marker）
L6 构建级验收（依赖 builder 镜像、podman、网络）
```

前两层是基座健康门槛；L3–L5 针对容易漂移的契约与格式；
L6 面向"改完能不能真的把应用构建出来"，是最接近交付的一层，故需 builder 镜像与容器运行时。

L6 只覆盖 BK 项目的 Python 场景，其余语言暂未纳入。

## 与 guides/GUD-011-verify.md 的关系

`guides/GUD-011-verify.md` 按 L1–L6 给出**具体命令、期望输出、失败含义**；本文件只承载分层模型本身。
