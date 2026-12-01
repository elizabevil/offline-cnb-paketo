# cnb check 命令方案

> 状态：**已实现**。
> 目标：收敛所有静态校验入口，统一为 `cnb check`。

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

只保留两个动词：

```text
check  = 静态声明检查
verify = 实际产物校验
```

| 命令 | 语义 | 需要 bundle |
|---|---|---|
| `cnb check` | 配置、目录、schema、引用关系 | 否 |
| `cnb verify` | 文件、sha256、解包状态 | 是 |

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
| `images` | 每个变体的 `docker/variants/*/images.toml` |
| `pipeline` | `pipeline.toml` schema、占位符、stage 引用 |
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
├── runner.go       # 选择项目、scope、聚合结果
├── finding.go      # Finding / Report
├── project.go      # layout
├── images.go       # images.toml
├── pipeline.go     # pipeline.toml
├── buildpack.go    # buildpack/order/layout
├── config.go       # build-vars.toml
└── materials.go    # assets.toml 声明
```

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

## 8. 与现有命令的迁移

| 现有 | 迁移 |
|---|---|
| `cnb project check` | `cnb check <project>` |
| `cnb buildpack check` | `cnb check --scope buildpack` |
| `cnb buildpack order`（只检查） | `cnb check --scope buildpack` |
| `cnb buildpack order --write` | `cnb generate buildpack-order` |
| `cnb config check` | `cnb check --scope config` |
| `cnb materials validate` | `cnb check --scope materials` |
| `cnb pipeline profile validate` | `cnb check --scope pipeline` |
| `cnb materials verify` | `cnb verify materials` |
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

## 9. just 入口

```bash
just check
```

内部只调用：

```bash
cnb check --all
```

`just check` 不再拼接多个 cnb 子命令。

## 10. 非目标

- 不执行构建
- 不读写 bundle
- 不自动修复
- 不比较两个项目
- 不替代代码 lint
- 不替代 `cnb verify`

## 11. 验收

- `cnb check --all` 通过
- `cnb check --scope buildpack` 只跑 buildpack
- `cnb check --format json` 输出合法 JSON
- 基础项目与 BK 项目可独立通过
- 删除旧的 check/validate/lint 入口
- `just check` 只调用一个 cnb 命令

## 12. 待确认

- `--all` 是否默认
- `quiet` 是否做成 `--format quiet` 还是独立 `--quiet`
- `generate buildpack-order` 是否保留
