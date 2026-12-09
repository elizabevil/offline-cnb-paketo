# runtime 镜像轻量化：缩小 Debian base 体积

> 状态：**提案**，未实现。
> 阅读提示：文中 `just <recipe>` 均为**目标入口**，当前仓库不存在；当前等价入口是
> `just component=<pind|dind> runtime_variant=<debian|distroless> runtime`（构建 runtime 归档）
> 与 `just images-test`（镜像冒烟）。
> 目标：`runtime-pind` / `runtime-dind` 镜像主要体积来自 Debian base（100MB+），
> 用更轻量的 base 替换，缩小出包体积。

> 范围界定：本提案只针对 **container runtime sidecar**（podman / dockerd）。
> 语言运行时（Python / Node / Go）不在这两个镜像里，其轻量化另论。
> 真实 run image 与 RUNTIME_WORKSPACE 是另一话题，见
> [`PRP-012-run-image-and-pind.md`](PRP-012-run-image-and-pind.md)。

## 1. 现状

当前 runtime 镜像仍以 Debian 为 base：

```dockerfile
# runtime-pind.dockerfile
FROM ${BASE_IMAGE_TAG}                 # Debian trixie-slim
COPY --from=bundle .../podman-linux-<arch>.tar.gz /tmp/
RUN tar -xzf ... --strip-components=1 -C /
COPY --from=runtime runtime-pind-entrypoint.sh /usr/local/bin/

# runtime-dind.dockerfile
FROM ${BASE_IMAGE_TAG}                 # Debian trixie-slim
COPY --from=bundle .../docker/<ver>/docker/ /usr/local/bin/
COPY --from=runtime runtime-dind-entrypoint.sh /usr/local/bin/
```

构建入口：

```text
just runtime-pind-bundle   → bundle/<platform>/images/runtime-pind.tar
just runtime-dind-bundle   → bundle/<platform>/images/runtime-dind.tar
```

产物（实测约 100MB 量级）：

```text
runtime-pind.tar  ~98MB（arm64）/ ~104MB（amd64）
runtime-dind.tar  ~109MB
```

问题：

```text
runtime 出包体积 100MB+，主要来自 Debian base
→ 基础层大
→ 有 glibc/coreutils/apt 等用不到的组件
→ 缩小 base 即可显著降低体积
```

## 2. 目标

```text
缩小 runtime 出包体积：去掉 100MB+ 的 Debian base
```

做法：

```text
FROM scratch 或 distroless/static
+ 静态运行时二进制
+ 最小 shell（busybox）
+ 最小 /etc/passwd 与目录
```

同时保持：

```text
sidecar 可启动 podman system service / dockerd
socket 正常
storage 卷正常
health check 正常
镜像显著变小
```

## 3. 现状依赖分析

base（Debian）当前隐式提供了什么：

| 依赖 | pind | dind | 说明 |
|---|---|---|---|
| glibc | 视 podman 是否全静态 | 视 dockerd/containerd 是否全静态 | 若全静态则不需要 |
| shell（sh） | 需要 | 需要 | entrypoint `#!/bin/sh` + `mkdir` |
| mkdir / chmod | 需要 | 需要 | entrypoint 建目录 |
| /etc/passwd、/etc/group | 需要（rootless 可能需要） | 需要 | 用户/组解析 |
| /tmp、/cnb/work、/cnb/runtime | 需要 | 需要 | 运行时目录 |
| CA 证书 | 可选 | 可选 | 离线 sidecar 不 pull，通常不需要 |
| /etc/resolv.conf | 可选 | 可选 | 无外网场景不需要 |

静态物料现状：

```text
podman-static（mgoltzsche/podman-static）
  → 静态 podman + crun/runc + conmon + fuse-overlayfs + netavark + pasta 等

docker static（download.docker.com/static）
  → dockerd + containerd + runc + docker + docker-proxy + docker-init
```

两者已提供主要二进制，base 的职责只剩「glibc 兜底 + shell + 最小目录」。

## 4. 候选 base 对比

