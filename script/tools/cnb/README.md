# cnb — 基座小工具

单模块、单二进制、cobra 子命令式。

- 完整命令参考：[`docs/guides/cnb-cli.md`](../../../docs/guides/cnb-cli.md)
- 设计：[`docs/design/`](../../../docs/design/README.md)

产物：`script/bin/cnb-<os>-<arch>`，静态链接、CGO 关闭，由 `just tools` 生成，不入库。

## 目录约定

```text
script/tools/cnb/
├── cmd/cnb/            # main，只做装配
├── internal/cli/       # cobra 子命令（每个域一个文件）
├── internal/spec/*     # TOML 协议解析（唯一允许解析 TOML 的层）
├── internal/check/     # 静态检查
├── internal/container/ # podman/docker 抽象
└── internal/...        # 领域包
```

## 新增子命令

1. 在 `internal/cli` 新建 `cmd_<domain>.go`，定义 cobra 命令。
2. 若涉及 TOML，解析器放 `internal/spec/*`，校验放对应领域包。
3. 在 `cmd_root.go` 的 `root.AddCommand` 注册。
4. 走 `just check`（gofmt / vet / test / golangci-lint）。
