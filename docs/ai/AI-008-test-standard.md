# 测试规范

> 面向在此仓库写测试、跑测试的 AI 代理与协作者。
> 归属：`docs/ai/`（协作规则），不是 `design/`（不是架构说明）。

## 一、给用户命令的规则

### 1.1 不写"待验证"了事

需要人工确认的行为，**必须**落到可执行的产物上：

| 情况 | 做法 |
|---|---|
| 验证逻辑简单（一条命令能跑完） | 直接给出**完整命令**，写清预期输出 |
| 验证逻辑复杂（多步、要准备夹具/环境） | **落盘成脚本**，再给一行 `bash <绝对路径>` |

不允许只写"待验证""建议你跑一下"却不给可执行的东西。

### 1.2 命令必须可直接执行

```
✅ bash /home/debi/IdeaProjects/Learn-cnb-paketo/project/offline-paketo-bk/tests/go/verify-env-priority.sh
✅ cd /home/debi/IdeaProjects/Learn-cnb-paketo/project/offline-paketo-bk && just builder
❌ bash tests/go/verify-env-priority.sh          # 依赖当前目录
❌ cd project/offline-paketo-bk && just builder  # 相对路径，用户要猜在哪
```

规则：

1. **优先给绝对路径**；脚本内部自行定位仓库根，用户在哪个目录跑都一样。
2. 相对路径只允许在**明确写出执行目录**时使用：
   ```bash
   cd /home/debi/IdeaProjects/Learn-cnb-paketo/project/offline-paketo-bk && just builder
   ```
3. 同一条回复里的多条命令，**执行目录一致**；不一致时每条各自写明 `cd`。
4. 给出**预期输出**（关键行），让用户能自己判断成败，不用回头问。

### 1.3 复杂验证脚本的落盘要求

| 项 | 要求 |
|---|---|
| 位置 | `project/<name>/tests/<area>/`（项目级）或 `test/`（公共） |
| 命名 | `<主题>-<动作>.sh`，如 `verify-env-priority.sh` |
| 头部 | 注释写清：用途、**完整用法命令**、前置条件、影响范围（写哪些目录） |
| 隔离 | 只写 `.cache/` 下的目录，不碰生产缓存与交付产物 |
| 退出码 | 失败返回非 0，便于 CI 化 |
| 登记 | 在同目录 `README.md` 补一节，写明命令与验证点 |

示例（真实存在）：

```bash
bash /home/debi/IdeaProjects/Learn-cnb-paketo/project/offline-paketo-bk/tests/go/verify-env-priority.sh
```

## 二、测试代码的规则

### 2.1 测试目录的职责边界

| 目录 | 放什么 | 不放什么 |
|---|---|---|
| `project/<name>/tests/` | 项目专属的测试脚本、矩阵、变体用例 | 通用夹具（属 `fixtures/`） |
| `project/<name>/fixtures/` | 夹具应用（`app_desc.yaml` 等） | 测试脚本 |
| `test/` | 跨项目的公共流程与契约测试 | 项目私有协议内容 |

每个项目**只有一个夹具根** `project/<name>/fixtures/`；`tests/` 下不得再出现
`fixtures/` 子目录（`just check` 有断言）。

### 2.2 测试与供给的分离

| 性质 | 归属 | 例子 |
|---|---|---|
| 测试断言 | `tests/` | "断网构建应成功" |
| 测试输入的准备 | `fixtures/` 或 `scripts/` | 拉取第三方源码、造 wheelhouse |

下载依赖、拉第三方源码这类"准备输入"的逻辑若被多个场景复用，放 `scripts/`
（如 `scripts/wheelhouse.sh`），不放 `tests/`。

### 2.3 共享脚手架

多语言矩阵共用断言、路径推导、构建封装时，抽到

```
project/<name>/tests/lib/matrix.sh
```

调用方 `source` 它，并在文件头写明"调用方要求：先 `set -uo pipefail` 与
`pass=0 fail=0 skip=0`"。

## 三、验证层级

验收分层见 [DES-014-verification-levels.md](../design/base/DES-014-verification-levels.md)：

| 层 | 验什么 | 谁跑 |
|---|---|---|
| L1 | 结构与代码质量（`just check`） | 每次改动 |
| L2 | 物料完整性（`just verify`） | 物料变动后 |
| L3–L5 | 工具契约、镜像格式、shell↔Go 集成 | 对应改动 |
| L6 | **构建级验收**（语言矩阵） | buildpack / 缓存 / 依赖链路变动后 |

L6 的脚本入口：

```bash
bash /home/debi/IdeaProjects/Learn-cnb-paketo/project/offline-paketo-bk/tests/python/python-matrix.sh
bash /home/debi/IdeaProjects/Learn-cnb-paketo/project/offline-paketo-bk/tests/go/go-matrix.sh
bash /home/debi/IdeaProjects/Learn-cnb-paketo/project/offline-paketo-bk/tests/node/node-matrix.sh
```

## 四、事故记录

动测试、加用例、给命令、改生成物之前，先看 [AI-005-mistakes.md](AI-005-mistakes.md)——
里面有真实犯过的错与对应判据（含"Go 验证误放进 Python 矩阵""手改 lock 文件"
"沙箱里绕工具限制""只写待验证不给命令"）。

## 五、自查清单

提交前：

- [ ] 新增的验证逻辑已落盘成脚本，或给出可直接执行的完整命令
- [ ] 给用户的命令用绝对路径，或写明执行目录
- [ ] 每条命令写清预期输出
- [ ] 测试脚本只写 `.cache/` 下的目录
- [ ] `just check` 通过（含 buildpack 变量登记、夹具根唯一性、协议边界）
- [ ] `just doc-check` 通过

## 五、相关文档

| 文档 | 用途 |
|---|---|
| [AI-001-agents.md](AI-001-agents.md) | 通用协作规则（先读这篇） |
| [AI-005-mistakes.md](AI-005-mistakes.md) | 协作事故记录与判据 |
| [AI-003-git-workflow.md](AI-003-git-workflow.md) | 提交规范 |
| [AI-007-shell-build.md](AI-007-shell-build.md) | shell 脚本规范 |
| [AI-006-package-layout.md](AI-006-package-layout.md) | 包与目录分层 |
| [DES-014-verification-levels.md](../design/base/DES-014-verification-levels.md) | 验收分层 L1–L6 |
| [README.md](../../project/offline-paketo-bk/tests/README.md) | BK 项目测试入口总览 |