| 方案 | base | 体积 | 风险 | 结论 |
|---|---|---|---|---|
| A | `scratch` + busybox-static + 静态二进制 | 最小 | 二进制若不完全静态会 fail；需自建 /etc/passwd、目录 | 首选（若验证全静态） |
| B | `gcr.io/distroless/static-debian12` + busybox `sh` | 小（glibc 兜底） | 无 shell，需另拷贝 busybox sh | 兜底（二进制非全静态时） |
| C | `alpine`（musl） | 小 | glibc 链接的 podman/dockerd 无法运行 | 排除 |
| D | 保持 Debian trixie-slim | 现状 | 体积大、组件冗余 | 对照 |

## 5. 推荐方案

### 主推：A（scratch + busybox + 静态二进制）

```dockerfile
FROM scratch

# busybox-static：提供 sh / mkdir / chmod
COPY --from=bundle /<arch>/binaries/busybox/<ver>/busybox /bin/busybox
RUN ["/bin/busybox", "sh", "-c", "for c in sh mkdir chmod rm tar; do ln -s /bin/busybox /bin/$c; done"]

# 最小身份
COPY --from=bundle /etc/passwd /etc/passwd
COPY --from=bundle /etc/group  /etc/group

# 静态运行时
COPY --from=bundle /<arch>/binaries/podman-static/<ver>/... /usr/local/bin/
COPY --from=runtime runtime-pind-entrypoint.sh /usr/local/bin/
```

`/etc/passwd` 由物料层预生成（`root:x:0:0` 与运行时用户），不再来自 Debian。

### 兜底：B（distroless/static-debian12）

当 `dockerd` / `podman` 验证发现仍动态链接 glibc：

```dockerfile
FROM gcr.io/distroless/static-debian12
COPY busybox /bin/busybox
# 其余同 A
```

distroless 提供 glibc + CA + /etc/passwd，不提供 shell，因此 busybox 只补 shell。

## 6. 改动点（本提案不实现）

```text
1. 物料：新增 busybox-static 物料（assets.toml + lock）
2. 物料：预生成最小 /etc/passwd、/etc/group
3. Dockerfile：FROM 替换为 scratch 或 distroless-static
4. Dockerfile：entrypoint 工具链改为 busybox
5. entrypoint：确认只依赖 sh/mkdir/rm（已基本满足）
6. justfile：runtime-*-bundle 增加 busybox 物料校验
7. 验证：镜像大小、sidecar 启动、storage、health check
```

## 7. 验证与验收

```text
ldd /usr/local/bin/podman（或 dockerd）→ 是否 not a dynamic executable
podman load runtime-*.tar → sidecar 启动 → socket 出现
podman/docker health check 通过
runtime-pind / runtime-dind 完整构建通过
镜像体积对比（相对 Debian 应明显下降）
```

验收：

```text
runtime OCI 不再 FROM Debian
sidecar 行为不变
镜像体积下降
```

## 8. 语言运行时不能静态（已知约束）

`uv` 安装的 CPython 是 `python-build-standalone` 的 `-gnu` 变体，动态链接 glibc：

```text
.cache/bk-cache-run/python/install/cpython-3.11.10-linux-x86_64-gnu/bin/python3.11
  ldd → libpython3.11.so.1.0, libc.so.6, ld-linux-x86-64.so.2
  file → ELF ... dynamically linked, interpreter /lib64/ld-linux-x86-64.so.2
```

结论：

```text
Python 无法纯静态，必须 glibc base（distroless-static / Debian）
scratch / alpine(musl) 都不适用于 Python
```

因此：

```text
runtime-pind / runtime-dind（sidecar）   → 可走 scratch（不含 Python）
builder / buildpack 运行时（含 Python）  → 必须保留 glibc base
```


## 10. distroless 镜像评估（2026-11-27）

### 10.1 实测体积

| 镜像 | 压缩后 | 解压后 | 内容 |
|---|---|---|---|
| `gcr.io/distroless/static-debian13` | 0.8 MB | 4.9 MB | CA、tzdata、/etc/passwd，无 glibc、无 shell |
| `gcr.io/distroless/base-debian13` | 9.1 MB | 27 MB | glibc、libssl、CA、tzdata、/etc/passwd，无 shell |
| 当前 Debian trixie-slim | 约 30 MB+ | 约 100 MB | 完整用户态、shell、apt |

