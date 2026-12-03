# 构建缓存布局

> 状态：**当前实现**。
> 本文说明 `BKS_CACHE_HOST_DIR` 下的目录结构、键规则、各语言写入什么、如何配置。
> 构建流程本身见 [architecture.md](architecture.md) 与 [pipeline.md](pipeline.md)。

## 1. 硬性约束

以下十条是设计约束，实现必须满足；改动前先对照。

```text
C1  target 键 = <os>-<arch>-<libc>，如 linux-amd64-gnu
    宿主架构、QEMU、builder 架构都不进入键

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
    │   └── pymirror/
    │       └── local-<hash>/     # 本地分发文件（扁平，见下）
    │           ├── <wheel>.whl
    │           ├── <sdist>.tar.gz
    │           ├── .layout       # 布局标识，当前为 flat
    │           └── .manifest     # 文件名:大小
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

go-dist 取 SDK 的顺序固定：

```text
1 /cnb/runtimes/go/<version>（挂载的本地运行时，允许 1.21 匹配 1.21.0）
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

node-engine 优先用挂载的 `/cnb/runtimes/node/<version>/`，否则用 fnm 在
`targets/<t>/node` 里安装；命中时打印 `cache hit`。

npm-install 按锁文件选择包管理器（pnpm / yarn / npm），依赖装进
`node_modules` 层，缓存留在 `targets/<t>/npm`，层不软链到 cache（C4）。

### 3.3 Python

| 目录 | 写入者 | 说明 |
|---|---|---|
| `targets/<t>/python/install/` | cpython（`uv python install`） | 解释器，目录名带版本与平台 |
| `targets/<t>/python/uv/` | pip-install（`UV_CACHE_DIR`） | uv 自管，不解析 |
| `targets/<t>/python/sdists-v11/` | uv | sdist 构建桶，uv 版本化 |
| `targets/<t>/pymirror/local-<hash>/` | bksmartpacker | 本地 wheel / sdist |

**解释器**

```text
1 /cnb/runtimes/python/<version>/
2 targets/<t>/python/install/，但必须版本匹配（sys.version_info 比对）
3 uv python install，超时 CPYTHON_INSTALL_TIMEOUT（默认 600s）
```

版本不符不会静默降级：打印实际缓存版本后重新安装。命中后把解释器树
`cp -a` 进层，venv 的软链才不会随 subPath 失效。

**依赖**

```text
UV_CACHE_DIR = targets/<t>/python/uv
venv         在 pip-install 层内（site-packages/venv）
find-links   BP_PIP_FIND_LINKS（用户） / BKS_PY_WHEELS_ROOT（平台注入）
```

源码包需要的构建后端（setuptools、wheel）随 builder 提供
（`pip-install/bootstrap/`），不要求使用方准备。

**pymirror**

目录结构见第 2 节。要点：wheel 与 sdist 平铺，不按 tag 分类，uv 自行按
tag 选轮。

```text
hash = sha256(排序后的「文件名:内容 sha256」)[:12]
```

只依赖文件名与内容：同一批文件换个源目录布局仍命中同一目录。
`.layout` 或 `.manifest` 不一致、文件缺失或大小不符时整目录重建。
同名不同路径的文件直接报错，不静默覆盖。

写入遵守 C9：先写 `pymirror/.tmp-<hash>-<随机>`，写完 `.layout` 与 `.manifest`
后整体 rename 到 `local-<hash>`。所以最终路径要么不存在、要么内容完整，
并发构建不会读到半成品。目标目录已存在但校验不通过时，先 rename 成
`.stale-*` 再替换；中断遗留的 `.tmp-*` 超过一小时会在下次 staging 时回收。

## 4. 配置

### 4.1 宿主侧

| 变量 | 默认 | 作用 |
|---|---|---|
| `BKS_CACHE_HOST_DIR` | `<repo>/.cache/cnb-cache` | 缓存根；just 打包、测试、手工调用统一用它 |
| `BKS_RUNTIME_HOST_DIR` | 空 | 挂载本地运行时到 `/cnb/runtimes`，离线优先 |
| `BKS_WHEELS_DIR` | 空 | 本地 wheel / sdist 输入目录 |

### 4.2 容器侧

| 变量 | 来源 | 作用 |
|---|---|---|
| `CNB_CACHE_DIR` | 平台注入，默认 `/layers/cache` | buildpack 侧的缓存根 |
| `BKS_PY_WHEELS_ROOT` | 平台注入 | 指向 `pymirror/local-<hash>`，扁平单目录 |

### 4.3 buildpack 变量

| 变量 | 组件 | 作用 |
|---|---|---|
| `BP_GO_VERSION` / `BP_GO_MIRROR` | go-dist | SDK 版本与下载源 |
| `BP_CPYTHON_VERSION` | cpython | 解释器版本（`runtime.txt` 亦可） |
| `CPYTHON_INSTALL_TIMEOUT` | cpython | 下载超时，默认 600s |
| `BP_PIP_FIND_LINKS` | pip-install | 本地分发目录（空格分隔） |
| `UV_NO_INDEX` / `UV_*` | pip-install | 离线安装与 uv 行为 |
| `NPM_CONFIG_REGISTRY` | npm-install | 包源 |

变量登记以 [`buildpacks/paketo/variables.toml`](../../../buildpacks/paketo/variables.toml)
为单一事实来源，CI 校验脚本引用与登记一致。

### 4.4 测试隔离

测试可显式覆盖缓存根，避免污染生产缓存：

```bash
BKS_CACHE_HOST_DIR=/tmp/cnb-cache-<case> bash test/python-matrix.sh
```

覆盖后不再有其他默认目录回退（C2）。

## 5. 清理

按 C10，清理由使用方负责：

```text
pymirror/local-*       纯派生物，可整删，下次构建按 BKS_WHEELS_DIR 重建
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
