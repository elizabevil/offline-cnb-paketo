# 最终方案：配置、Buildpack 版本与镜像命名

> 状态：**历史**。该方案已随实现落地，当前配置语义见 `docs/design/config/` 与 `docs/design/config/CFG-002-build-vars.md`。
> 目标：停止环境变量膨胀，去掉 Python 辅助脚本，把配置和版本收进 `cnb`。

## 1. 结论摘要

```text
CNB_*        规范契约，只用环境变量
BP_*         执行参数，override.env / CLI
工具原生变量  由 cnb 从逻辑键解析
override.env 执行期可覆盖配置
工具控制      改成 flag
```

三条主线：

1. **三层配置**：内置资源版本、运行时版本、基础设施分开。
2. **cnb 统一解析**：逻辑键、默认值、适配器、优先级由 `cnb config` 管理。
3. **Buildpack 版本**：以 `buildpack.toml` 为唯一来源，`cnb buildpack` 生成参数并校验。

不再新增 Python 脚本。

## 2. 当前问题

- 环境变量约 80 个，四套体系混用：CNB 契约、buildpack、bksmartpacker、justfile。
- `BP_PYTHON_MIRROR` 这类镜像配置被当成 buildpack 变量。
- buildpack 版本硬编码在 builder Dockerfile。
- 镜像 tag 有历史别名，`podman images` 难以判断链路。
- 辅助逻辑分散在 Python / Shell / Go。

## 3. 原则

| 原则 | 说明 |
|---|---|
| 功能分层 | 版本、依赖、网络、启动期分开 |
| 生命周期分层 | 构建期变量不进入运行期 |
| 单一来源 | 版本来自 `buildpack.toml`，物料来自 `assets.toml` |
| 工具解析 | 构建方案写逻辑键，`cnb` 解析成工具原生变量 |
| 运行时可覆盖 | 环境变量/CLI 覆盖构建方案默认 |
| 不兼容旧标签/旧变量 | 不保留历史别名 |
| 只用现有工具链 | `cnb`、`just`、`bksmartpacker`，不再引入 Python |

## 4. 三层配置

必须区分三类东西，它们的所有者、生命周期都不同。

| 层 | 例子 | 谁决定 | 何时生效 | 存放位置 |
|---|---|---|---|---|
| 内置资源版本 | `buildpacks/paketo/go-dist` 2.11.2 | 构建方案 / 上游 | builder 构建时 | `buildpack.toml` |
| 语言运行时版本 | `BP_CPYTHON_VERSION` | 执行器 / 用户 | 每次构建 | `override.env` / CLI |
| 基础设施 | `UV_PYTHON_INSTALL_MIRROR` | 用户 / 执行环境 | 每次构建 | `override.env` / 进程环境 |

### 4.1 内置资源版本

```text
buildpacks/paketo/go-dist/buildpack.toml
```

这里的版本是构建方案的一部分：

- 我们自己维护的 buildpack，由我们升级
- 官方 buildpack，跟随上游版本
- 由 `cnb buildpack args` 生成 builder 目录
- 不由最终用户随意指定

### 4.2 语言运行时版本

```dotenv
BP_CPYTHON_VERSION=3.11.10
BP_GO_VERSION=1.27.4
BP_NODE_VERSION=20
```

由执行器或用户按本次构建指定：

- 不写进构建方案默认
- 不写进 `build.env`
- 只在 `override.env` 或 CLI 中出现
- 应用自己声明 `runtime.txt` 时，仍可按既有优先级覆盖

### 4.3 基础设施

```dotenv
UV_PYTHON_INSTALL_MIRROR=https://...
UV_INDEX_URL=https://...
PIP_FIND_LINKS=/cnb-pkgs
HTTP_PROXY=http://proxy:8080
```

由用户或执行环境指定，直接使用工具原生变量：

- 不再造 `BP_PYTHON_MIRROR` 这种逻辑键
- `cnb` 不负责把镜像变量改名
- `cnb` 只做登记和校验

### 4.4 build.env 的定位

`build.env` 只允许放构建方案级默认，且当前没有必须的默认项。