两者都是多架构，包含 `amd64`、`arm64`。

### 10.2 二进制静态性

已核对：

- `podman-static`：podman、crun、conmon、netavark 均为静态
- `docker`：dockerd、containerd、runc、docker-proxy 均为静态

因此 sidecar 不需要 glibc。

### 10.3 能否满足需求

| 镜像 | runtime-pind | runtime-dind | 结论 |
|---|---|---|---|
| `static-debian13` | **可以**，需补 busybox | **可以**，需补 busybox | 推荐 |
| `base-debian13` | 可以，需补 busybox | 可以，需补 busybox | 兜底 |

共同缺口：**都没有 `/bin/sh`**。

entrypoint 依赖：

```
sh、mkdir、rm、dirname、chmod、exec
```

需要增加 `busybox-static` 并建立 symlink：

```
/bin/sh -> busybox
/bin/mkdir -> busybox
/bin/rm -> busybox
/bin/dirname -> busybox
/bin/chmod -> busybox
```

`/etc/passwd` 已由 distroless 提供 root/nonroot；`/etc/group` 同理。

### 10.4 推荐

**主推：`static-debian13` + busybox-static**

理由：

- 体积最小，且已包含 CA、tzdata、passwd
- sidecar 二进制全静态，不需要 glibc
- 比 scratch 少维护 passwd/CA 目录

**兜底：`base-debian13`**

仅当未来某个 sidecar 二进制变成动态链接时使用；仍比 Debian 小很多。

### 10.5 适用范围

| 用途 | 是否可用 |
|---|---|
| runtime-pind / runtime-dind | 是，需 busybox |
| builder 镜像 | 否，需要 apt/compiler/shell |
| Python/Node 应用运行镜像 | 否，需 glibc、shell、完整用户态 |
| 构建期 buildpack 镜像 | 否 |

### 10.6 仍需验证

- busybox 提供的 `mkdir/rm/dirname/chmod` 是否覆盖 entrypoint 全部用法
- podman/dockerd 是否调用外部 `iptables`、`mount`、`modprobe`、`nsenter`
- rootless 场景下 `/etc/subuid`、`/etc/subgid` 是否需要
- distroless 下 `/tmp`、`/cnb/work` 权限
- arm64 实机验证

### 10.7 风险

- 无 shell、无包管理器，排障困难
- 无 `iptables`/`ip`/`modprobe`，依赖当前 sidecar 启动参数（`--iptables=false`、`--bridge=none`）
- 镜像 tag 需固定 digest，避免漂移
- 外部命令调用未覆盖时会运行期失败


## 11. 目录与测试改造建议

当前结构的问题：

```text
project/offline-paketo/docker/runtime/   # Dockerfile 与 entrypoint
project/offline-paketo-bk/justfile       # 实际的生产构建 recipe
project/offline-paketo-bk/tests/         # runtime 测试混在 BK 测试里
bundle/<platform>/images/runtime-*.tar   # 预构建产物
```

distroless 改造会额外引入：

- distroless base 镜像（离线，必须放 bundle）
- busybox-static（离线）
- 多阶段构建（distroless 没有 shell，不能 `RUN`）

因此现有结构不够。

### 11.1 推荐结构（最小改动）

保留共享 runtime 目录，增加变体与测试：

```text
project/offline-paketo/docker/runtime/
├── runtime-pind.dockerfile              # 现有 Debian 版，保留
├── runtime-dind.dockerfile
├── runtime-pind-distroless.dockerfile   # 新增：多阶段
├── runtime-dind-distroless.dockerfile
├── prep.dockerfile                      # 新增：解包、busybox symlink、目录
├── runtime-pind-entrypoint.sh
├── runtime-dind-entrypoint.sh
├── README.md
└── tests/
    ├── pind.sh
    └── dind.sh
```

bundle 增加：

```text
bundle/<platform>/
├── images/
│   ├── distroless-static-debian13.tar
│   └── distroless-static-debian13.tar.sha256
└── binaries/
    └── busybox-static/<version>/
        ├── busybox
        └── busybox.sha256
```

