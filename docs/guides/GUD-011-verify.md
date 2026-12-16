# 检验手册（verify）

> 给接手的人：**改任何东西之前先跑一遍，改完再跑一遍。**
> 每条都给出「命令 → 期望 → 失败意味着什么」，不写空话。

---

## 0. 一键验收

```bash
just check && just verify
```

- `just check`：结构层（lock 合法性、脚手架可生成、shell 语法、Go 格式/静态检查/单测）
- `just verify`：物料层（归档哈希、解压标记、预期产物）

两者都过，说明**基座本身**是健康的。构建级验收（L6）需 builder 镜像与 podman，单独跑，见 §6。

---

## 1. 分层视图

分层模型（L1–L6）见
[`docs/design/base/DES-014-verification-levels.md`](../design/base/DES-014-verification-levels.md)。
本文按该模型给出每层命令与期望。

---

## 2. L1：结构层

`just check` 展开后是这样几条，任何一条红都不该继续：

```bash
# 1) 当前清单合法
script/bin/cnb-linux-amd64 check --scope materials --assets project/assets.toml .
# 期望：  ✓ lock structure ok: 10 materials, 2 platforms

# 2) 脚手架可用（从参考项目生成后必须能通过 validate）
# 期望：  ✓ valid pipeline: demo (1 materials, 2 stages, platform linux-amd64)

# 3) shell 语法
bash -n script/check-updates.sh script/check-just-params.sh script/doc-check.sh

# 4) Go 质量
cd script/tools/cnb && gofmt -l . && go vet ./... && go test ./...
# 期望：gofmt 无输出；vet 无输出；ok
```

> 为什么脚手架也要校验：生成物是别人项目的起点，跑不通等于把问题传下去。
> 如果哪天校验规则改成「sha256 必填」，脚手架生成物会立刻变红，逼你同步改参考项目。

---

## 3. L3：`cnb` 的命令契约

这些格式被 justfile 与脚本直接消费，**改格式 = 破坏调用方**。

| 命令 | 期望输出 | 退出码 |
|---|---|---|
| `cnb materials list` | `id\tversion\tkind\tplatforms`，平台按字母序、逗号分隔 | 0 |
| `cnb check --scope materials` | 逐条 `✗` 或通过 | 0 / 1 |
| `cnb materials verify` | 每物料 `✓/✗` | 0 / 1 |
| `cnb image convert <不存在路径> <目标>` | `目标不存在` | 1 |

逐条手工验证：

```bash
script/bin/cnb-linux-amd64 materials list | cat -A | head -3   # 看 \t 是否是真正的制表符
script/bin/cnb-linux-amd64 materials list
script/bin/cnb-linux-amd64 materials verify --platform linux-arm64
```

单测覆盖的是同一批契约：

```bash
cd script/tools/cnb && go test -v ./... | grep -E '^(=== RUN|--- (PASS|FAIL))'
```

---

## 4. L4：镜像归档格式（改 `spec/imagefmt` 时必跑）

```bash
cd script/tools/cnb && go test -run 'Layout|Tarball' -v ./internal/spec/imagefmt/
```

| 用例 | 验什么 |
|---|---|
| `TestLayoutRoundTrip` | OCI layout 读出 → 再写出 → 内容一致（blob / config / 层不丢） |
| `TestTarballRoundTrip` | docker-archive tar 读出 → 再写出 → 内容一致 |

格式转换的实现只有 `spec/imagefmt` 一处，测试即事实标准。

## 5. L5：集成契约（shell ↔ Go）

marker 是两侧共享的状态，必须双向验：

```bash
# ① 正常
just verify                      # 期望 "* asset ok" 与 "verify passed"

# ② 删 marker → Go 侧必须报失败（而不是假装通过）
mv bundle/linux-amd64/binaries/.meta/uv@0.13.8.sha256 /tmp/uv.marker
just verify; echo "exit=$?"      # 期望 exit=1，uv 报「未解压或产物不全」

# ③ 恢复 → shell 侧 fetch 必须自愈（重解压并重建 marker）
just fetch uv
just verify                      # 期望再次全 ✓
cat bundle/linux-amd64/binaries/.meta/uv@0.13.8.sha256   # 期望是 64 位 hex

# ④ 篡改归档 → 必须报哈希不符
cp bundle/linux-amd64/archives/fnm-linux.zip /tmp/fnm.bak
printf 'x' >> bundle/linux-amd64/archives/fnm-linux.zip
just verify; echo "exit=$?"      # 期望 exit=1，报「哈希不符」
cp /tmp/fnm.bak bundle/linux-amd64/archives/fnm-linux.zip
just verify                      # 恢复
```