禁止放入：

```dotenv
BP_CPYTHON_VERSION=...
BP_GO_VERSION=...
UV_PYTHON_INSTALL_MIRROR=...
```

这些分别属于执行参数和基础设施，不属于构建方案默认。

### 4.5 override.env

```dotenv
# 本次构建的运行时版本（可选）
BP_CPYTHON_VERSION=3.11.10

# 本次构建的镜像/代理
UV_PYTHON_INSTALL_MIRROR=https://...
UV_INDEX_URL=https://...
PIP_FIND_LINKS=/cnb-pkgs
HTTP_PROXY=http://proxy:8080
```

来源：

```text
用户 --env-file
用户进程环境
CI 环境
```

### 4.6 优先级

```text
CLI
  > 进程环境
  > override.env
  > build.env（仅构建方案默认）
```

版本选择：

```text
override.env 的 BP_*_VERSION
  > 应用声明
  > buildpack 默认
```

镜像/代理：

```text
进程环境
  > override.env
  > 工具默认
```

### 4.7 工具控制

不再使用：

```text
BKS_MODULES
BKS_NETWORK
BKS_EXTRA_MOUNTS
CNB_OCI_TOOL
MATERIALS_MIRROR
CNB_SKIP_LINT
```

改为 flag。

## 5. 目录布局

### 5.1 仓库级

```text
Learn-cnb-paketo/
├── buildpacks/paketo/          # 共享 buildpack 源码，两个 builder 都使用
├── bundle/                     # 共享物料与 runtime 产物
├── project/
│   ├── offline-paketo/         # 通用构建方案 + runtime producer
│   └── offline-paketo-bk/      # BK 构建方案 + runtime consumer
└── script/
```

`buildpacks/paketo` 不放进任何单个 project：

- 两个 builder 都直接引用它
- 没有产物契约可以作为 producer/consumer 边界
- 放进单个 project 会形成跨 project 的源码依赖

### 5.2 项目级



```text
project/<name>/
├── build.env       # 构建方案默认，不放应用版本
├── override.env    # 本次构建覆盖（代理/镜像/索引）
├── images.toml     # 镜像组件与变体
├── pipeline.toml
└── justfile
```

`build.env` 属于构建方案；`override.env` 属于执行环境。两者不互相复制。

### 5.3 临时布局

```text
project/<name>/.build/buildpacks/
```

由 `cnb buildpack layout` 生成，构建后丢弃，不进入源码和 git。

## 6. cnb 的职责

### 6.1 `cnb config`

```bash
cnb config list
cnb config resolve --project project/offline-paketo-bk --format env
cnb config check
```

`resolve` 输入：

```text
cnb 内置默认
  < build.env
  < override.env
  < 进程环境
  < CLI --set
```

输出：

```text
UV_PYTHON_INSTALL_MIRROR=...
UV_INDEX_URL=...
PIP_FIND_LINKS=...
```

### 6.2 变量注册表

文件名：

```text
build-vars.toml
```

只登记**构建期环境变量**，不登记：

- 应用运行期变量
- buildpack 资源版本
- `app_desc` 字段

注册表借鉴 Terraform 变量语义、Helm schema 校验和 Kubernetes 版本化。

```toml
schema_version = 1

[[var]]
name = "BP_CPYTHON_VERSION"
type = "string"
kind = "runtime-version"
allowed_sources = ["executor", "environment"]
readers = ["buildpack"]
phase = "build"
required = false
sensitive = false
default_policy = "buildpack"
validation = { pattern = "^[0-9]+\\.[0-9]+(\\.[0-9]+)?$" }
aliases = ["BP_PYTHON_VERSION"]
description = "Python 运行时版本，由执行器/用户指定"

[[var]]
name = "UV_PYTHON_INSTALL_MIRROR"
type = "url"
kind = "infra"
allowed_sources = ["environment"]
readers = ["buildpack"]
phase = "build"
required = false
sensitive = false
default_policy = "none"
validation = { pattern = "^https?://" }
description = "Python 运行时下载镜像，由用户/环境指定"

[[var]]
name = "CNB_PLATFORM_API"
type = "string"
kind = "contract"
allowed_sources = ["lifecycle"]
readers = ["cnb", "lifecycle"]
phase = "build"
required = true
sensitive = false
default_policy = "tool"
description = "CNB platform API 版本，由 lifecycle 注入"

[[var]]
name = "CNB_OCI_TOOL"
type = "enum"
kind = "tool"
allowed_sources = ["executor"]
readers = ["cnb"]
phase = "host"
required = false
sensitive = false
default_policy = "tool"
validation = { enum = ["skopeo", "podman"] }
deprecated = true
replacement = "--oci-tool"
description = "OCI 拉取工具；优先使用 CLI flag"
```