### 11.2 推荐结构（长期）

把 runtime 从项目目录中抽成共享组件：

```text
components/runtime/
├── justfile
├── docker/
│   ├── pind-debian.dockerfile
│   ├── pind-distroless.dockerfile
│   ├── dind-debian.dockerfile
│   ├── dind-distroless.dockerfile
│   └── prep.dockerfile
├── entrypoint/
│   ├── pind.sh
│   └── dind.sh
├── tests/
│   ├── pind.sh
│   └── dind.sh
└── README.md
```

两个项目只消费 `bundle/<platform>/images/runtime-*.tar`，
不在各自 justfile 里重复构建逻辑。

### 11.3 为什么必须多阶段

distroless 没有 `/bin/sh`，以下写法不可用：

```dockerfile
FROM distroless/static-debian13
RUN tar -xzf ...
RUN chmod +x ...
```

必须：

```dockerfile
FROM debian:trixie-slim AS prep
COPY ... /out
RUN ...                  # 解包、symlink、chmod

FROM distroless/static-debian13
COPY --from=prep /out /
ENTRYPOINT ["/usr/local/bin/runtime-pind-entrypoint"]
```

### 11.4 测试入口

现有 `project/offline-paketo-bk/tests/managed.sh` 可以复用，但应下沉：

```bash
runtime/tests/pind.sh
  - podman load runtime-pind.tar
  - 以 --privileged 启动 sidecar
  - 等待 socket
  - podman -H unix://... info
  - 退出清理

runtime/tests/dind.sh
  - 同上，验证 docker info
```

验收：

```text
runtime-pind / runtime-dind 镜像可构建
socket 在超时内出现
podman/docker info 成功
镜像体积对比
```

### 11.5 建议实施顺序

1. 先把 distroless 与 busybox 作为离线物料放入 bundle
2. 新增 `prep` 阶段与 distroless 变体 Dockerfile，不替换现有 Debian 版
3. 增加 `runtime/tests/*.sh`
4. 本地用 podman 构建并跑 sidecar 测试
5. 通过后再把 producer recipe 从 BK justfile 迁到共享 runtime justfile
6. 最后切换默认 base

不要一开始删除 Debian 版本，保留回退路径。


## 12. 所有中间镜像替换评估

目标扩展为“替换所有中间镜像”，需要区分两类镜像：

| 类别 | 镜像 | 运行期是否需要 shell/apt/编译工具 |
|---|---|---|
| 运行期 sidecar | runtime-pind、runtime-dind | 需要 shell，不需要 apt/compiler |
| 构建期 | builder-base、builder-build | **需要 shell、useradd、包管理、编译工具** |
| 应用运行期 | 平台 run image、s-mart 应用镜像 | 平台维护，不在本项目范围 |
| 测试 | fake-cnb-runner | 已是 scratch |

### 12.1 结论矩阵

| 镜像 | distroless/static | distroless/base | Debian slim | Wolfi/Chainguard |
|---|---|---|---|---|
| runtime-pind | ✅ 推荐 | ✅ 兜底 | ✅ 现状 | 可选 |
| runtime-dind | ✅ 推荐 | ✅ 兜底 | ✅ 现状 | 可选 |
| builder-base | ❌ | ❌ | ✅ 唯一稳妥 | ⚠️ 需 PoC |
| builder-build | ❌ | ❌ | ✅ 继承 base | ⚠️ 需 PoC |
| 应用 run image | 平台决定 | 平台决定 | 平台决定 | 平台决定 |

### 12.2 为什么 builder 不能用 distroless

builder 运行期需要：

```text
/bin/sh             # lifecycle entrypoint、buildpack 脚本
useradd             # 创建 cnb 用户
apt-get             # 构建时安装依赖（当前 base 阶段）
curl                # go-dist 下载 SDK
gcc/g++             # Python sdist 编译（当前缺失，需补）
coreutils           # mkdir/chmod/tar 等
```

distroless：

- 没有 shell
- 没有 apt
- 没有 useradd
- 没有 gcc
- 只有 glibc/CA/tzdata

