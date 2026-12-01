# 构建变量注册表（build-vars.toml）

> 状态：**当前实现**。
> 文件：`project/build-vars.toml`。

## 它解决什么问题

`build-vars.toml` 是**构建期环境变量的注册表/契约**，不是“注入到镜像的白名单”。

它要回答每一个构建期变量：

```text
这个变量叫什么
是什么类型（string/url/int/bool/enum/duration）
属于哪一类（contract / runtime-version / infra / tool）
谁可以设置（allowed_sources）
谁读取（readers）
在哪个阶段生效（host / build）
是否必填 / 是否敏感
默认值由谁给（default_policy）
```

解决的问题：

- 变量散落在脚本/Dockerfile/build.env，没有统一清单
- 同名变量来源冲突，谁该设、谁该读不清楚
- 类型、格式、敏感信息没有约束
- 变量是否合法只能在运行时才发现

## 不是注入白名单

注册表本身**不注入任何东西**。真正注入的是：

```text
executor 按 allowed_sources 汇总：
  CLI
  > 进程环境
  > override.env
  > build.env（仅构建方案默认）
  → 传给构建容器
  → buildpack 读取
```

`build-vars.toml` 是上述注入动作的**校验依据**：`cnb check --scope config` 用它检查
`build.env` / `override.env` 里出现的变量是否登记、类型是否合法、是否允许出现在该文件。

## 字段

| 字段 | 含义 |
|---|---|
| `name` | 精确环境变量名 |
| `type` | `string` / `url` / `int` / `bool` / `enum` / `duration` |
| `kind` | `contract` / `runtime-version` / `infra` / `tool` |
| `allowed_sources` | 谁可以设置：`lifecycle` / `executor` / `environment` |
| `readers` | 谁读取：`cnb` / `lifecycle` / `buildpack` |
| `phase` | `host` / `build` |
| `required` | 缺失是否报错 |
| `sensitive` | 日志是否脱敏 |
| `default_policy` | `none` / `buildpack` / `tool`：默认值归属 |
| `validation` | `pattern` / `enum` |
| `aliases` / `deprecated` / `replacement` | 兼容旧名与迁移 |

## 生命周期

```text
1. 声明    build-vars.toml 登记变量与规则
2. 校验    cnb check --scope config 检查 build.env/override.env
3. 注入    executor 按优先级汇总环境变量
4. 消费    buildpack / cnb / lifecycle 读取
```

## 与其它文件的关系

| 文件 | 作用 |
|---|---|
| `build-vars.toml` | 构建期变量契约（本文） |
| `buildpacks/paketo/variables.toml` | buildpack 变量登记（含 default / defined_in） |
| `build.env` | 构建方案级默认（禁止 runtime-version） |
| `override.env` | 本次构建覆盖（代理/镜像/运行时版本） |
| `assets.toml` | 物料版本与 URL，非环境变量 |

## 命令

```bash
cnb config list                     # 列出登记变量
cnb check --scope config            # 校验 build.env/override.env 是否符合注册表
cnb check --scope config --strict   # 未登记变量也报错
```