> 注意：强制重下请先删归档再 fetch，或直接 `cnb materials fetch <id>`（已存在时跳过）：
> `rm -f bundle/<platform>/archives/<id>/<version>/* && just fetch <id>`

---

## 6. L6：构建级验收（Python 离线构建）

> 平台默认取宿主架构；要跑 arm64 在命令前加 `PLATFORM=linux-arm64`（矩阵与 `just builder` 都认；
> e2e 还认 `E2E_PLATFORM`）。矩阵第一行会显示用的 builder 镜像名，可据此确认平台是否生效。

验的是**整条链能否走通**：应用能否真的被构建出来，且依赖由本地 wheel 目录提供、
构建全程断网。定位与用例见
[`project/offline-paketo-bk/tests/python/README.md`](../../project/offline-paketo-bk/tests/python/README.md)。

前置：builder 镜像存在、podman 可用。

```bash
# ① 重建 builder（buildpack 或 builder 镜像变动后必跑）
just --justfile project/offline-paketo-bk/justfile builder

# ② 跑离线用例（依赖已预置，全程断网）
just --justfile project/offline-paketo-bk/justfile test-python-matrix \
  py-pure py-native py-multi py-sdist py-private
```

期望输出：每个夹具 `PASS`（构建成功 / 离线模式生效 / find-links 指向挂载目录），
当前基线（2026-12-08，lifecycle 0.21.31，7 个夹具 + 多版本用例 + 移除 setuptools 用例）：`PASS=65 FAIL=0 SKIP=0`。
在线用例的判定已改为「构建成功 + 未启用 no-index + uv 缓存非空」——
`uv` 在非 TTY 下不打印下载进度，早先基于 `Download` 日志的断言会把正常用例误记为 SKIP。
末尾 `FAIL=0`。

失败含义：

| 现象 | 多半是 |
|---|---|
| 构建失败且报"not found in the provided package locations" | 预置 wheels 缺包（`fixtures/py-wheels/`） |
| 日志无 `no-index: true` | 离线开关未生效（`UV_NO_INDEX` 或网络未断） |
| `find-links` 未指向 `/cnb/share/wheels` | wheel 目录未挂载（`BKS_WHEELS_DIR`） |
| 解释器找不到 | 缓存无 CPython（需先联网预热一次） |

`py-real` 需要联网（现场拉上游源码与依赖），不属于纯离线用例，单独跑：

```bash
just --justfile project/offline-paketo-bk/justfile test-python-matrix py-real
```

### 6.3 Node 离线用例

见 [`project/offline-paketo-bk/tests/node/README.md`](../../project/offline-paketo-bk/tests/node/README.md)。

```bash
# 默认：online（下载 Node 运行时 + npm 装包）→ offline（断网 + npm_config_offline=true）
just --justfile project/offline-paketo-bk/justfile test-node-matrix

# 追加多版本（18.20.4/20.19.0/22.21.0）与私有包用例
BKS_MATRIX_FULL=1 just --justfile project/offline-paketo-bk/justfile test-node-matrix
```

失败含义：

| 现象 | 多半是 |
|---|---|
| offline 阶段 npm 报 `ENOTCACHED` / `network` | npm 缓存未预热（先跑 online 阶段） |
| offline 阶段报 `node binary not found` | 运行时缓存缺失，且断网无法下载 |
| versions 阶段版本号不符 | 请求版本不在缓存且下载失败（看日志里的 `⚠ 未找到 node … 回退`） |

### 6.1 真离线打包（真实项目）

`just package` 不强制离线（索引开着，缺包会走网络）。要真离线，用专用配方：

```bash
# 真实项目 bk_sops：包根与 wheels 目录显式传入
cd project/offline-paketo-bk
just src=/path/to/bk_sops wheels=/path/to/bk_sops/pkgs package-offline

# 等价环境变量：UV_NO_INDEX=1 + BKS_CONTAINER_NETWORK=none + BKS_WHEELS_DIR=<包根>/pkgs
```