字段职责：

| 字段 | 取值 | 作用 |
|---|---|---|
| `schema_version` | int | 注册表格式版本 |
| `name` | string | 精确环境变量名 |
| `type` | `string` / `url` / `int` / `bool` / `duration` / `enum` | 值类型 |
| `kind` | `contract` / `runtime-version` / `infra` / `tool` | 变量类别 |
| `allowed_sources` | list | 允许谁设置 |
| `readers` | list | 谁读取 |
| `phase` | `host` / `build` | 生命周期 |
| `required` | bool | 缺失是否报错 |
| `sensitive` | bool | 日志是否脱敏 |
| `default_policy` | `none` / `buildpack` / `tool` | 默认值归属 |
| `validation` | table | `pattern` / `enum` / `min` / `max` |
| `deprecated` | bool | 是否废弃 |
| `replacement` | string | 替代项 |
| `aliases` | list | 兼容旧名 |
| `description` | string | 用途 |

规则：

- `contract`：只允许 `lifecycle` 设置，项目不得覆盖。
- `runtime-version`：只允许 `executor` / `environment`，不得进入 `build.env` 默认。
- `infra`：只允许执行环境/用户设置，直接使用工具原生变量。
- `tool`：优先改成 flag；保留变量时标记 `deprecated`。
- `default_policy=buildpack`：默认值由 buildpack 代码决定，注册表不复制具体值。
- `default_policy=none`：没有默认值，缺失即不注入。
- 未登记变量禁止使用。

生成能力：

```bash
cnb config check   # 用 type/validation 校验 build.env / override.env
cnb config docs    # 从注册表生成 Markdown
cnb config env     # 输出最终注入的变量
```

这样注册表是唯一来源，变量文档不手写。

### 6.3 物料版本

下载类工具版本只来自：

```text
project/assets.toml
project/assets.lock.toml
```

代码中只出现 asset id，不出现具体版本：

```bash
cnb materials version podman-static
cnb materials version docker
cnb materials version busybox-static
cnb materials version distroless-static
```

justfile / pipeline 使用：

```bash
PODMAN_STATIC_VERSION=$(cnb materials version podman-static)
```

Dockerfile 不再写：

```dockerfile
ARG PODMAN_STATIC_VERSION=6.2.1
```

而是：

```dockerfile
ARG PODMAN_STATIC_VERSION
```

CLI 仍然最高：

```bash
just runtime-pind-bundle PODMAN_STATIC_VERSION=6.2.2
```

### 6.3 优先级

```text
具体工具变量
  > CLI --set
  > 进程环境
  > override.env
  > cnb 默认
```

具体工具变量优先，保证高级用户可以直接覆盖。

## 7. Buildpack 版本

### 7.1 唯一来源

```text
buildpacks/paketo/<dir>/buildpack.toml
```

`[buildpack].version` 是唯一版本来源。

Dockerfile、justfile、order.toml 不再出现 buildpack 版本。

### 7.1.1 物料与资源分开

- 下载类工具：`assets.toml`
- buildpack：`buildpack.toml`
- 代码：只引用 id / 构建参数

### 7.2 生成布局（主方案）

```bash
cnb buildpack layout --dir buildpacks/paketo --out .build/buildpacks
```

生成：

```text
.build/buildpacks/
├── paketo-buildpacks_go-dist/2.11.2/
├── paketo-buildpacks_cpython/1.18.51/
└── ...
```

Dockerfile：

