# pip 依赖目录对齐：BP_PIP_DEST_PATH 与 BKS_WHEELS_DIR

> 状态：**只记录，暂不实施**（2026-12-08 决策）。
> 相关代码：`buildpacks/paketo/common/python-sources.sh`（`resolve_find_links`）、
> `buildpacks/paketo/pip-install/bin/{detect,build}`、`buildpacks/paketo/poetry-install/bin/build`。

## 1. 背景

目标是**尽量与官方 paketo 协议一致**。官方 `pip-install` 有一个我们尚未实现的变量
`BP_PIP_DEST_PATH`，它与我们自有的 `BKS_WHEELS_DIR` 在"提供离线依赖"这件事上高度重叠，
需要明确二者关系，避免出现两套语义。

## 2. 官方语义（来自 paketo-buildpacks/pip-install 的 install_process.go）

```go
vendorDir := filepath.Join(workingDir, "vendor")          // 默认 ./vendor
if dest, ok := os.LookupEnv("BP_PIP_DEST_PATH"); ok {
    vendorDir = filepath.Join(workingDir, dest)           // 相对应用目录
}
if exists(vendorDir) { args = offlineArgs(requirements) } // 存在 → 自动 --no-index
else                 { args = onlineArgs(cache, reqs) }
```

要点：

- 目录在**应用仓库内**（默认 `./vendor`），随应用代码分发
- **目录存在即切换离线模式**（自动加 `--no-index`），不需要额外开关
- 与 `BP_PIP_FIND_LINKS` / `PIP_FIND_LINKS` **叠加**进同一组 find-links，无优先级差异

## 3. 我们当前的实现

| 维度 | `BP_PIP_DEST_PATH`（官方，未实现） | `BKS_WHEELS_DIR`（已实现） |
|---|---|---|
| 目录位置 | 应用仓库内 | 平台侧宿主目录，只读挂载到 `/cnb/share/wheels` |
| 维护方 | 应用开发方 | 平台 / 流水线 |
| 触发离线 | 目录存在即自动 `--no-index` | 仅追加 find-links；离线需显式 `UV_NO_INDEX=1` |
| find-links 来源 | vendor 目录 + 官方变量 | `/cnb/share/wheels` + `ensurepip/_bundled` + `/cnb/share/python/backends/*` |
| 多目录 | 单一路径（可用多个 requirements 文件） | 平台唯一目录 |

另外我们有一条**自造行为**：应用内出现 `app/pkgs/` 时报错拦截
（`✗ 已移除 app/pkgs 自动探测`）。官方没有 `pkgs` 这个名字，按官方文档来的人会遇到困惑。

## 4. 待讨论的三个问题

1. **是否实现 `BP_PIP_DEST_PATH`**，默认 `./vendor`？
2. **是否照抄"目录存在即自动 `--no-index`"**？
   - 照抄：与官方一致，但会引入隐式行为——应用里恰好有 `vendor/` 目录就静默变离线
   - 不照抄：只把目录当 find-links，离线仍由 `UV_NO_INDEX` 显式控制（与我们现有习惯一致）
3. **`app/pkgs` 报错分支怎么处理**：删除 / 保留但降级为告警 / 改成提示改用 `BP_PIP_DEST_PATH`？

## 5. 候选方案

### 方案 A：严格对齐官方

- 支持 `BP_PIP_DEST_PATH`（默认 `vendor`，相对应用目录，也接受绝对路径）
- 目录存在 → 追加 find-links **并自动 `--no-index`**，日志打印「因 vendor 目录存在切换离线」
- `BKS_WHEELS_DIR` 保留为平台注入，与 vendor 目录叠加
- 删除 `app/pkgs` 报错分支

风险：隐式离线；需要在文档和日志里写清触发条件。

### 方案 B：只对齐目录语义，不引入隐式离线

- 支持 `BP_PIP_DEST_PATH` 作为 find-links 来源（默认 `vendor`）
- 离线仍只由 `UV_NO_INDEX=1` 控制
- `BKS_WHEELS_DIR` 叠加
- 删除 `app/pkgs` 报错分支

风险：与官方行为不完全一致（官方会因 vendor 存在而离线），需要在文档标注该差异。

## 6. 影响面与验证方式

- 受影响组件：`pip-install`、`poetry-install`（共用 `resolve_find_links`）
- 不改动：`pip` 组件（wheelhouse 是另一条链路）
- 验证：新增一个带 `vendor/` 目录的夹具（或复用现有夹具加目录），
  分别验证「有 vendor」与「无 vendor」两条路径；离线矩阵必须保持
  `PASS=62 FAIL=0 SKIP=0`
- 若选方案 A，需同时验证「vendor 存在但缺包」时的报错是否可读

## 7. 相关未决（同一批讨论）

- **3.12+ 的 setuptools 来源**：解释器 `ensurepip/_bundled` 自 3.12 起只有 pip；
  离线 sdist 需要 setuptools，当前只能靠 3.11。可选：物料化 `setuptools` 进
  `/cnb/share/python/backends/`，或把默认版本降到 3.11 并在文档标注 3.12+ 不支持离线 sdist
- `pip-install` 层 `cache` 取值：官方 `true`，我们当前 `false`（防跨应用依赖污染）

## 8. 已定结论（2026-12-08）

**真实项目的包根 `pkgs/` 不实现自动探测**，由运维显式传入：

```bash
BKS_WHEELS_DIR=<包根>/pkgs ./bin/bksmartpacker-linux-amd64 --src <包根>
```

理由：`pkgs/` 在 `sourceDir` 之外，平台若自动识别就变成"猜路径"；显式传入保持可控，
且与现有 `/cnb/share/wheels` 机制完全一致。

仍未定：应用内 `vendor/`（官方 `BP_PIP_DEST_PATH`）是否支持、默认目录名、是否自动 `--no-index`。

## 9. 决策（2026-12-08）

**只记录，暂不考虑实施。** 应用内 `vendor/`（官方 `BP_PIP_DEST_PATH`）不在近期范围内；
真实项目的包根 `pkgs/` 已按 §8 用显式 `BKS_WHEELS_DIR` 解决。

若将来要支持，仍需先定 §4 的三个问题（目录名 / 补充还是唯一 / 是否自动 `--no-index`）。
