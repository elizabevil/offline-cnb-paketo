# cnb check 命令

> 状态：**当前实现**。
> 目标：收敛所有静态校验入口，统一为 `cnb check`。
> 历史命令迁移见 [`../../archive/ARC-007-check-command-migration.md`](../../archive/ARC-007-check-command-migration.md)。

## 1. 背景

当前校验命令过多：

```text
cnb project check
cnb buildpack check
cnb buildpack order
cnb config check
cnb materials validate
cnb pipeline profile validate
cnb lint
```

问题：

- 都是静态校验，却有多套入口
- `validate` / `check` / `lint` 语义重叠
- 用户的关注点是“检查什么资源”，不是“记多少命令”
- 跨项目比较假设错误：基础项目与 BK 项目不需要完全一致

## 2. 命令命名

区分两类能力：

```text
cnb check           静态声明检查
cnb materials verify  实际产物校验（哈希/解包）
```

| 命令 | 语义 | 需要 bundle |
|---|---|---|
| `cnb check` | 配置、目录、schema、引用关系 | 否 |
| `cnb materials verify` | 文件、sha256、解包状态 | 是 |

不使用：

```text
validate
lint
project check
buildpack check
config check
```

## 3. 命令形式

```bash
cnb check [project...]
cnb check --all

cnb check --scope buildpack
cnb check --scope buildpack --scope config
cnb check --all --format json
```

### 参数

| 参数 | 取值 | 说明 |
|---|---|---|
| `project...` | 路径 | 要检查的项目 |
| `--all` | bool | 检查 `project/*` 全部项目 |
| `--scope` | 可重复 | 检查范围，默认全部 |
| `--format` | `text` / `json` / `quiet` | 输出格式 |
| `--strict` | bool | warning 视为 error |
| `--fail-fast` | bool | 首个项目失败后退出 |

规则：

- 有项目路径时只检查这些项目
- `--all` 与显式路径不能同时使用
- 无路径且无 `--all` 时，要求当前目录是项目目录
- `--scope` 只影响检查范围，不影响命令层级
- `--format` 只影响输出，不影响检查结果

## 4. Scope 定义

| scope | 检查内容 |
|---|---|
| `layout` | 项目目录结构、必需目录 |
| `images` | 每个 target 变体的 `docker/variants/<v>` 目录存在（归档名唯一在 `--scope pipeline` 的 `Validate` 里） |
| `pipeline` | `pipeline.toml` schema、占位符、stage 引用、路径存在性（context/contexts、script、requires） |
| `buildpack` | `buildpack.toml`、layout、order 一致性 |
| `config` | `project/build-vars.toml` 字段与规则 |
| `materials` | `assets.toml` 声明结构（不读 bundle） |

默认顺序：

```text
layout → images → pipeline → buildpack → config → materials
```

每个项目独立检查。

不做：

- 两个项目组件/变体比较
- stage 数量比较
- asset 子集比较
- 跨项目 artifact 比较

> v2 的 `[[images]]` 因此**没有** `component` 字段：没有跨项目比对的键，就不需要
> 只为它存在的字段。生产/消费由 stage 结构表达（PRT-004 §4.2）。

## 5. 输出

### text

```text
project/offline-paketo-bk
  ✓ layout
  ✓ images
  ✗ buildpack
      docker/common/order.toml: version mismatch
  ✓ config

1 project, 1 error
```

错误必须带 scope：

```text
[buildpack] docker/common/order.toml: version mismatch
```

### quiet

只输出失败项。

### json

```json
{
  "schema_version": 1,
  "projects": [
    {
      "path": "project/offline-paketo-bk",
      "scopes": [
        {
          "name": "buildpack",
          "status": "error",
          "findings": [
            {
              "level": "error",
              "path": "docker/common/order.toml",
              "message": "version mismatch"
            }
          ]
        }
      ]
    }
  ]
}
```

规则：

- `stdout` 只输出所选格式
- 日志走 `stderr`
- 有 error 时退出码非 0

## 6. 退出码

| 码 | 含义 |
|---|---|
| 0 | 全部通过 |
| 1 | 有 error，或被 `--strict` 提升的 warning |
| 2 | 参数错误 |

## 7. 内部结构

```text
internal/check/
├── check.go              # 选择项目、scope、聚合结果；Finding / Report
├── const.go              # 文件名与 scope 常量
├── pipeline_dockerfiles.go  # pipeline 对照 Dockerfile 的静态校验
internal/check/project/
└── layout.go             # 项目目录（layout / images scope）
internal/checks/
├── dockerfile.go         # Dockerfile 解析与 COPY/ADD 源校验
├── dockerfile_args.go    # build_args ↔ ARG/ENV 规则
├── buildpack.go          # buildpack/order 校验
├── detect.go / rules.go  # 自动探测与规则表
```

`--scope images` 的目录检查走 `internal/check/project`，`--scope pipeline` 的
Dockerfile/COPY 检查走 `internal/check` + `internal/checks`。

统一结果类型：

```go
type Finding struct {
    Scope   string
    Path    string
    Level   string // error | warning
    Message string
}

type ScopeReport struct {
    Name     string
    Findings []Finding
}

type ProjectReport struct {
    Path   string
    Scopes []ScopeReport
}
```

## 8. just 入口

```bash
just check
```

内部只调用：

```bash
cnb check --all
```

`just check` 不再拼接多个 cnb 子命令。

## 9. 非目标

- 不执行构建
- 不读写 bundle
- 不自动修复
- 不比较两个项目
- 不替代代码 lint
- 不替代 `cnb materials verify`

## 10. 验收

- `cnb check --all` 通过
- `cnb check --scope buildpack` 只跑 buildpack
- `cnb check --format json` 输出合法 JSON
- 基础项目与 BK 项目可独立通过
- 删除旧的 check/validate/lint 入口
- `just check` 只调用一个 cnb 命令
