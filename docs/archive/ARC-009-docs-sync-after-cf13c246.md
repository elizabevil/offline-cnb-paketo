# cf13c246 之后的文档同步分析

> 状态：**历史 / 已实施**。本文保留为 cf13c246 之后的文档同步记录。

## 1. 分析范围

以 `cf13c246` 为基线，对比当前 HEAD：

```text
cf13c246 docs: 处理历史文档与索引，清理失效命令与 CI 配置
  ↓
当前 HEAD
```

重点检查四类变化：

```text
包名与目录
环境变量
日志与检查命令
镜像 tag / 缓存布局
```

## 2. 代码事实

### 2.1 包结构

```text
pkg/types  → pkg/model
pkg/utils  → pkg/fsutil + pkg/archive
logo 探测  → pkg/appdesc
pkg/container/env.go → pkg/env/keys.go
```

### 2.2 日志

```text
cnb internal/render → internal/log
```

提供：

```text
log.Default / log.SetDefault / log.Info / log.Warn / log.Error
```

生命周期不再通过 `Config.Log` 或函数参数透传 logger。

### 2.3 环境变量

```text
BKS_RUNTIME                → BKS_RUNTIME_MODE
BKS_EXPORT_MODE            → BKS_IMAGE_EXPORT_MODE
BKS_DOCKER_SOCK            → BKS_DOCKER_HOST_SOCK
BKS_RUN_IMAGE_ARCHIVE_FILE → BKS_RUN_IMAGE_ARCHIVE_HOST_FILE
BKS_RUNTIME_WORKSPACE      → BKS_WORKSPACE_HOST_DIR
BKS_RUNTIMES               → BKS_RUNTIME_HOST_DIR
BKS_RUNTIME_ROOT           → BKS_RUNTIME_CONTAINER_ROOT
MATERIALS_MIRROR           → CNB_MATERIALS_MIRROR
```

所有 key 统一到 `pkg/env` / `cnb/internal/env`，并增加 `Key` 类型别名。

### 2.4 检查命令

```text
bksmartpacker --inspect 固定 JSON 缩进输出
--inspect-format 已删除
```

### 2.5 镜像与缓存

```text
builder tag: <arch>-<variant>-<libc>
缓存目录: shared/ + targets/<target>/
```

## 3. 文档分级

按 `docs/ai/AI-002-doc-standard.md`：

| 类型 | 处理原则 |
|---|---|
| `design/` | 必须与当前代码一致，直接更新 |
| `guides/` | 只保留当前可执行命令，删除失效参数 |
| 工具 README / ARCHITECTURE | 更新包结构、调用链、命令 |
| `proposals/` | 只修正仍有效的提案；历史方案进 archive |
| `archive/` | 不改，保留历史 |

## 4. 需要更新的当前文档

| 文档 | 问题 | 处理 |
|---|---|---|
| `script/tools/bksmartpacker_v3/README.md` | 仍写 `pkg/types`；链接到不存在的 `bksmartpacker-cli.md` | 改为 `pkg/model`，链接到 `docs/guides/binaries/GUD-002-bksmartpacker.md` |
| `script/tools/bksmartpacker_v3/ARCHITECTURE.md` | `pkg/types`、`pkg/utils`、`types.Params` | 改为 `pkg/model`、`pkg/fsutil`、`pkg/archive`、`model.Params` |
| `docs/design/components/bksmartpacker/DES-015-fork.md` | 维护路径仍列 `pkg/types`、`pkg/utils/pack.go` | 改为 `pkg/model`、`pkg/archive/pack.go` |
| `project/offline-paketo-bk/build.env` | 注释写 `just smart` | 改为 `just package` |
| `docs/design/base/DES-001-architecture.md` | builder tag 仍写 `<arch>-<variant>` | 改为 `<arch>-<variant>-<libc>` |
| `docs/design/projects/offline-paketo/DES-025-architecture.md` | 同上 | 同上 |
| `docs/design/projects/offline-paketo-bk/DES-020-architecture.md` | 同上 | 同上 |

## 5. 需要确认的文档

这些不是简单文字替换，需要确认语义：

| 文档 | 问题 | 建议 |
|---|---|---|
| `docs/proposals/PRP-012-run-image-and-pind.md` | 仍使用旧 `BKS_RUNTIME` / `BKS_EXTRA_MOUNTS` | 若仍有效，更新；否则归档 |
| `docs/proposals/PRP-013-runtime-lighter-base.md` | 使用旧 `just smart-runtime-*` | 若仍有效，更新；否则归档 |
| `docs/proposals/PRP-006-module-build-dedup.md` | 使用 `just smart` | 改为当前 `just package` 或归档 |
| `docs/design/base/DES-009-env-vars.md` | 保留旧名到新名映射 | 保留，作为迁移记录；确认不违反“design 只写当前实现” |

## 6. 不需要修改

### `docs/archive/`

历史记录保留旧变量、旧命令，符合 archive 身份。

### `docs/design/base/DES-004-cache-layout.md`

已是当前实现：

```text
shared + targets
target 含 libc
source-id 来源区分
```

### `docs/guides/binaries/GUD-002-bksmartpacker.md`

环境变量和 inspect 命令已更新。

### `docs/design/base/package-layout.md`

`cnb` 包清单仍准确；日志示例已改为 `log.NewLogger`。

## 7. 建议执行顺序

```text
1. 工具 README / ARCHITECTURE
2. fork 维护文档
3. 构建入口注释 build.env
4. builder tag 三处架构图
5. 逐个确认 proposals
6. 运行 doc-check + grep 旧符号
```

## 8. 验收

```bash
just doc-check
grep -RIn 'pkg/types\|pkg/utils\|inspect-format\|BKS_RUNTIME=' \
  README.md docs/design docs/guides project script/tools/bksmartpacker_v3
```

期望：

```text
当前文档无旧包名
当前文档无旧命令
当前文档无旧环境变量
archive 例外
```

## 9. 非目标

- 不改 archive 历史
- 不改 proposals 中的过期设计内容，除非决定继续推进
- 不修改代码


## 10. 实施结果

已完成：

```text
工具 README / ARCHITECTURE
fork 维护路径
build.env 注释
三处 builder tag
run-image / module-build-dedup 中的旧命令
```
