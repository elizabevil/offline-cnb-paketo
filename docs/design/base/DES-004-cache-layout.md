# 构建缓存布局

> 状态：**当前实现**。
> 本文说明 `BKS_CACHE_HOST_DIR` 下的目录结构、键规则、各语言写入什么、如何配置。
> 构建流程本身见 [DES-001-architecture.md](DES-001-architecture.md) 与 [DES-012-pipeline.md](DES-012-pipeline.md)。

## 1. 硬性约束

以下十条是设计约束，实现必须满足；改动前先对照。

```text
C1  target 键 = <os>-<arch>-<libc>，如 linux-arm64-gnu
    <arch> 取自 builder 镜像架构（工具链要在壳里跑，必须与壳同架构）
    键只有这三段，不因宿主架构或 QEMU 模拟多出维度

C2  缓存根只有一个：宿主 BKS_CACHE_HOST_DIR，容器内挂到 /layers/cache
    其它路径都由它派生，不设第二个默认目录

C3  跨 target 共享只允许与架构无关的内容（go module / go build）
    二进制资产一律落在 targets/<target>/ 下

C4  launch 层必须自包含：解释器与依赖要拷进层，不得软链到 cache
    cache 不进产物镜像

C5  缓存里不存凭据：token、账号、密码都经环境变量或 secret 注入

C6  不解析第三方缓存的内部布局（uv、npm、fnm），只创建目录并指环境变量

C7  不维护第二套包缓存：pip 的 http-v2 / wheels 不复制、不解析

C8  命中判定 = 标记 + 内容校验，二者都通过才算命中

C9  自管目录写入用「临时目录 → rename」；中断不能留下被当成有效的内容

C10 不做自动清理：没有 prune / LRU / TTL / 按大小清理，清理由使用方负责

C11 并发交给工具自身（go、uv、npm 都有锁与原子写），不额外加全局锁
```

## 2. 推荐目录

```text
$BKS_CACHE_HOST_DIR/
├── shared/                       # 跨 target 共用
│   ├── gomod/                    # GOMODCACHE
│   └── gocache/                  # GOCACHE
│
└── targets/
    ├── linux-amd64-gnu/
    │   ├── go/
    │   │   ├── download/         # SDK 压缩包（按文件名）
    │   │   └── sdk/go<version>/  # 解压后的 Go SDK
    │   ├── node/                 # fnm 安装目录（node-versions/*/installation）
    │   ├── npm/                  # npm_config_cache
    │   ├── python/
    │   │   ├── install/          # 解释器
    │   │   │   ├── cpython-3.11.10-linux-x86_64-gnu/
    │   │   │   └── cpython-3.11-linux-x86_64-gnu/   # uv 生成的别名目录
    │   │   ├── uv/               # UV_CACHE_DIR，uv 自管
    │   │   └── sdists-v11/       # uv 内部桶，版本化
    │   └── (无 pymirror)          # 本地 wheel 目录只读挂载，不进缓存
    └── linux-arm64-gnu/          # 同上，独立一份
```

规则：

```text
shared/          内容与架构无关，多 target 共用
targets/<t>/     二进制资产，按 target 隔离，不跨架构复用
不设 projects/   缓存不按项目隔离
不设 builds/     单次构建的临时状态放 workspace
```

不采用 `target-first` 作为唯一分层，是因为 `shared/`（go module 等）跨 target
存在，混在一层会让清理边界变得模糊。

### 2.1 target 的来源

```text
<arch>  builder 镜像架构（bksmartpacker image inspect）
<libc>  builder 镜像 ENV 的 BP_BUILDER_LIBC
          ↓
bksmartpacker 算 linux-<arch>-<libc>，写进 platform env 的 CNBX_CACHE_TARGET
          ↓
buildpack 的 cache_target() 直接采用；未下发时才本地兜底（容器内 uname -m + 探测 libc）
```

target 是 **builder 镜像的属性**，不由宿主架构或 `--platform` 决定。`--platform`
只写 `CNB_TARGET_*`（目标平台声明），与 target 不一致时按交叉编译处理（只告警）。

按来源区分而不是按账号：同一来源共用、不同来源分开，`source-id` 取来源地址的
`sha256(...)[:12]`。本地 wheel 不使用 source-id，而用内容 hash（`local-<hash>`）。

## 3. 各语言缓存

### 3.1 Go

| 目录 | 写入者 | 键 |
|---|---|---|
| `targets/<t>/go/download/` | go-dist | 压缩包文件名 |
| `targets/<t>/go/sdk/go<version>/` | go-dist | 版本号 |
| `shared/gomod/` | go-build | 模块路径 + 校验和 |
| `shared/gocache/` | go-build | Go 自身按编译参数 |

`<t>` 是唯一的缓存 target `linux-<arch>-<libc>`，`<arch>` 取自 builder 镜像架构。
工具链（Go SDK）在壳里跑，必须与壳同架构；产物架构由构建命令（`GOARCH`/`GOOS`）决定。

