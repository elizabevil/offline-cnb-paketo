# buildpack 组件

> 状态：**当前实现**。
> 目标：**结构照官方模板，实现用自己的**。
> 官方 buildpack 在构建阶段联网下载 SDK；我们的实现只替换"怎么拿到 SDK/依赖"，
> 其余契约（目录、层名、launch.toml、detect 输出）与官方保持一致。

## 一、目录结构

```
buildpacks/                 # 仓库级共享，按格式分组
└── paketo/                 # 自研组件（buildpack API 0.12）
    ├── go-dist/            #   提供 Go SDK（本地优先，镜像源可配）
    ├── go-build/           #   编译 Go 应用
    ├── go/                 #   meta：order 引用上面两个
    ├── node-engine/        #   fnm 安装 Node
    ├── npm-install/        #   安装依赖
    ├── npm-start/          #   写 launch.toml
    ├── nodejs/             #   meta
    ├── cpython/            #   uv 提供解释器
    ├── pip-install/        #   安装依赖
    └── python/             #   meta
```

当前只有 `paketo/` 一个分组。`heroku/`（BK 上游预编译组件）曾存在，
相关项目已移除；需要时按同样的 `<id>/<version>/` 布局新增分组。

每个组件目录：

```
<id>/<version>/
├── buildpack.toml
└── bin/{detect,build}
```

单架构脚本直接放 `bin/`，与官方"打包前"的源码布局一致。

## 二、组件契约

### 通用（所有组件）

| 项 | 要求 |
|---|---|
| 参数 | detect: `<platform_dir> <plan_path>`；build: `<layers_dir> <platform_dir> <plan_path>` |
| 层元数据 | `<layers>/<bp-id>/<layer>.toml`，含 `[types] launch/build/cache` |
| 环境 | `<layer>/env/<VAR>.<prepend\|append\|default\|delim>` |
| SBOM | `<layer>.sbom.cdx.json`（或 `spdx` / `syft`） |
| 退出码 | detect 未命中用 `exit 100`，错误用非 0 非 100 |
| 依赖声明 | `buildpack.toml` 的 `[[metadata.dependencies]]` 写当前锁定版本 |

### 各组件职责与层名

| 组件 | 层 | types | 输出 |
|---|---|---|---|
| node-engine | `node` | launch=true | PATH 指向 Node；提供 `node` |
| npm-install | `node_modules` | launch=true | 应用依赖；PATH 指向 `node_modules/.bin` |
| npm-start | — | — | `launch.toml`：`web = ["npm","start"]` |
| cpython | `python` | launch=true | 解释器 + PATH |
| pip-install | `site-packages` | launch=true | 依赖 |
| go-dist | `go` | launch=true | Go 工具链 + PATH |
| go-build | `bin` | launch=true | 编译产物；`launch.toml` 指向二进制 |

> 层名以官方为基准；实现时从 `bundle/buildpacks/buildpacks/<组件>` 的
> buildpack.toml 与文档交叉确认后固定，不凭印象。

## 三、离线策略（与我们现有逻辑一致）

每个"下载类"组件按优先级取 SDK：

```
1. 挂载的本地运行时   /cnb/share/runtimes/<lang>/<version>/
2. 持久缓存           /layers/cache/targets/<target>/<lang>/...
3. 镜像源下载（兜底）  GH_MIRROR / 国内镜像
```

缓存按 `targets/<os>-<arch>-<libc>/` 分目录，见
[DES-004-cache-layout.md](../base/DES-004-cache-layout.md)；launch 层必须自包含
（不能软链到 cache，cache 不进产物镜像）。

Python 依赖的取法：

```text
官方变量   BP_PIP_FIND_LINKS（本地分发目录，空格分隔）
          BP_PIP_REQUIREMENT（依赖文件路径，默认 requirements.txt）
          BP_LOG_LEVEL=debug（打印 uv 命令与内部路径）
平台注入   BKS_PY_WHEELS_ROOT（只读挂载的 /cnb/share/wheels）
构建后端   解释器自带 ensurepip/_bundled（setuptools），自动追加到 find-links
          物料 /cnb/share/python/backends/<name>/<version>/（poetry-core），逐目录追加
依赖安装   uv 建 venv（pip-install 层）+ PATH 前置；不设 PYTHONPATH
```

组件边界按官方目录与功能分界：解释器（`cpython`）/ 包管理器（`pip`）/
依赖安装（`pip-install`）各自独立，不互相越界。官方组件以**二进制形式 vendored**
在 `buildpacks/vendor/`（不入库，`just vendor-official` 从官方 builder 镜像提取），
与自研组件一起参与 layout。

依赖契约对齐官方（来自 paketo-buildpacks/cpython 与 pip-install 的 detect.go）：

