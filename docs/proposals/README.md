# 提案（未来）

这里放**尚未实现**的设计、待拍板的决策、演进路线。

- 已完成的提案移入 [`docs/archive/`](../archive)
- 当前实现以 [`docs/design/`](../design) 为准

| 文档 | 状态 |
|---|---|
| [builder-package-split.md](builder-package-split.md) | 方案讨论，未实施 |
| [module-build-dedup.md](module-build-dedup.md) | 提案，暂不改代码 |
| [python-runtime-source.md](python-runtime-source.md) | 提案：Python 运行时来源（镜像/本地/物料） |
| [run-image-and-pind.md](run-image-and-pind.md) | 方案分析：真实 run image 与 RUNTIME_WORKSPACE |
| [runtime-lighter-base.md](runtime-lighter-base.md) | 提案：sidecar base 轻量化（distroless） |
| [runtime-provider-abstraction.md](runtime-provider-abstraction.md) | 提案：uv/fnm 工具可替换 |
| [python-wheel-cache.md](python-wheel-cache.md) | 基础路径已实施；§16 外部对照、§17 目标形态待评审 |
| [cache-target-contract.md](cache-target-contract.md) | 提案：cache target 契约与职责边界 |
| [pip-dest-path-alignment.md](pip-dest-path-alignment.md) | 只记录、暂不实施：`BP_PIP_DEST_PATH` 与 `BKS_WHEELS_DIR` 的关系 |
| [pip-install-layer-fingerprint.md](pip-install-layer-fingerprint.md) | 前置方案：依赖清单指纹，让 pip-install 层恢复 `cache=true` |
| [bksmartpacker-executor-tests.md](bksmartpacker-executor-tests.md) | 提案：bksmartpacker executor 级测试 |
| [bksmartpacker-platform-params.md](bksmartpacker-platform-params.md) | 提案：bksmartpacker 平台参数拆分（不保留旧 `BKS_PLATFORM`） |
| [bksmartpacker-log-highlight.md](bksmartpacker-log-highlight.md) | 提案：bksmartpacker 日志关键字高亮 |