go-dist 取 SDK 的顺序固定：

```text
1 /cnb/share/runtimes/go/<version>（挂载的本地运行时，允许 1.21 匹配 1.21.0）
2 targets/<t>/go/sdk/go<version>
3 下载 BP_GO_MIRROR，兜底 go.dev
```

解压遵守 C9：先落到临时目录，成功后 `mv` 到 `sdk/go<version>`。

版本来源：`BP_GO_VERSION` > `go.mod` 的 `go` 指令 > 默认版本。

go-build 设置 `GOMODCACHE=shared/gomod`、`GOCACHE=shared/gocache`，
所以跨 target、跨项目共用；Go 自身保证并发与原子性（C11）。

### 3.2 Node

| 目录 | 写入者 | 说明 |
|---|---|---|
| `targets/<t>/node/` | node-engine（fnm `--fnm-dir`） | `node-versions/<v>/installation/bin/node` |
| `targets/<t>/npm/` | npm-install（`npm_config_cache`） | 包 tarball 与索引缓存 |

node-engine 优先用挂载的 `/cnb/share/runtimes/node/<version>/`，否则用 fnm 在
`targets/<t>/node` 里安装；命中时打印 `cache hit`。

npm-install 按锁文件选择包管理器（pnpm / yarn / npm），依赖装进
`node_modules` 层，缓存留在 `targets/<t>/npm`，层不软链到 cache（C4）。

### 3.3 Python

| 目录 | 写入者 | 说明 |
|---|---|---|
| `targets/<t>/python/install/` | cpython（`uv python install`） | 解释器，目录名带版本与平台 |
| `targets/<t>/python/uv/` | cpython 与 pip-install（`UV_CACHE_DIR`，由 `common/uv.sh` 统一给出） | uv 自管，不解析 |
| `targets/<t>/python/sdists-v11/` | uv | sdist 构建桶，uv 版本化 |

**解释器**

```text
1 /cnb/share/runtimes/python/<version>/
2 targets/<t>/python/install/，但必须版本匹配（sys.version_info 比对）
3 uv python install，超时 CPYTHON_INSTALL_TIMEOUT（默认 600s）
```

版本不符不会静默降级：打印实际缓存版本后重新安装。命中后把解释器树
`cp -a` 进层，venv 的软链才不会随 subPath 失效。

**层缓存的实际行为**

lifecycle 顺序与官方一致：`detect → analyze → restore → build → export`。
`cache = true` 的层由 exporter 写成 `<cache>/committed/<sha256>.tar`，由 restorer
在下一轮解回 `/layers`。

两层的取舍不同：

| 层 | cache | 理由 |
|---|---|---|
| `cpython:python` | `true` | 解释器跨应用共享；层内 `.python-version` 版本戳保证换版本时重建（保留 `env/`、`profile.d/`） |
| `pip-install:site-packages` | `false` | 层内是应用私有依赖；若复用会把上一个应用的 venv 带进本应用 |

`pip-install` 层的缓存价值由 uv 自己的缓存提供（`targets/<t>/python/uv`），
不依赖 lifecycle 的层缓存。

**依赖**

```text
UV_CACHE_DIR = targets/<t>/python/uv
venv         在 pip-install 层内（site-packages/venv）
find-links   BP_PIP_FIND_LINKS（用户） / BKS_PY_WHEELS_ROOT（平台注入）
构建后端     解释器自带 ensurepip/_bundled + 物料 /cnb/share/python/backends/<name>/<version>/
```

源码包需要的构建后端分两路，都会被自动追加为 find-links，不要求使用方准备：

- `setuptools`：跟随解释器，取自 CPython 发行版自带的 `ensurepip/_bundled`，
  本项目不额外维护版本
- 解释器不自带的后端（`poetry-core`）：由 `assets.toml` 物料化，
  镜像内铺成 `/cnb/share/python/backends/poetry-core/<version>/`，逐目录追加

**本地 wheel 目录**

`BKS_WHEELS_DIR` 是**输入**，不是缓存：bksmartpacker 校验目录存在后，把它只读挂载
到构建容器的 `/cnb/share/wheels`，注入 `BKS_PY_WHEELS_ROOT`；pip-install 把它作为
find-links 使用。目录内容不进缓存、不做哈希、不做复制。

包的去重由 uv 缓存负责：同一批 wheel 被装进不同项目时，uv 从自己的缓存里取，
不会重复下载。索引里没有的私有包才需要用这个目录提供文件。

## 4. 配置

### 4.1 宿主侧

| 变量 | 默认 | 作用 |
|---|---|---|
| `BKS_CACHE_HOST_DIR` | `<repo>/.cache/cnb-cache` | 缓存根；just 打包、测试、手工调用统一用它 |
| `BKS_RUNTIME_HOST_DIR` | 空 | 挂载本地运行时到 `/cnb/share/runtimes`，离线优先 |
| `BKS_WHEELS_DIR` | 空 | 本地 wheel / sdist 输入目录 |