即使使用 multi-stage 把文件拷进去，也等于重新组装一个 Debian，
体积不会比 `debian:trixie-slim` 小，维护成本更高。

### 12.3 builder 的可选优化

| 方案 | 收益 | 风险 |
|---|---|---|
| 移除未使用的 `unzip` | 小 | 低（需确认无 buildpack 使用） |
| 保留 curl、CA | 必要 | — |
| 增加 gcc/g++ | 体积上升，但支持 sdist | 与“轻量”冲突 |
| 使用 Debian slim 而非 full | 已是现状 | — |
| Wolfi/Chainguard glibc + apk | 可能明显变小 | 需验证 buildpacks、useradd、gcc、离线包 |
| 重写 buildpack 为静态 Go | 可上 distroless | 工作量极大，不建议 |

### 12.4 推荐

1. **runtime-pind / runtime-dind**：`static-debian13` + busybox
2. **builder-base / builder-build**：保留 `debian:trixie-slim`，只做减法
3. **builder 的 gcc/g++**：如果要用 sdist，必须补；这与“轻量”是取舍
4. **应用 run image**：平台范围，不在本项目
5. 如果 builder 必须进一步缩小，单独做 Wolfi PoC，不要和 distroless 混在一起

### 12.5 验收边界

“替换所有中间镜像”应拆成两个目标：

```text
目标 A：runtime sidecar 轻量化 → distroless static
目标 B：builder 轻量化 → Debian slim 减法 / Wolfi PoC
```

两者不能共用同一个 base 方案。


## 13. 目录与切换设计

目标：**组件一个目录，变体一个 Dockerfile，切换只改配置，不改代码。**

### 13.1 目录布局

runtime 生产者（`project/offline-paketo`）：

```text
docker/runtime/
├── pind/
│   ├── debian.dockerfile
│   └── distroless.dockerfile
├── dind/
│   ├── debian.dockerfile
│   └── distroless.dockerfile
├── common/
│   ├── prep.dockerfile
│   ├── runtime-pind-entrypoint.sh
│   └── runtime-dind-entrypoint.sh
└── tests/
    ├── pind-debian.sh
    ├── pind-distroless.sh
    ├── dind-debian.sh
    └── dind-distroless.sh
```

builder（`project/offline-paketo-bk`，项目专属）：

```text
docker/builder/
├── debian/
│   ├── base.dockerfile
│   └── build.dockerfile
├── common/
│   ├── order.toml
│   └── lifecycle-entrypoint.sh
└── tests/
    └── builder-debian.sh
```

未来若增加 Wolfi：

```text
docker/builder/wolfi/base.dockerfile
docker/builder/wolfi/build.dockerfile
```

### 13.2 命名契约

| 对象 | 规则 | 示例 |
|---|---|---|
| Dockerfile | `<component>/<variant>.dockerfile` | `pind/distroless.dockerfile` |
| 本地镜像 | `offline-<component>-<variant>:<arch>` | `offline-runtime-pind-distroless:amd64` |
| bundle 产物 | `<component>-<variant>.tar` | `runtime-pind-distroless.tar` |
| 测试 | `tests/<component>-<variant>.sh` | `tests/pind-distroless.sh` |

### 13.3 切换入口

统一环境变量：

```bash
RUNTIME_VARIANT=distroless
BUILDER_VARIANT=debian
```

使用：

```bash
RUNTIME_VARIANT=distroless just runtime-pind-bundle
RUNTIME_VARIANT=distroless just smart-runtime-pind
BUILDER_VARIANT=debian just build
```

规则：

- 不设置时使用默认值（`debian`）
- 变体不支持时立即报错
- 产物名必须带变体，避免缓存串用

### 13.4 两个项目的边界

| 项目 | 负责 | 不负责 |
|---|---|---|
| `offline-paketo` | runtime 变体构建、测试、产出 bundle | builder |
| `offline-paketo-bk` | builder 变体构建、消费 runtime 产物 | runtime 构建 |
| 共同 | bundle 文件名、sha256、入口契约 | 不共享 justfile/Dockerfile |

