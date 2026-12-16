# Learn-cnb-paketo

CNB（Cloud Native Buildpacks）/ Paketo 离线构建的沉淀仓库。

面向**内网 / 离线**构建：构建机无法访问公网制品源、也没有 registry 凭据，需先把
lifecycle、buildpack、运行时工具固化为离线物料（`assets.toml` + `assets.lock.toml`），
再用自研 `cnb` 编排本地构建，产出 CNB builder 镜像或蓝鲸 `s-mart` 包；运行时支持
host / pind / dind，默认非 root。

---

## 核心概念

| 概念 | 说明 |
|---|---|
| `cnb` | 仓库自研的 Go 工具：物料、pipeline、check、image、lifecycle 的统一入口 |
| `bksmartpacker` | 蓝鲸 SmartPackage 打包器（fork）：读 `app_desc.yaml`，产出 `s-mart.tar.gz` |
| `offline-paketo` | 子项目：纯 CNB 离线 builder（base / builder / runtime） |
| `offline-paketo-bk` | 子项目：在 builder 之上增加蓝鲸契约，产出 `s-mart` |
| `buildpacks/paketo` | 仓库级自研 buildpack（go / node / python / procfile） |
| 物料 | `assets.toml` 声明版本与 URL，`assets.lock.toml` 固定哈希，下载解压到 `bundle/` |
| 三态幂等 | 归档存在 / 哈希匹配 / 解压标记匹配，三者独立判断 |

两种产物：

```text
offline-paketo      → localhost/offline-paketo/{base,builder,runtime-*}:<arch>-<variant>
offline-paketo-bk   → s-mart.tar.gz（应用层）
```

构建与打包是两条独立生命周期：

```text
构建 builder（一次）      project/offline-paketo-bk     just builder
构建 runtime sidecar      project/offline-paketo        just runtime
打包应用（每次）          project/offline-paketo-bk     just src=<app> package
```

---

## 快速开始

前置：Go、podman（或 docker）、just。Debian 13 上的安装与启动见 [GUD-013-runtime-setup.md](docs/guides/GUD-013-runtime-setup.md)（或 `bash /home/debi/IdeaProjects/Learn-cnb-paketo/script/setup-runtime.sh`）。

```bash
just                  # 列出全部配方（每个 recipe 的最后一行注释就是用法）
just tools            # 编译 cnb / bksmartpacker
just check            # 门禁：lint + 单测 + 文档 + 参数约定 + 结构自检
```

> 命令怎么敲（入口、具名参数与环境变量的对照、参数表、自查）见
> [GUD-012-just-invocation.md](docs/guides/GUD-012-just-invocation.md)。

构建 builder：

```bash
cd project/offline-paketo-bk
just builder                        # debian builder（默认）
just variant=distroless builder     # distroless builder（具名参数）
```

> `just` 的具名参数是**顶层变量覆盖**，必须写在 recipe 名之前；
> 环境变量兜底等效：`BKS_BUILDER_VARIANT=distroless just builder`。
> `just builder variant=distroless` 是错写法——它会被 just 当成第二个 recipe 名。
> 规则见 [PRT-003-subproject-contract.md](docs/design/base/protocol/PRT-003-subproject-contract.md) §一·五，
> 速查见 [GUD-012-just-invocation.md](docs/guides/GUD-012-just-invocation.md)。

打包一个应用：

```bash
just src=/path/to/app package   # 打包任意应用（复用已有 builder）
just package                    # 使用默认 fixtures/single
```

交付包里直接用 `bksmartpacker`（不依赖 justfile）：

```bash
./bin/cnb-linux-amd64 image load --archive images/images-amd64-debian.tar
./bin/bksmartpacker-linux-amd64 \
  --src /path/to/app \
  --builder-image localhost/offline-paketo-bk/builder:amd64-debian-gnu \
  --dest ./s-mart.tar.gz
```

上面的示例是 amd64；arm64 用同一份交付包里的 `bksmartpacker-linux-arm64`、
`images-<arch>-debian.tar` 与 `builder:arm64-debian-gnu`（工具二进制按宿主架构选）。

详见 [`docs/guides/binaries/GUD-002-bksmartpacker.md`](docs/guides/binaries/GUD-002-bksmartpacker.md)。

测试 runtime：

具名参数：`component`(pind|dind) `runtime_variant`(debian|distroless)
`variant`(builder 变体) `export_mode`(layout|daemon) `app`。

```bash
just test-runtime                                            # pind + debian + debian + layout
just component=dind runtime_variant=distroless export_mode=daemon test-runtime
```

对外交付构建方案：