### 4.2 容器侧

| 变量 | 来源 | 作用 |
|---|---|---|
| `CNB_CACHE_DIR` | 平台注入（bksmartpacker 注入 `/layers/cache`） | buildpack 侧的缓存根 |
| `BKS_PY_WHEELS_ROOT` | 平台注入 | 指向只读挂载的 `/cnb/share/wheels` |

### 4.3 buildpack 变量

| 变量 | 组件 | 作用 |
|---|---|---|
| `BP_GO_VERSION` / `BP_GO_MIRROR` | go-dist | SDK 版本与下载源 |
| `BP_CPYTHON_VERSION` | cpython | 解释器版本（`runtime.txt` 亦可） |
| `CPYTHON_INSTALL_TIMEOUT` | cpython | 下载超时，默认 600s |
| `BP_PIP_FIND_LINKS` | pip-install | 本地分发目录（空格分隔） |
| `UV_NO_INDEX` / `UV_*` | pip-install | 离线安装与 uv 行为 |
| `NPM_CONFIG_REGISTRY` | npm-install | 包源 |

变量登记以 [`project/build-vars.toml`](../../../project/build-vars.toml)
为单一事实来源，CI 校验脚本引用与登记一致。

### 4.4 测试隔离

测试可显式覆盖缓存根，避免污染生产缓存：

```bash
BKS_CACHE_HOST_DIR=/tmp/cnb-cache-<case> \
  bash project/offline-paketo-bk/tests/python/python-matrix.sh
```

覆盖后不再有其他默认目录回退（C2）。

## 5. 清理

按 C10，清理由使用方负责：

```text
python/install/        可删，代价是重新下载解释器
python/uv/             uv 自管，可删，代价是重新下载依赖
shared/gomod、gocache  可删，代价是重新拉模块与重新编译
```

工具不自动清理，也不做旧目录迁移。

## 6. 非目标

- 不引入外部缓存服务
- 不按项目或租户隔离缓存
- 不改变 pipeline 语义
- 不实现缓存清理与旧路径迁移

## 宿主侧 `.cache`（开发/测试）

> 与 `/layers/cache`（构建容器内缓存）是两回事：这里是**宿主仓库工作区**的缓存根，
> 已 gitignore。按 **作用域 × 生命周期** 分层，删除代价决定清理策略。

```
.cache/
├── toolchain/                      # 仓库级 · 可再生（重编/重装）
│   ├── go/{build,mod}/             #   GOCACHE / GOMODCACHE
│   └── uv/                         #   本地解包的 uv（宿主调试用）
├── deps/                           # 仓库级 · 可再生（联网重下）
│   ├── wheels/                     #   测试依赖 wheelhouse（按夹具分子目录）
│   └── upstream/                   #   第三方上游源码（microblog，py-real 用）
├── project/offline-paketo-bk/      # 项目级 · 会话持久（删了首次构建变慢）
│   ├── cache/                      #   BKS_CACHE_HOST_DIR
│   └── matrix-cache/               #   BKS_TEST_CACHE（矩阵隔离）
└── runs/offline-paketo-bk/         # 运行级 · 单次（随时可删）
    ├── out/                        #   S_MART 产物
    ├── logs/                       #   matrix-<lang>.log、package.log、单夹具日志
    └── scratch/                    #   本地调试：临时脚本、模拟 layers
```

| 目录 | 作用域 | 生命周期 | 删除代价 | `cache-prune` |
|---|---|---|---|---|
| `toolchain/` | 仓库级 | 可再生 | 重编 Go 工具 / 重装 uv（分钟级） | 不清理 |
| `deps/` | 仓库级 | 可再生 | 下次运行需联网重下 | `prune_mode=deps` 才清 |
| `project/` | 项目级 | 会话持久 | 首次构建变慢（离线仍可） | `prune_mode=all` 才清 |
| `runs/…/out`、`logs` | 运行级 | 单次 | 无 | 默认清理（日志保留 14 天） |
| `runs/…/scratch` | 本地调试 | 单次 | 无 | 默认清理 |

命令：

```bash
just --justfile project/offline-paketo-bk/justfile cache-size                          # 按层看占用
just --justfile project/offline-paketo-bk/justfile cache-prune                         # 清单次产物/日志/临时
just --justfile project/offline-paketo-bk/justfile prune_mode=deps cache-prune         # 再清依赖
just --justfile project/offline-paketo-bk/justfile prune_mode=all cache-prune          # 全清
```

约定的环境变量名不变（`BKS_TEST_CACHE` / `BKS_TEST_OUT` / `BKS_TEST_LOGS` /
`BKS_TEST_SRC` / `BKS_TEST_WHEELS` / `BKS_CACHE_HOST_DIR` / `BKS_PACKAGE_LOG`），
只把**默认值**指向上述目录；覆盖仍然生效。