BK 只按 `RUNTIME_VARIANT` 选择：

```text
bundle/<platform>/images/runtime-pind-<variant>.tar
```

### 13.5 验收

- 同一命令只改变量即可切换
- 两个变体可同时存在于 bundle
- 切换后镜像 tag 不冲突
- 测试脚本按变体存在
- 默认变体明确、可回退


## 14. 两个项目目录一致性

要求：`offline-paketo` 与 `offline-paketo-bk` 的镜像目录尽量同构，
差异只放在文件内容与 `images.toml`，不要放在路径上。

### 14.1 统一骨架

两个项目都使用：

```text
project/<name>/
├── docker/
│   ├── base/
│   │   └── <variant>.dockerfile
│   ├── builder/
│   │   └── <variant>.dockerfile
│   ├── runtime/
│   │   ├── pind/<variant>.dockerfile
│   │   ├── dind/<variant>.dockerfile
│   │   └── load.sh              # 消费方用
│   ├── common/
│   │   ├── entrypoint.sh
│   │   └── order.toml
│   └── apt-sources/
├── tests/
│   └── images/
│       ├── <component>-<variant>.sh
├── images.toml
├── pipeline.toml
└── justfile
```

### 14.2 差异允许范围

| 项 | 允许不同 |
|---|---|
| Dockerfile 内容 | 是 |
| base 镜像地址 | 是 |
| 安装包列表 | 是 |
| runtime 是生产还是消费 | 是（`images.toml` 的 `mode`） |
| 目录路径 | **否** |
| 文件命名 | **否** |
| 变体名 | **否** |

### 14.3 images.toml

两个项目都放一份，schema 相同：

```toml
[images.runtime-pind]
component = "runtime/pind"
variants = ["debian", "distroless"]
default = "debian"
mode = "produce"   # offline-paketo
# mode = "consume" # offline-paketo-bk

[images.builder]
component = "builder"
variants = ["debian"]
default = "debian"
mode = "produce"
```

`mode=consume` 时，目录仍存在，但只有 `load.sh` / README，没有 Dockerfile。

### 14.4 消费方占位

BK 的 `docker/runtime/`：

```text
runtime/
├── pind/README.md      # 说明由 bundle 提供
├── dind/README.md
└── load.sh             # 按 RUNTIME_VARIANT 加载 bundle
```

这样两个项目的树看起来一致，但职责清晰。

### 14.5 一致性校验

增加一个轻量检查：

```bash
just check-layout
```

检查两个项目：

- `docker/base/`、`docker/builder/`、`docker/runtime/`、`docker/common/` 存在
- `tests/images/` 存在
- `images.toml` 存在
- 变体名集合一致
- 共享文件名一致

不比较文件内容，只比较结构。

### 14.6 迁移步骤

1. 两个项目同时把扁平 Dockerfile 移入 `base/`、`builder/`
2. 更新 `pipeline.toml` 的路径与 checks
3. 新增 `images.toml`
4. 新增 `check-layout`
5. 生产方补 runtime 变体；消费方补 `load.sh`
6. 最后再替换 base


## 15. images.toml 的职责

`images.toml` 只回答四个问题：

1. 有哪些镜像组件
2. 每个组件支持哪些变体
3. 默认变体是哪个
4. 这个项目是生产还是消费

它**不是**物料清单，也不是流水线定义。

### 15.1 记录内容

```toml
schema = 1

[images.runtime-pind]
component = "runtime/pind"
dockerfile = "docker/runtime/pind/{variant}.dockerfile"
variants = ["debian", "distroless"]
default = "debian"
mode = "produce"              # produce | consume
artifact = "runtime-pind-{variant}.tar"
tests = "tests/images/pind-{variant}.sh"
requires = ["podman-static", "busybox-static"]   # 只引用 asset id
```

| 字段 | 作用 |
|---|---|
| `component` | 组件目录，决定相对路径 |
| `dockerfile` | 变体模板，`{variant}` 由切换变量替换 |
| `variants` | 支持的变体集合 |
| `default` | 未指定时的变体 |
| `mode` | `produce` 构建并产出；`consume` 只加载 bundle |
| `artifact` | bundle 产物名模板 |
| `tests` | 对应测试脚本 |
| `requires` | 依赖的 asset id，不写版本 |

