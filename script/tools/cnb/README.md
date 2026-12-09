# cnb — 基座工具

自研的基座工具：物料、pipeline、buildpack、check、image、lifecycle 的统一入口。

## 功能

- 物料管理：`materials`（声明、锁定、下载、校验）
- 流水线：`pipeline`（plan / run / variables）
- buildpack：`layout` / `args`
- 静态检查：`check`
- 镜像与容器：`image`（build / load / save / convert / manifest / push / run）
- 构建变量：`config`
- CNB lifecycle：`lifecycle run`
- buildpack SBOM：`sbom`

命令参考见 [`GUD-003-cnb.md`](../../../docs/guides/binaries/GUD-003-cnb.md)。

## 目录与代码分层

```text
script/tools/cnb/
├── cmd/cnb/            # main，只做装配
├── internal/cli/       # cobra 子命令（每个域一个文件）
├── internal/spec/*     # TOML 协议解析（唯一允许解析 TOML 的层）
├── internal/check/     # 静态检查
├── internal/container/ # podman/docker 抽象
├── internal/materials/ # 下载/解包/marker
├── internal/pipeline/  # 计划与执行
└── internal/plan/      # 占位符展开
```

依赖方向：`cli → 领域 → spec`；`spec` 不依赖任何业务包。

设计见 [`docs/design/`](../../../docs/design/README.md)。
