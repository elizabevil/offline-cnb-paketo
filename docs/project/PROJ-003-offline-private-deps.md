# 离线私库依赖约束

> 项目级约束，可随时修改。完整处理流程见
> [GUD-010-private-python-deps](../guides/troubleshooting/GUD-010-private-python-deps.md)。

## 约束

1. **私库包必须随依赖目录提供**：公网索引没有的包（如 `cw-cornerstone`），
   要么进夹具的 wheel 池（`fixtures/py-wheels/`），要么由运维通过
   `BKS_WHEELS_DIR` 显式提供
2. **真实项目的包根 `pkgs/` 显式传入**：
   `BKS_WHEELS_DIR=<包根>/pkgs`，平台不自动识别（见
   [GUD-002-bksmartpacker](../guides/binaries/GUD-002-bksmartpacker.md)「私有 wheel 目录」）
3. **真离线要显式开关**：`just package` 不强制离线；用
   `just package-offline <包根> <包根>/pkgs`（内部固定 `UV_NO_INDEX=1` + 断网）

## 判据

| 现象 | 含义 |
|---|---|
| `Because <pkg> was not found in the provided package locations` | 依赖目录里确实没有该包；补 wheel 或改依赖 |
| 日志有 `index: https://...` 但没 `no-index: true` | 当前构建**不是**离线构建 |
| `find-links:` 不含预期的 wheel 目录 | 挂载未生效，检查 `BKS_WHEELS_DIR` |