### 15.2 不记录内容

| 内容 | 应放在 |
|---|---|
| 二进制/镜像的版本、URL、sha256 | `project/assets.toml` / `assets.lock.toml` |
| 流水线阶段顺序、run 命令 | `pipeline.toml` |
| Dockerfile 的安装包列表 | 对应 Dockerfile |
| 镜像 tag | 由命名契约推导 |
| 凭证、环境变量 | 不入库 |

### 15.3 消费方式

`images.toml` 必须被工具读取，否则会退化成文档。

推荐：

```bash
just image runtime-pind distroless
just image-check
```

- `just image` 读取 `images.toml`，解析 Dockerfile、artifact、tests
- `just image-check` 校验变体是否有 Dockerfile/测试
- `pipeline.toml` 仍使用固定 stage 名，只通过 `RUNTIME_VARIANT` 选择产物

### 15.4 与现有文件的关系

| 文件 | 回答的问题 |
|---|---|
| `assets.toml` | 用哪些物料、什么版本、从哪下载 |
| `images.toml` | 有哪些镜像组件、哪些变体、谁生产/消费 |
| `pipeline.toml` | 按什么顺序执行哪些命令 |
| Dockerfile | 具体怎么构建 |

### 15.5 校验规则

- `default` 必须在 `variants` 中
- `produce` 必须有 `dockerfile` 和 `artifact`
- `consume` 不应要求 Dockerfile
- 每个变体必须有对应测试脚本
- `requires` 中的 asset id 必须存在于 `assets.toml`


## 16. images.toml 字段重设计

结论：需要重新设计，但**不要三层嵌套**。改为平铺的 `[[image]]` 列表，
一行一个组件变体。

### 16.1 为什么不用 `[images.x.variants.y]`

三层表：

```toml
[images.runtime-pind.variants.debian]
```

问题：

- 编辑时要记三层路径
- 新增变体要复制一整段表头
- 工具解析要递归
- 默认值、校验规则分散在两层

### 16.2 平铺结构

```toml
schema = 2

[[image]]
id = "runtime-pind-debian"
component = "runtime/pind"
variant = "debian"
default = true
mode = "produce"
dockerfile = "docker/runtime/pind/debian.dockerfile"
artifact = "runtime-pind-debian.tar"
tests = ["tests/images/pind-debian.sh"]
requires = ["podman-static"]

[[image]]
id = "runtime-pind-distroless"
component = "runtime/pind"
variant = "distroless"
mode = "produce"
dockerfile = "docker/runtime/pind/distroless.dockerfile"
artifact = "runtime-pind-distroless.tar"
tests = ["tests/images/pind-distroless.sh"]
requires = ["podman-static", "busybox-static"]

[[image]]
id = "builder-debian"
component = "builder"
variant = "debian"
default = true
mode = "produce"
dockerfile = "docker/builder/debian/build.dockerfile"
requires = ["lifecycle", "cnb", "buildpacks"]
```

### 16.3 字段

| 字段 | 必填 | 说明 |
|---|---|---|
| `id` | 是 | 唯一标识，也是默认镜像 tag/测试名的基础 |
| `component` | 是 | 组件目录，如 `runtime/pind` |
| `variant` | 是 | 切换名，如 `debian`、`distroless` |
| `default` | 否 | 同 component 内只能有一个 true |
| `mode` | 否 | `produce`（默认）或 `consume` |
| `dockerfile` | produce 必填 | 该变体的 Dockerfile |
| `artifact` | bundle/consume 必填 | bundle 产物名；没有则表示只产本地镜像 |
| `tests` | 否 | 测试脚本列表，默认 `tests/images/<id>.sh` |
| `requires` | 否 | asset id 列表，不写版本 |

### 16.4 推导规则

不写进文件，由工具推导：

```text
本地镜像 tag = offline-<id>:<arch>
bundle 路径  = bundle/<platform>/images/<artifact>
默认测试     = tests/images/<id>.sh
output       = artifact 存在 ? bundle : image
```