| buildpack | provides | requires |
|---|---|---|
| cpython | `cpython` | `cpython`（带 `metadata.version` / `metadata.version-source`，版本来源为 `BP_CPYTHON_VERSION` 或 `runtime.txt`） |
| pip（官方二进制） | `pip` | `cpython`（`metadata.build = true`、`launch = false`，实测自官方 detect） |
| pip-install | `site-packages` | `cpython`、`pip`（均带 `metadata.build = true`） |

版本信息走 build plan 的 `metadata.version`，不放在依赖名里——与官方一致。
`pip` 官方由独立 buildpack 提供；我们把 pip 装进 venv（ensurepip），因此自己
provides `pip` 并同时 requires 它（与官方 cpython "provides 且 requires cpython" 同一写法）。

有意差异：官方 cpython "总是参与"，我们要求存在 Python 依赖清单——
否则 order 里的 python 组会被非 Python 应用命中。

## Python 生态组件与支持状态

按官方 `paketo-buildpacks/python` 的功能分界取舍，不自己混用职责：

| 官方组件 | 状态 | 说明 |
|---|---|---|
| `cpython` | ✅ 自研 | 解释器；版本约束支持 semver |
| `pip` | ✅ 自研（离线） | 只提供 pip 依赖：把解释器自带 `ensurepip/_bundled` 里的 pip wheel 落成 `wheelhouse/`（build-only 层），是 **pip 的唯一来源**；下游 venv 从这里装 pip |
| `pip-install` | ✅ 自研 | 只装应用依赖（venv + uv）；`provides site-packages` |

### pip 的归属规则

运行镜像里存在多份 pip，职责必须说清（不再靠"谁先加载"决定）：

| 场景 | 谁负责 | 说明 |
|---|---|---|
| 构建期安装依赖 | **uv** | `uv pip install`；pip CLI 不参与 |
| pip 分发物（wheel） | **`pip` 组件** | 唯一来源：`pip/wheelhouse/pip-<ver>-py3-none-any.whl` |
| venv 内的 pip | `pip-install` / `poetry-install` | 建 venv 后从 pip 组件的 wheelhouse 安装 |
| 运行期 `pip` 命令 | **pip-install 的 venv** | `PATH.prepend = venv/bin:cpython/bin`；uv 生成 `pip`/`pip3`/`pip3.x`，裸 `pip` 必命中 venv |
| `cpython` 层自带的 pip | 解释器发行版 | 不供应用使用；仅解释器自身工具，勿用层解释器执行 `python -m pip` 装应用依赖 |

meta order（`buildpacks/paketo/python/buildpack.toml`）分两组：

- poetry 组：`cpython → pip → poetry-install`
- requirements 组：`cpython → pip → pip-install`

（`python-start` 已决定不投入，见上表；BK 侧进程来自 `app_desc.procCommand`，
通用项目由 procfile buildpack 提供，因此当前两组都能出进程。）

`poetry-install` 的 detect 只看 `poetry.lock` 或 `pyproject.toml` 里的 `[tool.poetry]`；
其它 pyproject 项目仍落到 requirements 组。
| `poetry-install` | ✅ 自研（uv） | 只装 poetry 项目依赖；`provides poetry-venv`，并保留 `provides poetry`（官方 python-start 的 poetry 分支要求它，本项目已不接入） |
| `poetry` | ❌ 不单独提供 | 官方 CLI 的依赖集（dulwich/keyring 等约 20 个包）离线不可保证；改由 `poetry-install` 用 uv 完成安装 |
| `poetry-run` | 📄 暂不启用 | 启动由 `app_desc.procCommand` 覆盖；python-start 不投入后该组件没有接入点 |
| `python-start` | ❌ **不投入**（2026-12-08 决策） | 官方 0.18.6（Buildpack API 0.8）的 detect 输出带 `[[or]]` 分支的 plan，在 lifecycle 0.21.29 / 0.21.30 / 0.21.31 下所有分支均解析失败；本项目 BK 侧进程由 `app_desc.procCommand` 提供，不需要它。vendored 二进制已从 `buildpacks/vendor/` 移除 |
| `pipenv` / `pipenv-install` | ⏸ 待分析 | 先评估：我们的 uv + venv 模型是否需要 Pipenv 工作流 |
| `miniconda` / `conda-env-update` | ❌ 明确不支持 | 不走 conda 生态；文档标注，不做兜底 |
| `python-package-managers-install/run` | 📄 仅文档标注 | 官方新一代 PEP 621 统一入口；暂不实现，等 poetry 落地后评估 |

"仅文档标注"表示：不引入组件、不写兜底逻辑，只在文档里说明边界——
避免出现"看起来支持、实际半支持"的模糊状态。

源码包（sdist）与 wheel 同处 find-links，构建隔离所需的后端分两路提供，
不要求使用方自己准备：

