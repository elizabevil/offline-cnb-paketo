# 构建变量登记表（build-vars.toml）

> 状态：**当前实现**。
> 文件：`project/build-vars.toml`（`schema_version = 2`）。

## 它回答什么

一条变量登记回答三件事：**它是什么、谁读它、默认值是什么**。

| 字段 | 含义 |
|---|---|
| `name` | 环境变量名（唯一键） |
| `description` | 用途 |
| `owner` | 谁定义了**这个名字**，见下表 |
| `readers` | 谁读它：buildpack 目录名，或 `cnb` / `lifecycle` / `all` |
| `default` | 代码里的默认值（可选） |
| `aliases` | 等价的其他名字（可选） |

### `owner`

判据是**这个名字有没有被官方定义过**（"坑有没有被占"），不是谁实现了它。

| 值 | 判据 |
|---|---|
| `paketo-official` | 官方 Paketo buildpack 文档里有这个变量名 |
| `paketo-offline` | 官方没有，我们离线 buildpack 自建（常借用 `BP_` 前缀） |
| `cnb-spec` | CNB 规范里写着（平台契约） |
| `cnb-offline` | 只由 cnb 工具自己消费的自建项 |
| `tool` | 第三方工具原生（uv / pip / npm / fnm / go） |
| `standard` | 生态通例，不属于某个工具（HTTP 代理） |
| `bk-platform` | BK 平台注入的私有变量（buildpack 读取） |

### `readers`

`buildpacks/paketo/` 下的目录名（`go-dist`），或三个特殊值：

| 值 | 含义 |
|---|---|
| `all` | 所有 buildpack 通用 |
| `cnb` | cnb 工具读取 |
| `lifecycle` | CNB lifecycle 读取 |

不写脚本路径：脚本会重命名/移动，目录名稳定；"具体哪个脚本读"用 `grep` 查。

## 它不是注入白名单

注册表**不注入任何东西**，也不强制变量的来源或取值。真正注入变量的是
executor（按 CLI > 进程环境 > override.env > build.env 的优先级汇总）；
`build.env` / `override.env` 里出现未登记的变量在 `--strict` 下报错。

## 校验（`cnb check --scope config`）

1. `name` 格式（`^[A-Z][A-Z0-9_]*$`）、不重复；`aliases` 不与任何 `name` 冲突
2. `description` 非空；`owner` 取值合法
3. `readers` 非空，且每项是 `buildpacks/paketo/` 下存在的目录名或特殊值
4. **脚本引用必须登记**：扫 `buildpacks/paketo/*/bin/*` 与 `common/*.sh`，
   **外部输入**（被引用、但脚本自己没赋值）必须在本表登记；
   脚本里赋过值的（含 `for` 循环变量）算内部变量，不要求登记；
   POSIX shell 自带的环境变量（`HOME` / `PATH` / `IFS` / `PWD` …）除外
5. `build.env` / `override.env` 里的变量在 `--strict` 下必须已登记

## 与其它文件的关系

| 文件 | 作用 |
|---|---|
| `build-vars.toml` | 构建期变量登记（本文） |
| `build.env` | 构建方案级默认 |
| `override.env` | 本次构建覆盖（代理 / 镜像 / 运行时版本） |
| `assets.toml` | 物料版本与 URL，非环境变量 |

## 命令

```bash
cnb config list                     # 列出登记变量（name / owner / readers / description）
cnb check --scope config            # 校验登记表与脚本引用
cnb check --scope config --strict   # build.env 里未登记的变量也报错
```