```dockerfile
COPY --from=buildpacks / /cnb/buildpacks/
```

pipeline：

```text
--build-context buildpacks=${runtime.project}/.build/buildpacks
```

just：

```bash
just build   # 先执行 layout，再构建 builder
```

### 7.3 可选：生成构建参数

```bash
cnb buildpack args --dir buildpacks/paketo --format shell
```

输出 `BUILDPACK_*_ID/VERSION`，供需要 ARG 展开的 Dockerfile 使用。

当前 builder 使用布局方案，不依赖 ARG 展开。

### 7.4 校验

```bash
cnb buildpack check --dir buildpacks/paketo \
  --order project/offline-paketo/docker/common/order.toml \
  --dockerfile project/offline-paketo/docker/builder/debian.dockerfile
```

order.toml 同步：

```bash
cnb buildpack order --dir buildpacks/paketo \
  --order project/offline-paketo/docker/common/order.toml
```

加 `--write` 写回；不加则只检查是否过期。

已接入 `just check`。

检查：

- id/version 非空
- 目录名与 manifest 一致
- Dockerfile 没有硬编码版本
- 每个 buildpack 都有对应 ARG
- `order.toml` 引用的 id 存在
- `arguments` 覆盖全部 buildpack

接入 `just check`。

## 8. 镜像命名

统一：

```text
localhost/<project>/<component>:<arch>-<variant>
```

示例：

```text
localhost/offline-paketo/base:amd64-debian
localhost/offline-paketo/builder:amd64-debian
localhost/offline-paketo-bk/base:amd64-debian
localhost/offline-paketo-bk/builder:amd64-debian
localhost/offline-paketo/runtime-pind:amd64-debian
localhost/offline-paketo/runtime-pind:amd64-distroless
localhost/offline-paketo/runtime-dind:amd64-debian
localhost/offline-paketo/runtime-dind:amd64-distroless
```

规则：

- 项目命名空间
- 组件名
- tag = `<arch>-<variant>`
- 不再使用 `-bk`、`static-amd64` 等别名
- 不兼容旧 tag

标签：

```dockerfile
LABEL io.learn-cnb-paketo.chain="offline-paketo-bk"
LABEL io.learn-cnb-paketo.role="builder"
LABEL io.learn-cnb-paketo.variant="debian"
LABEL io.learn-cnb-paketo.platform="linux-amd64"
```

## 9. 生命周期流程

```text
build.env + override.env
        ↓
cnb config resolve
        ↓
具体工具变量
        ↓
bksmartpacker --env-file
        ↓
/platform/env
        ↓
buildpack

```

应用运行期配置仍由 `app_desc` 和平台负责，本项目不解析、不改写。

## 10. 迁移步骤

1. 新增 `build-vars.toml` 和 `cnb config`
2. 把 `BKS_*`、`CNB_OCI_TOOL`、`MATERIALS_MIRROR` 改成 flag；物料版本改用 `cnb materials version`
3. 拆分 `build.env` / `override.env`
4. 新增 `cnb buildpack args/check`
5. Dockerfile 改 ARG
6. pipeline builder 阶段改脚本入口
7. 镜像 tag 切到新命名
8. 删除旧变量、旧 tag、Python 辅助脚本
9. `just check` 加配置/版本检查

## 11. 验收

- `just check` 无未登记环境变量
- Dockerfile/justfile/order.toml 无硬编码版本
- 物料版本只来自 assets.toml/lock
- 项目配置只出现 `build.env`、`override.env`
- `cnb config resolve` 输出稳定
- 升级 buildpack 只改 `buildpack.toml`
- `podman images` 只出现新命名
- SOPS 构建、上传、部署通过

## 12. 非目标

- 不兼容旧环境变量
- 不兼容旧镜像 tag
- 不引入新的 Python 脚本
- 不在 buildpack 中直接读 `BP_*_MIRROR`
- 不修改 `app_desc` 解析
- 不把构建期代理注入运行期

## 13. 待确认

- `COPY` 是否支持 ARG 展开；不支持则走 layout
- `build.env` 与 `override.env` 是否合并为一个文件、用注释分区