因此不需要 `image`、`output` 字段。

### 16.5 consume 示例

```toml
[[image]]
id = "runtime-pind-debian"
component = "runtime/pind"
variant = "debian"
default = true
mode = "consume"
artifact = "runtime-pind-debian.tar"
tests = ["tests/images/pind-debian.sh"]

[[image]]
id = "runtime-pind-distroless"
component = "runtime/pind"
variant = "distroless"
mode = "consume"
artifact = "runtime-pind-distroless.tar"
```

consume 不允许出现 `dockerfile`。

### 16.6 校验

- `id` 唯一
- 同一 `component` 最多一个 `default = true`
- `produce` 必须有 `dockerfile`
- `consume` 禁止 `dockerfile`
- `consume` / `artifact` 必须有 `artifact`
- `requires` 的 id 必须存在于 `assets.toml`
- 每个变体必须有测试（显式或默认推导）
- `variant` 名不能重复

### 16.7 取舍

| 结构 | 可读性 | 重复 | 解析 |
|---|---|---|---|
| 三层嵌套 | 差 | 少 | 复杂 |
| 平铺 `[[image]]` | 好 | 少量重复 | 简单 |
| 每变体一个文件 | 好 | 无 | 文件多 |

当前规模选平铺。


## 17. 实施验证（2026-11-27）

### 17.1 已落地

```text
docker/runtime/pind/debian.dockerfile
docker/runtime/pind/distroless.dockerfile
docker/runtime/dind/debian.dockerfile
docker/runtime/dind/distroless.dockerfile
docker/runtime/common/
```

bundle 增加：

```text
bundle/<platform>/images/distroless-static-debian13.tar
bundle/<platform>/binaries/busybox-static/1.37.0/busybox
```

### 17.2 实测

| 镜像 | Debian | distroless | 结果 |
|---|---|---|---|
| runtime-pind | 210 MB | **98.6 MB** | 启动、socket、`podman info` 通过 |
| runtime-dind | 280 MB | **204 MB** | 启动、socket、`docker info` 通过 |
| pind bundle | 100 MB | **38 MB** | — |
| dind bundle | 104 MB | **76 MB** | — |

验证命令：

```bash
podman --remote --url unix:///tmp/pindtest/run/podman.sock info
docker -H unix:///tmp/dindtest/run/docker.sock info
```

### 17.3 切换

```bash
RUNTIME_VARIANT=distroless just smart-runtime-pind
RUNTIME_VARIANT=distroless just smart-runtime-dind
```

`docker/runtime/load.sh` 按变体加载，并兼容旧 tag。

### 17.4 物料

distroless base 与 busybox 已纳入 `assets.toml`：

```toml
[[asset]]
id = 'busybox-static'
version = '1.37.0'

[[asset]]
id = 'distroless-static'
version = 'debian13'
```

来源：

- busybox：Debian 官方 `.deb`，`unpack.kind = 'deb'`
- distroless：`kind = 'oci'`，由 `skopeo` 拉取并保存为 OCI archive

同步：

```bash
cnb materials fetch busybox-static distroless-static
```

产物路径：

```text
bundle/<platform>/binaries/busybox-static/1.37.0/busybox
bundle/<platform>/binaries/distroless-static/debian13/distroless-static-debian13.tar
```

### 17.5 未完成
- builder 仍为 Debian；distroless 不适用于 builder
- 测试脚本还未按变体拆分到 `tests/images/`
- `just image` 还没有读取 `images.toml` 执行构建

## 9. 风险 / 待确认

```text
podman-static 是否 100% 静态（含 crun/conmon/netavark）
docker static 的 dockerd/containerd 是否 100% 静态
rootless 下 /etc/passwd、subuid/subgid 的最小要求
是否仍需要 CA 证书（offline 侧无 pull，但某些校验可能读）
```

若任一 sidecar 二进制非全静态，则退回方案 B（distroless-static），
仍比 Debian 轻，且去除 apt/coreutils。语言运行时（Python）无论是否轻量化，
都只能落在 glibc base，不在 scratch 方案内。