```bash
just deliver                                          # dev + debian
just deliver_version=1.0.0 variant=distroless deliver
```

---

## 常用工作流

> `just builder / package / test-runtime / deliver` 需在 `project/offline-paketo-bk` 下执行。

```text
1. 准备物料      just fetch
2. 静态检查      just check
3. 构建 builder   just builder | just variant=distroless builder
4. 打包应用       just src=<app> package
5. 测试 runtime   just component=dind runtime_variant=distroless test-runtime
6. 交付           just deliver_version=1.0.0 variant=distroless deliver
```

切架构：

```bash
PLATFORM=linux-arm64 just fetch
cd project/offline-paketo-bk && PLATFORM=linux-arm64 just builder   # 需要 arm64 宿主或 qemu
cd project/offline-paketo-bk && PLATFORM=linux-arm64 just test-node-matrix
```

`PLATFORM` 与 `CNBX_PLATFORM` 等价（`linux-arm64` 或 `linux/arm64` 都接受）；测试脚本同样认这两个变量。

环境变量（`just` 会自动加载根目录 `.env`）：

```bash
cp .env.example .env   # 复制后按需修改
```

`.env.example` 支持：

| 变量 | 含义 |
|---|---|
| `PROXY_URL` | 下载代理（`http://127.0.0.1:7890`） |
| `PLATFORM` | 默认目标平台（`linux-amd64` / `linux-arm64`） |
| `GH_MIRROR` | GitHub 发布镜像前缀 |
| `BP_GO_MIRROR` | Go SDK 下载源 |

优先级：

```text
命令行 > 环境变量 > .env
```

---

## 仓库结构

```text
Learn-cnb-paketo/
├── project/
│   ├── assets.toml / assets.lock.toml   # 物料声明与锁
│   ├── build-vars.toml                  # 构建变量注册表
│   ├── offline-paketo/                  # 纯 CNB 离线 builder
│   │   ├── pipeline.toml                # 流水线（base/builder/runtime）
│   │   ├── justfile                     # builder / runtime / fetch / verify
│   │   ├── docker/
│   │   │   ├── common/                  # order.toml / lifecycle-entrypoint.sh
│   │   │   ├── runtime/                 # managed runtime 脚本
│   │   │   └── variants/{debian,distroless}/  # base/builder/runtime Dockerfile
│   │   ├── tests/                       # runtime 镜像测试
│   │   └── fixtures/                    # 测试应用
│   └── offline-paketo-bk/               # 蓝鲸 SmartPackage
│       ├── pipeline.toml                # 流水线（base/builder）
│       ├── justfile                     # builder / smart / test-runtime / deliver
│       ├── docker/
│       │   ├── common/                  # order.toml / lifecycle-entrypoint.sh
│       │   ├── runtime/load.sh          # 消费生产者 runtime
│       │   └── variants/{debian,distroless}/  # base/builder Dockerfile
│       ├── scripts/deliver.sh           # 生成 BK 构建方案交付包
│       ├── fixtures/                    # BK 结构测试项目
│       ├── tests/                       # managed runtime 测试
│       └── dist/                        # s-mart 产物（不入库）
├── buildpacks/paketo/                   # 自研 buildpack
├── bundle/                              # 物料下载解压目录（构建产物，不入库）
├── script/
│   ├── tools/cnb/                       # cnb 源码
│   ├── tools/bksmartpacker_v3/          # bksmartpacker 源码（fork）
│   └── bin/                             # 编译产物
├── test/                                # contract / e2e / fixtures
├── docs/                                # design / guides / ai / proposals / archive
└── .github/workflows/ci.yml
```

---

## 文档导航

### 使用

- [README.md](project/offline-paketo-bk/docs/README.md) — 构建 builder / 打包应用 / 测试 runtime
- [USE-001-packaging.md](project/offline-paketo-bk/docs/USE-001-packaging.md) — 打包协议、环境变量与参数
- [docs/guides/binaries/](docs/guides/binaries/) — cnb / bksmartpacker 命令参考
- [GUD-002-bksmartpacker.md](docs/guides/binaries/GUD-002-bksmartpacker.md) — bksmartpacker 用法（含交付包内直接使用）

### 概念

- [DES-001-architecture.md](docs/design/base/DES-001-architecture.md) — 架构与两条案例流程
- [DES-027-concepts.md](docs/design/runtime/DES-027-concepts.md) — 运行时：概念、拓扑、导出、singleton

### 更多索引

- [README.md](docs/design/README.md) — 完整设计索引（base / runtime / components / projects）
- [AI-001-agents.md](docs/ai/AI-001-agents.md) — AI 代理入口
