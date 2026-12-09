# variables.toml

> 状态：**当前实现**。
> 文件：`buildpacks/paketo/variables.toml`。

## 是什么

buildpack 输入变量的**登记表**（单一来源）。

## 字段

```toml
[[variable]]
name        = "BP_GO_VERSION"
buildpack   = "paketo-buildpacks/go-dist"
default     = "1.27.4"          # buildpack 代码默认（不在此注入）
defined_in  = "go-dist/bin/build"
aliases     = ["BP_GO_GO_VERSION"]
description = "Go SDK 版本"
```

| 字段 | 含义 |
|---|---|
| `name` | 精确环境变量名 |
| `buildpack` | 所属 buildpack |
| `default` | buildpack 代码默认值（登记用，不在 build-vars 注入） |
| `defined_in` | 引用该变量的脚本 |
| `aliases` | 兼容旧名 |
| `description` | 用途说明 |

## 功能范围

- 登记 buildpack 变量与默认值，作为文档与校验依据
- 与 [`build-vars.toml`](CFG-002-build-vars.md)（全构建期契约）互补：
  - `variables.toml`：buildpack 视角的变量与默认
  - `build-vars.toml`：全构建期变量的类型/来源/读者/敏感信息

不负责：

- 注入变量（注入由 executor 按优先级完成）
