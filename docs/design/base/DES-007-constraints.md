# 基座：当前约定

> 状态：**当前实现**。
> 路径分三层、两跳相对引用：
> `pipeline.toml` --(`[spec.project] assets`)--> `assets.toml` --(`[bundle].path`)--> `bundle/`。
> 每跳以**自己的文件所在目录**为锚点；完整链条与覆盖顺序见
> [`DES-012-pipeline.md` §1](DES-012-pipeline.md#1-路径链条project--assets--bundle)。

> 本文只描述**现在的**职责边界、布局与校验规则。
> 待拍板决策与演进路线见 [`docs/archive/ARC-002-base-roadmap.md`](../../archive/ARC-002-base-roadmap.md)。
> 早期踩坑见 [`docs/guides/troubleshooting/GUD-009-pitfalls.md`](../../guides/troubleshooting/GUD-009-pitfalls.md)。

> 目标：让两个子项目（offline-paketo / offline-paketo-bk）
> 共享同一份"物料 + 编排 + 校验"能力，而不是各写一套版本号和下载脚本。

---

## 关键约定

1. **版本与 URL 只写在 `project/assets.toml`**。脚本、Dockerfile 里出现硬编码版本号即 review 拒绝。
2. **物料必须三态幂等**：归档存在 / 哈希匹配 / 解压标记匹配，三者独立判断；不能只凭"归档在"跳过解压。
3. **`bundle/` 与 `assets.lock.toml` 不入库，`assets.toml` 必须入库**：bundle 可重建；lock 是本地产物（cnb 内嵌 VCS 信息 → 哈希每次构建都变），入库只会产生无意义的变更；清单是物料版本的唯一事实，必须入库。
4. **"离线"= 离线内嵌工具与构建环境**，不含应用依赖。见下节。

---

## 零、"离线"的边界

本项目的离线能力，指的是**工具链与构建环境可以完全离线获得**：

| 类别 | 内容 | 谁提供 | 是否进 `bundle/` |
|---|---|---|---|
| **工具链** | go / python / node 运行时与 SDK、buildpack、lifecycle、pack | 本项目 | ✅ `assets.toml` → `bundle/` |
| **构建环境** | 构建后端（setuptools、poetry-core） | 本项目 | ✅ setuptools 跟随解释器；poetry-core 物料进镜像 |
| **应用依赖** | 应用自己的第三方包（flask、requests、django…） | **应用方** | ❌ 不进 |

理由：具体应用的依赖在遇到该应用之前不可知，也无法提前内嵌进通用镜像；
把应用依赖做成物料既不可行也没有意义（每个项目一套，版本互不相同）。

因此：

- 应用依赖的获取方式是**在线拉取**，或由应用方自备 wheel 目录
  （`BKS_WHEELS_DIR` 只读挂载到 `/cnb/share/wheels`，由 buildpack 作为 find-links 使用）
- 本项目只保证**构建环境本身**不依赖网络：解释器、buildpack、构建后端都已就位
- "离线构建"在本项目语境下指：**依赖可由本地 wheel 目录提供时，构建全程断网完成**

镜像构建（`just builder`）**不在**这个范围内：builder 镜像要从上游拉基础镜像，
debian 变体的 `base` 阶段还要 `apt-get install ca-certificates`（trixie-slim 不带 CA）。
distroless 变体的 `base` 阶段没有下载（busybox 走 bundle 物料、CA 由上游自带）。
运行期（buildpack 下载 SDK / 依赖）才是"离线"覆盖的部分。

构建后端属于"构建环境"，因此随 builder 镜像提供，而不是让使用者或测试临时下载。
分两路：

- **setuptools 跟随解释器**：直接取自 CPython 发行版自带的 `ensurepip/_bundled`，
  随 cpython 层一起落地，本项目不单独维护其版本
- **解释器不自带的后端走物料**（`setuptools`、`poetry-core`）：由 `assets.toml`
  管理版本与校验，铺进 builder 镜像的 `/cnb/share/python/backends/<name>/<version>/`
  （见 [DES-018-buildpack-components.md](../components/DES-018-buildpack-components.md)）。
  `setuptools` 也走物料，是因为 CPython 3.12 起 `ensurepip/_bundled` 不再自带它；
  统一物料后所有解释器版本使用同一个 setuptools，不随解释器漂移

详见 [DES-004-cache-layout.md](DES-004-cache-layout.md) §3.3。

---

## 一、职责边界

| 层 | 位置 | 只做一件事 | 不做什么 |
|---|---|---|---|
| 事实层 | `project/assets.toml` + 本地 `project/assets.lock.toml` | 声明"要哪些二进制、什么版本、什么哈希" | 不写流程、不写路径 |
| 能力层 | `script/lib/common.sh` | 日志 / 平台映射 / 代理（下载解压在 cnb 内） | 不认识物料 id |
| 解析层 | `script/tools/cnb`（Go） | TOML 解析 / 校验 / 重打包 | 不下载、不改 lock |
| 编排层 | `cnb materials` | 下载、解压、marker、校验 | 不构建镜像 |
| 入口层 | `justfile` + `script/justfile` | 参数转发 + 展示 | 不写业务逻辑 |
| 物料层 | `bundle/` | 存归档与解压产物 | 不进 git |

**关键取舍**：just 只做"薄壳"。逻辑放 Go（`cnb`），是为了让 CI、容器内、子项目脚本复用同一套实现，而不是各写一份 shell。

### 1.1 物料布局：架构先行

```
bundle/
├── linux-amd64/
│   ├── archives/     原始归档
│   └── binaries/     解压产物（含 .meta/ 标记）
└── linux-arm64/
    └── ...
```

选择 `<platform>/<kind>` 而非 `<kind>/<platform>` 的三个理由：

1. **整体操作**：打离线分发包、清缓存、挂卷时，`bundle/linux-arm64` 就是一个完整单元，不会漏掉某一类。
2. **迁移成本**：按架构拆 tarball 直接对应 `buildx --platform` 的产物；反过来要先遍历再组装。
3. **误用成本**：`bundle/binaries/linux-amd64` 与 `bundle/binaries/linux-arm64` 视觉上太像，复制粘贴容易串；架构在前时前缀不同，一眼可辨。

历史子项目遗留的 `<kind>/<platform>` 布局已不再支持；`bundle/` 统一为架构先行。

---

## 二、lock 文件为什么长这样

```toml
[[asset]]
id = "lifecycle"
version = "0.21.13"
default = true                    # 省略版本时的选择

  [asset.info]                    # 元信息，不参与构建
  name     = "CNB Lifecycle"
  homepage = "…"
  license  = "Apache-2.0"

  [asset.unpack]                  # 解包行为
  kind   = "tgz"
  strip  = 1
  dir    = "lifecycle/${version}"  # ${version} 自动展开
  expect = ["detector", "launcher"]  # 相对 dir

  [asset.platform.linux-amd64]    # 下载源，按平台
  url    = "…/v${version}/lifecycle-v${version}+linux.x86-64.tgz"
  sha256 = "a6bc…"
```
三态幂等：归档存在 / 哈希匹配 / 解压标记匹配，三者独立判断。
下载、解包、marker 的具体实现见
[`DES-011-materials-fetch.md`](materials/DES-011-materials-fetch.md)。

> 旧实现只做第一层判断：`if [ -f archive ]; then skip; fi`。
> 后果：归档在、产物被删（换机器、清缓存、gitignore 误伤），只凭"归档存在"就跳过解压会永远救不回来——这正是三态幂等存在的原因。

---

## 四、代理链

```
--proxy 参数  >  PROXY_URL 环境变量  >  仓库根 .env  >  空（直连）
```

下载时同时设置**环境变量**与**显式 `--proxy`** 两条路径（部分 curl 版本/代理组合下 env 代理不生效）。

---

## 五、平台命名：请接受"三套命名"，不要试图统一

> 协议字段命名规则见 [DES-013-protocol-layers.md](DES-013-protocol-layers.md)。

| 语境 | amd64 | arm64 | 例子 |
|---|---|---|---|
| 本基座 / OCI | `linux-amd64` | `linux-arm64` | `bundle/linux-amd64/archives/` |
| Go | `amd64` | `arm64` | `GOARCH` |
| `uname -m` | `x86_64` | `aarch64` | 运行时探测 |
| fnm | `linux` | `arm64` | `fnm-linux.zip` / `fnm-arm64.zip` |
| uv | `x86_64-unknown-linux-musl` | `aarch64-unknown-linux-musl` | Rust target triple |
| lifecycle | `linux.x86-64` | `linux.arm64` | 文件名里带点号 |

结论：**映射关系写在 `spec/manifest`，不散落在脚本里**。
新增平台 = 在 `KnownPlatforms` 加一行（`Platform.Arch()` 从名字派生，不改逻辑）；
`project/assets.toml` 只声明平台，不重复定义映射。

---

## 六、信任边界（当前最大的"待还债"）

`project/assets.toml` 的 `meta.provenance = local-capture`：当前的 sha256 由仓库里已有的归档反推。
它保证"同一份归档不被替换"，但**不保证**"与上游官方一致"。

收紧步骤：

1. 从上游 release 页面/`checksums.txt`/`.sha256` 文件获取官方值；
2. 回填 lock，把 `meta.provenance` 改为 `upstream`；
3. CI 增加 `cnb materials verify --strict`（未固定即失败）。

`cnb materials hash` 只负责**打印建议片段**，不自动写回 lock——写入必须人工确认，否则等于自己给自己发合格证。

**解包侧另有上限**：`internal/archive` 按**解压写出的字节数**封顶（默认 1 GiB，
`archive.Options.MaxBytes` 可覆盖），超出即报错并提示可能是解压炸弹。哈希只证明
"是这份归档"，挡不住归档本身就是炸弹（压缩包用极小输入膨胀到写满磁盘）。

---
