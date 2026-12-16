# just 调用速查

> 怎么敲命令看本页；为什么这样设计（具名参数 = 顶层变量覆盖）见
> [PRT-003-subproject-contract.md](../design/base/protocol/PRT-003-subproject-contract.md) §一·五。
> 下文所有命令都以**仓库根**为起点，`cd` 到对应目录后执行。

## 一、入口

| 入口 | 执行位置 | 命令 |
|---|---|---|
| 仓库根 | 任意目录 | `just <recipe>` |
| offline-paketo-bk | `project/offline-paketo-bk` | `just <recipe>` |
| offline-paketo | `project/offline-paketo` | `just <recipe>` |
| 任意位置指定入口 | 任意目录 | `just --justfile <绝对路径>/project/offline-paketo-bk/justfile <recipe>` |

根的 `just` 能拿到全部基座能力（物料、工具、门禁、测试）；子项目的 `just` 只管
本项目镜像与打包。

## 二、两种等价写法

```console
$ just variant=distroless builder                  # 具名参数：写在 recipe 名之前
$ BKS_BUILDER_VARIANT=distroless just builder      # 环境变量兜底
$ just builder                                     # 全部走默认值
```

**铁律：`key=value` 必须写在 recipe 名之前。** 写在后面不会被当作参数：

```console
$ just builder platform=linux-arm64
  ✗ 具名参数要写在 recipe 名之前：just <name>=<value> builder
    写在后面的 platform=linux-arm64 会被 just 当成第二个 recipe 名。
    可用的 <name> 见 just --list 中 builder 的注释；也可用环境变量兜底。
```

原因：`just` 没有「recipe 后接具名参数」这种语法，recipe 之后的每个 token 都被当成
**另一个 recipe 名**。

## 三、`--list` 里的 `*args` 是什么

零参 recipe 都显示成 `builder *args`。这个 `*args` 只用于兜底报错（上面那段提示），
**不是让你传位置参数**；不传时它静默跳过。

少数 recipe 的 `*args` / `*asset-ids` 是真透传，把子命令原样交给脚本，例如：

```bash
just fetch lifecycle            # 物料 id
just lock uv                    # 物料 id
just plan --target arm64-debian-gnu   # cnb pipeline plan 的参数（默认展开全部 target）
just fixtures pack single       # 转子项目 fixtures/justfile
just test-python-matrix py-sdist  # 转子项目矩阵脚本
```

## 四、参数对照

| 具名参数 | 环境变量 | 默认 | 作用 |
|---|---|---|---|
| `platform` | `CNBX_PLATFORM`（其次 `PLATFORM`） | 宿主架构 | `linux-amd64` / `linux-arm64`，也接受 `linux/arm64` |
| `registry` | `REGISTRY` | `localhost` | 镜像仓库前缀 |
| `variant` | `BKS_BUILDER_VARIANT` | `debian` | builder 变体 `debian` / `distroless` |
| `libc` | `BKS_BUILDER_LIBC` | `gnu` | builder libc |
| `component` | `BKS_COMPONENT` | `pind` | runtime sidecar `pind` / `dind` |
| `runtime_variant` | `BKS_RUNTIME_VARIANT` | `debian` | runtime 变体 |
| `export_mode` | `BKS_TEST_EXPORT` | `layout` | `layout` / `daemon` |
| `src` | `S_MART_SRC` | 项目夹具目录 | 打包源目录 |
| `out` | `S_MART_OUT` | `dist/<platform>` | 产物目录 |
| `wheels` | `BKS_WHEELS_DIR` | 空 | 离线构建的本地 wheel 目录（`build-offline`/`package-offline` 必填） |
| `app` | `BKS_APP` | 项目夹具 | 测试用应用目录 |
| `deliver_version` | `BKS_DELIVER_VERSION` | `dev` | 交付包版本号 |
| `allow_missing` | `BKS_DELIVER_ALLOW_MISSING` | `false` | `true` 时容忍缺失的 runtime 归档 |
| `prune_mode` | `BKS_CACHE_PRUNE` | `default` | `default` / `deps` / `all` |

不常用但同样可覆盖的项：