该配方固定 `BKS_BUILD_ENV="UV_NO_INDEX=1"` 与 `BKS_CONTAINER_NETWORK=none`，
输出仍走 `dist/<platform>/s-mart.tar.gz`，日志落盘在
`.cache/runs/offline-paketo-bk/logs/package.log`。

### 6.2 Go 离线用例

见 [`project/offline-paketo-bk/tests/go/README.md`](../../project/offline-paketo-bk/tests/go/README.md)。

```bash
# 默认：online（下载 SDK + 拉模块）→ offline（断网 + GOPROXY=off）
just --justfile project/offline-paketo-bk/justfile test-go-matrix

# 追加多版本（1.25.4/1.26.4/1.27.5，每版本只下载一次）与私有模块用例
BKS_MATRIX_FULL=1 just --justfile project/offline-paketo-bk/justfile test-go-matrix
```

断言：SDK 落到 `<cache>/targets/<t>/go/sdk/go<ver>`、模块缓存写入 `<cache>/shared/gomod`、
离线阶段日志出现「使用缓存的 Go SDK」且**没有** `⬇️` 下载行。
**SDK 只下载一次**：`phase offline` 若发现缓存没有 SDK 会记 SKIP，不会重复下载也不会误报失败。

失败含义：

| 现象 | 多半是 |
|---|---|
| offline 阶段报 `module lookup disabled by GOPROXY=off` | 模块缓存未预热（先跑 online 阶段） |
| offline 阶段报 `所有下载源均失败` | SDK 缓存缺失，且断网下无法下载 |
| online 阶段 SDK 仍不在缓存 | `BP_GO_MIRROR` 不可达或版本号不被镜像提供 |

架构相关：

```text
缓存 target  linux-<arch>-<libc>，<arch> 取自 builder 镜像架构
          工具链在壳里跑，必须与壳同架构；产物架构由构建命令决定
          （工具链与产物可以不同架构，如 arm64 壳交叉编译 amd64）
目标平台  CNB_TARGET_OS/CNB_TARGET_ARCH（--platform）
          是声明，不决定缓存 target；与壳架构不一致属交叉编译，只告警
```

| 现象 | 含义与处理 |
|---|---|
| `目标架构 X ≠ 壳架构 Y` | **合法组合**（应用有架构区分、CNB 壳可选架构），只告警不拦。风险在 .so / cgo / 原生扩展：这类依赖要到编译期或运行期才暴露，Python 侧要选与目标架构一致的 wheel |
| 缓存目录是 `targets/linux-amd64-gnu/…` 但壳是 arm64 | target 来自 `CNBX_CACHE_TARGET`（builder 镜像架构）或本地 `uname -m`；出现 amd64 说明壳实际是 amd64，或镜像架构被误判。`--platform` 只影响 `CNB_TARGET_*`，不改变 target |

---

## 7. 三态自愈（物料层最容易被搞坏的地方）

```bash
# 只删产物、保留归档：fetch 应重新解压（而不是"归档在就跳过"）
rm -rf bundle/linux-amd64/binaries/lifecycle
just fetch lifecycle && ls bundle/linux-amd64/binaries/lifecycle | head -3
```

期望：日志出现「解压 lifecycle」，而不是「已解压」。

---

## 8. 不在本手册范围

- 构建镜像 / 跑 lifecycle：需要容器运行时。
  `cnb pipeline run project/<p>/pipeline.toml`（或项目里的 `just builder`）无法在纯沙箱执行，
  **必须在宿主机或 CI 上验**。
- 镜像内部的 buildpack 行为：由各组件自己的 e2e 覆盖（`just test-e2e-core-all`）。

---

## 9. CI 门禁建议

```yaml
- run: just check          # 结构 + 单测，几十秒
- run: just verify         # 物料完整性（需要 bundle 已就绪或先跑 fetch）
```

L4（格式转换）只在改动 `spec/imagefmt` 时跑；它是纯 Go 测试，不引入额外运行时依赖。

## 附：libc 一致性（人工确认）

| 运行时 | 基础镜像要求 |
|---|---|
| Node（fnm 官方构建） | glibc（debian/ubuntu） |
| Python（uv 的 cpython-*-gnu） | glibc |
| Go（静态链接） | 任意，含 alpine |

当前没有自动化检查：若 base 镜像为 `alpine`/`musl` 且项目启用 Node 或 Python，需要人工确认。