| 后端 | 来源 | 版本由谁决定 |
|---|---|---|
| `setuptools` | 物料 `project/assets.toml` → 镜像 `/cnb/share/python/backends/setuptools/` | 本项目（lock 校验）；**所有解释器版本统一**，因为 CPython 3.12 起 `ensurepip/_bundled` 不再自带 |

解释器层若仍捆绑 setuptools（3.11 有、3.12+ 没有），可用
`BP_CPYTHON_RM_SETUPTOOLS`（任意值）移除，镜像更小、CVE 面更小。
该变量沿用官方 paketo 名称：本仓库的 buildpack 变量统一使用 `BP_*` 命名空间
（见 [DES-009-env-vars.md](../base/DES-009-env-vars.md)）。
| `poetry-core` | 物料 `project/assets.toml` → 镜像 `/cnb/share/python/backends/` | 本项目（锁文件校验） |

`setuptools` 跟随解释器：CPython 3.11 的 `_bundled` 同时含 pip 与 setuptools，
3.12 起只剩 pip——默认 `BP_CPYTHON_VERSION=3.12` 的离线 sdist 仍需确认后端来源。

### 3.1 变量优先级

```
运行时平台 env（app_desc / --env-file / --env）
  → builder 镜像 ENV（默认值，--build-arg 可改）
  → buildpack 内置兜底
```

镜像源默认值见 `buildpacks/paketo/variables.toml` 的 `default` 列；
登记表的 `owner` 列标明变量归属（paketo 官方 / tool 工具原生 / ours 我们自建）。

## 四、detect 契约

```
provides = [{ name = "node", version = "20.20.2" }]
requires = [{ name = "node" }]
```

- `go-dist` / `node-engine` / `cpython`：`provides` SDK
- `npm-install` / `pip-install` / `go-build`：`requires` SDK，`provides` 产物
- meta buildpack（`nodejs` / `python` / `go`）：只有 `[[order]]`，不含 bin/

## 五、SBOM

每个产出层的组件在 build 阶段用 `cnb buildpack sbom` 写 `<layer>.sbom.cdx.json`
（CycloneDX 1.5），一个文件可含多个组件：

| 来源 | 命令 | 组件 |
|---|---|---|
| SDK 层（go-dist / cpython / node-engine） | `cnb buildpack sbom layer` | 1 个 generic purl（带 arch） |
| Go 依赖（go-build） | `cnb buildpack sbom go --binary` | 二进制 build info 内的依赖模块 |
| Python 依赖（pip-install） | `cnb buildpack sbom python --venv` | venv 内全部 dist-info |
| Node 依赖（npm-install） | `cnb buildpack sbom node --modules` | node_modules 内全部 package.json |

约定：

- SDK 与依赖组件 `type = library`，`bom-ref = purl`
- purl：SDK 用 `pkg:generic/...`；Go 依赖 `pkg:golang/...`；
  Python `pkg:pypi/...`（PEP 503 归一化）；Node `pkg:npm/...`
  （scoped 包编码为 `pkg:npm/%40scope/name@ver`）
- license 确认是 SPDX 时用 `license.id`，否则用 `license.name`；未知则省略
- 输出按 bom-ref 去重排序、不写时间戳，保证构建可复现
- SDK 组件版本以实际安装的运行时为准；`[[metadata.dependencies]]`
  只负责 detect/build 阶段的版本声明，不再要求与 SBOM 逐字一致

## 六、`cnb check --scope buildpack`

静态检查（不执行 buildpack）：

| 检查 | 级别 |
|---|---|
| `buildpack.toml` 存在且 `api` 合法 | error |
| `[buildpack]` 的 id/version/name 齐全 | error |
| id 与目录名一致（`paketo-buildpacks_x`） | error |
| `bin/detect`、`bin/build` 存在且可执行 | error |
| meta buildpack 只有 `[[order]]`，无 `bin/` | error |
| order 的 group 引用的组件在本仓库存在 | error |
| `[[metadata.dependencies]]` 齐全（**仅**提供外部 SDK 的组件：node-engine / cpython / go-dist） | warn |
| SBOM 声明与实际写出的一致（**仅**写出 `*.sbom.*` 的组件） | warn |

> 规则只约束"真正提供外部依赖/SBOM"的组件，避免对 meta 与纯安装类组件
> 产生无意义告警。

## Python 组件可配置项

变量的单一来源是 [`buildpacks/paketo/variables.toml`](../../../buildpacks/paketo/variables.toml)，
新增或修改变量时只改那里，CI 会校验脚本引用与登记表一致。

常用示例（应用描述文件里声明）：

```yaml
env:
  - name: BP_CPYTHON_VERSION
    value: "3.11"
  - name: UV_PYTHON_INSTALL_MIRROR
    value: "https://your-mirror/python-build-standalone/releases/download"
  - name: BP_PIP_FIND_LINKS
    value: "/workspace/pkgs"
  - name: UV_NO_INDEX
    value: "1"
```