| 具名参数 | 环境变量 | 默认 | 作用 |
|---|---|---|---|
| `network` | `BKS_CONTAINER_NETWORK` | 空 | 构建容器网络；`host` 可访问宿主机内网镜像源 |
| `cache_dir` | `BKS_CACHE_HOST_DIR` | `.cache/project/offline-paketo-bk/cache` | 跨构建缓存宿主目录，挂到 `/layers/cache` |
| `runtimes` | `BKS_RUNTIME_HOST_DIR` | 空 | 运行时 SDK 宿主目录，挂到 `/cnb/share/runtimes`（禁止打进镜像） |
| `builder_user` | `BKS_BUILDER_USER` | `1000:1000` | 构建容器运行用户 |
| `builder_userns` | `BKS_BUILDER_USERNS` | `keep-id` | 构建容器 user namespace |
| `packaging_version` | `BKS_PACKAGING_VERSION` | `v2` | 包协议：`v1`（`<module>.tgz`）/ `v2`（`<group>.tar` + `artifact.json`） |

变量名与默认值的唯一来源是两个子项目 justfile 的顶层变量定义；本表只是镜像。
没有对应具名参数的变量（`BKS_BUILD_ENV`、`BKS_MODULES`、`BKS_EXTRA_BUILD_ENV`、
`BKS_CONTAINER_MOUNTS`、`BKS_PACKAGE_LOG`、`BUILDER_IMAGE` 等）只能走环境变量，
清单见 [USE-001-packaging.md](../../project/offline-paketo-bk/docs/USE-001-packaging.md)。

## 五、常用命令

### 构建镜像（一次）

```bash
cd project/offline-paketo-bk
just builder                                        # debian
just variant=distroless builder                      # distroless
just platform=linux-arm64 builder                    # 换目标平台
```

`builder` 内部把具名参数折算成 target id（`<arch>-<variant>-<libc>`）再
`pipeline run --target … --until builder@…`，所以换平台/变体不用改 justfile。

### 打包应用（每次）

```bash
cd project/offline-paketo-bk
just package                                         # 默认夹具 fixtures/single
just src=/path/to/app package                        # 指定应用目录
just src=/path/to/app out=/tmp/out package           # 指定产物目录
```

### 生产 runtime sidecar（只有 offline-paketo 有）

```bash
cd project/offline-paketo
just runtime                                        # pind + debian
just component=dind runtime_variant=distroless runtime
```

产物是镜像、`bundle/<platform>/images/runtime-<component>-<variant>.tar`
与同名 `.sha256`，全部由流水线产出（不再有单独的构建脚本）。

### 真离线打包

```bash
cd project/offline-paketo-bk
just src=/path/to/pkg wheels=/path/to/pkg/pkgs package-offline
```

`build-offline` 与 `package-offline` 的区别只在缓存隔离：`build-offline` 用测试缓存，
`package-offline` 用生产缓存。

### 测试

```bash
cd project/offline-paketo-bk
just test-quick                                      # 快速打包验证
just test-runtime                                    # pind + debian + debian + layout
just component=dind runtime_variant=distroless test-runtime
just test-python-matrix py-sdist                     # Python 矩阵，单个夹具
```

### 交付

```bash
cd project/offline-paketo-bk
just deliver_version=1.0.0 variant=distroless deliver
```

### 门禁（三层，按需要什么就跑什么）

```bash
just check         # check 层：结构 + 单测 + 文档 + 参数约定 + 配置自检；不需要 bundle
just ci            # 本地门禁：lint + check（提交前跑这个）
just ci-full       # 全量回归：ci + 宿主物料 + arm64 工具/物料/计划（需要 bundle）
```

`ci-full` 的 arm64 部分可以单独跑（用 platform 参数切平台）：

```bash
just platform=linux-arm64 tools    # 交叉编译 arm64 的 cnb / bksmartpacker
just platform=linux-arm64 verify   # 校验 bundle/linux-arm64 的物料
just platform=linux-arm64 plan     # 每个子项目生成一次 arm64 计划（只展开，不执行）
```

GitHub workflow 只跑 `just check` 加两个 golangci-lint action：它不下载物料，
所以物料校验、arm64 回归只能在本地做。

### 缓存

```bash
just --justfile project/offline-paketo-bk/justfile cache-size
just --justfile project/offline-paketo-bk/justfile prune_mode=all cache-prune
```

## 六、查参数与预演

```bash
cd project/offline-paketo-bk
just --list                    # 每个 recipe 的最后一行注释就是用法
just --evaluate                # 打印所有变量的最终取值（含默认值与环境变量来源）
just --dry-run package         # 只打印将要执行的命令，不执行
```

## 七、根入口的转发特例

`just test-bk-*` 是把 `key=value` 原样转到子项目 recipe 名之前：

```bash
just test-bk-runtime component=dind
BKS_COMPONENT=dind just test-bk-runtime                 # 等价
```

限制：转发不做引号保留，值里不要带空格。
