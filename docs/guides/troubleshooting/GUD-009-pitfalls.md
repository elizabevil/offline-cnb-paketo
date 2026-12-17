# 踩坑记录（构建与运行时）

> 正在排查线上 Pod 时，先看 [GUD-008-deployment.md](GUD-008-deployment.md)。

> 每条都是实际发生过的故障：**现象 → 原因 → 修法**。
> 按"先看现象"组织，避免下次再从上层往下猜。

## 一、运行时报"文件不存在"，但文件确实在

### 1. `env: can't execute 'node': No such file or directory`

| | |
|---|---|
| 现象 | 镜像里 `bin/node` 是 98MB 实体文件、权限正确，容器启动仍报不存在 |
| 原因 | **run 镜像与二进制 libc 不匹配**。node 是 glibc 链接，run 镜像是 alpine（musl），`execve` 找不到 `ld-linux` 时报 ENOENT |
| 修法 | run 镜像改用 glibc 基础（`debian:trixie-slim`） |

> 判断顺序：先 `ldd <binary>`，再看 PATH。**"文件存在但报不存在"九成是动态链接器**。
>
> 这条规律在三个项目上都复现过（offline-paketo、offline-paketo-bk）；
> 目前没有自动检查：base 镜像的 libc 与运行时需人工确认（alpine/musl 不能跑 Node/Python 官方构建）
> 运行时即报错，不必等容器起不来。

官方 Node 只有 glibc 构建（nodejs.org 与 fnm 均是），无静态版；
Python（uv 的 `cpython-*-gnu`）同理；Go 静态链接，alpine 也可。

### 2. `npm: command not found`（exit 127）

| | |
|---|---|
| 现象 | 层里有 `bin/npm`，启动仍找不到 |
| 原因 | ①启动阶段没有 PATH；②软链指向 cache（cache 不进镜像）→ 悬空 |
| 修法 | 启动命令内联 PATH；launch 层必须**自包含**（复制而非软链到 `/layers/cache`） |

## 二、lifecycle 的路径与契约

### 3. `layers_dir` 是 buildpack 私有目录

```
layers_dir        = /layers/<buildpack-id>     ← 私有
dirname(layers_dir) = /layers                  ← 全局，跨组件查找用这个
```

| | |
|---|---|
| 现象 | 组件间找不到对方的层（如 npm-install 找不到 node 层） |
| 原因 | 用 `${layers_dir}/*/node/bin` 查找，实际应在 `/layers/*/node/bin` |
| 修法 | `root="$(dirname "${layers_dir}")"`，不要依赖 `CNB_LAYERS_DIR`（可能未设置） |

### 4. 层元数据必须是 `<layer>.toml` + `[types]`

```toml
# ✗ 旧格式，lifecycle 不认
<layer>.launch: launch = true

# ✓
<layer>.toml:
[types]
launch = true
build  = true
cache  = true
```

后果：layer 不被视为 launch 层 → `env/PATH.prepend` 不生效、层不进镜像。

### 5. `launch.toml` 属于 buildpack 自己的目录

```
<layers>/<buildpack-id>/launch.toml     ← lifecycle 按 buildpack 聚合
```

写到顶层 `/layers/launch.toml` 反而读不到。

### 6. `processes.command` 的类型取决于 buildpack api

| api | `command` 形式 |
|---|---|
| 0.8 | 字符串 `"npm start"` |
| 0.12 | 数组 `["npm","start"]`；需要 shell 时 `["/bin/sh","-c","…"]` |

> 两者混用会报 `TOML value has type string; destination has type slice`（或反向）。
> 结论：**自研 buildpack 统一 api 0.12**。

### 7. `layers` 必须每次全新，只有 `cache` 持久

| 现象 | 原因 |
|---|---|
| `rename /layers/<bp>/launch → launch.ignore: file exists` | 复用了上次的 layers |

约定：

```
/layers          每次全新
/layers/cache    跨构建保留（唯一持久）
```

### 8. `/workspace` 需要可写

`npm install` 会写 `package-lock.json`，挂 `:ro` 会报 `EROFS`。
复制一份可写副本挂载，保持 fixture 干净。

## 三、工具与环境

### 9. `fnm install` 已安装时返回非 0

`set -e` 下会静默中断（日志停在 "Version already installed"）。
修法：`fnm install … || true`，以"二进制是否存在"为准。

### 10. fnm 的目录带 `v` 前缀

```
node-versions/v20.20.2/installation/bin   ← 实际
node-versions/20/installation/bin         ← 按配置主版本猜的
```

修法：按主版本前缀 glob：`node-versions/v?<major>(\.[0-9]+)*/`。

### 11. 归档名不含版本会复用旧包

`yq_linux_amd64`、`jq-linux-amd64`、`uv-x86_64-…tar.gz` 都不含版本，
升级后会把**旧包哈希固定到新版本**上。

修法：归档按 `<id>/<version>/<basename>` 存放。

### 12. GitHub 发布下载可能被阻断（API 通、release 不通）

修法：`GH_MIRROR` 前缀（如 `https://gh-proxy.com/`；`ghfast.top` 对部分产物 403）。

### 13. `go.mod` 的 go 指令会触发工具链下载

| | |
|---|---|
| 现象 | 用 1.25.4 的 SDK 构建 `go.mod` 写着 `go 1.27.5` 的项目，构建失败；日志里出现 `go: downloading go1.27.5` |
| 原因 | Go 1.21+ 默认 `GOTOOLCHAIN=auto`：当 `go` 指令（或 `toolchain` 行）高于当前 SDK 时，go 会**自行下载**对应工具链；离线必然失败 |
| 修法 | ① 离线矩阵/构建注入 `GOTOOLCHAIN=local`；② 多版本夹具的 `go.mod` 不要写成最高版本（用被测版本能编译的最低版本，见 `fixtures/go-versions`） |
| 本仓库规则 | `go-dist` 只维护"每个 minor 的最新 patch"：`BP_GO_VERSION=1.27` 解析最新 patch，`1.27.5` 即固定（版本号本身即开关）；版本探测已改为读 `<GOROOT>/VERSION`，不再执行 `go version` |
| 判断 | `go env GOTOOLCHAIN`；报错里出现 `downloading goX.Y.Z` 就是这条 |

### 14. 抽公共库时漏搬 helper，断言静默误报

| | |
|---|---|
| 现象 | 矩阵报 `python-matrix.sh: line 174: find_links: command not found`，紧接着 7 个夹具同时 `FAIL … find-links 变化（ → ）`，但每个夹具的「构建成功」「no-index」「find-links 指向」三条断言都是 PASS |
| 原因 | 把 `tests/python/lib.sh` 抽成共享 `tests/lib/matrix.sh` 时只迁了 `ok/no/sk/ctx/log_tail/grep_line/has`，漏了 `find_links`，随后删掉旧库 → 调用处函数不存在，`first`/`second` 都是空串，比较必然失败 |
| 注意 | **shellcheck / bash -n 都不会报**：调用未定义函数在 shell 里是合法语法，只有在运行时才炸。所以抽库后必须靠矩阵回归 |
| 修法 | ① 语言专属 helper（`find_links` 只用于 Python）放回 `python-matrix.sh`，共享库只放跨语言能力；② 抽库后做一次调用点核对：把脚本里被调用的函数名列出，与库中定义比对 |
| 教训 | 断言里出现**空值比较**（`（ → ）`、`（）`）时，先怀疑"helper 没定义/没输出"，不要先怀疑被测对象；失败清单能把同类失败一次列全，正是识别这种系统性回归的线索 |

### 15. uv 的 hardlink 告警与"真离线"缺失

| | |
|---|---|
| 现象 | 构建日志里两条 `warning: Failed to hardlink files; falling back to full copy`；以及日志显示 `index: https://...` 却没有 `UV_NO_INDEX` |
| 原因 ① | uv 缓存挂在 `/layers/cache`（宿主卷），venv 在 `/layers`（overlay），**跨文件系统无法硬链接**，uv 自动退化为复制后告警 |
| 原因 ② | `just package` **不强制离线**：即使传了 `BKS_WHEELS_DIR`，索引仍开着，缺包会静默走网络 |
| 修法 | ① `common/uv.sh` 统一 `UV_LINK_MODE=copy`（行为确定、日志干净）；② 真离线用 `just src=<pkg> wheels=<pkg>/pkgs package-offline`（固定 `UV_NO_INDEX=1` + 网络 none） |
| 判断 | 只有 `warning:` 前缀且构建成功 → 不影响正确性；要验"离线真的成立"必须看有没有 `no-index`/断网，而不是"构建成功" |

## 四、pack 与平台兼容

### 13. pack 需要的 builder 契约

| 报错 | 原因 | 修法 |
|---|---|---|
| `missing required env var 'CNB_USER_ID'` | builder 未声明构建用户 | `ENV CNB_USER_ID=1000` / `CNB_GROUP_ID=1000` |
| `invalid run-image '': run image must be specified` | metadata 缺 runImage | 构建时 `--label io.buildpacks.builder.metadata=…` 或显式 `--run-image` |
| `image 'docker.io/library/x' does not exist` | podman 名字带 `localhost/` | 打规范 tag（`docker.io/library/x:tag`） |
| `permission denied … docker.sock` | rootless podman 的 userns 映射 | 改用 lifecycle 直连，或 `--userns=keep-id` / rootful |

### 14. pack 的短名会被规范化

`--builder offline-builder` → `docker.io/library/offline-builder`。
先 `podman tag <本地名> docker.io/library/<名>:<tag>`，再 `--pull-policy never`。

## 五、配置与仓库

### 15. `order.toml` 被覆盖

Dockerfile 里同时 `COPY --from=bundle …/order.toml` 和 `COPY docker/order.toml`，
后者覆盖前者，导致 detect 找不到对应 id 的目录。

> 规则：order 只能有**一个**来源。切换实现方式时要删掉旧的 COPY。

### 16. buildpack 版本必须在四处同步

| 位置 | 后果（漏改时） |
|---|---|
| `buildpack.toml` version | 事实源 |
| Dockerfile `/cnb/buildpacks/<id>/<version>/` | 目录名不对 → 找不到 |
| `order.toml` 的 version | lifecycle 按此查找 → 找不到 |
| e2e 新鲜度断言 | 误报"镜像过期" |

`cnb check --scope buildpack` 会检查前两项与目录结构。

### 17. 断言本身会过期

e2e 的新鲜度断言写死了路径，组件拆分后仍检查旧路径 → 误报。
断言应指向**当前结构**，与组件拆分同步更新。

### 18. buildpacks 双份副本会漂移

两个项目各存一份 `docker/buildpacks/` 时，改一处忘一处几乎必然发生
（`docker/layers` 的残留 COPY 就是痕迹）。

现在 `buildpacks/` 位于仓库根并按格式分组（`paketo/`、`heroku/`，后续可加），
项目用 `[docker] buildpacks_context` 声明用哪一组；Dockerfile 通过
`COPY --from=buildpacks /<component>/ …` 引用，`cnb pipeline run` 传
`--build-context buildpacks=<repo>/buildpacks`。

### 19. 本地构建产物也要走物料，别硬编码路径

`cnb` 这类由本仓库编译的工具，同样按物料管理：

```toml
[asset.platform.linux-amd64]
kind   = "local"
source = "script/bin/cnb-linux-amd64"   # 构建产物路径（相对仓库根）
sha256 = ""                             # 发布后自动回填
```

- `just tools` 编译后自动执行 `cnb materials stage cnb`，复制到
  `bundle/<platform>/binaries/cnb/<version>/cnb` 并回填哈希
- 本地物料的哈希是**构建指纹**，每次发布覆盖（不是下载物的校验语义）

### 20. 环境变量拼出尾随空格，`--env` 变悬空

| | |
|---|---|
| 现象 | 所有离线构建在**参数解析阶段**就失败：`--env: expected string value but got "--builder-image"`；每个用例日志只有几百字节 |
| 原因 | recipe 里写 `BKS_BUILD_ENV="UV_NO_INDEX=1 ${EXTRA:-}"`，`EXTRA` 为空时**留下尾随空格**；嵌套 `just package` 用 `replace(bp_env, " ", " --env ")` 把空格逐个转成 flag，行尾于是多出一个空 `--env`，把后面的 `--builder-image` 当成它的值 |
| 复现 | `BKS_BUILD_ENV="UV_NO_INDEX=1 " just --justfile <justfile> --evaluate \| grep env_flags` → `" --env UV_NO_INDEX=1 --env "` |
| 修法 | ① 拼接用 `${EXTRA:+ ${EXTRA}}` 而不是 `${EXTRA:-}`；② 拼 flag 前先 `trim`，再用 `replace_regex(x, "[[:space:]]+", " --env ")` 折叠连续空白；③ 同一问题也存在于 `BKS_MODULES` → `--module` |
| 教训 | 日志只有几百字节的"构建失败"通常发生在参数解析阶段，先检查命令行拼装，不要先怀疑 buildpack |

## 附：脚本层的坑（来自基座早期）

| 坑 | 现象 | 处置 |
|---|---|---|
| `just` 的路径函数语义 | import 后 `justfile_directory()` 指向**仓库根**，不是被 import 的文件 | 基座内部一律用 `source_directory()` |
| `#!/bin/sh` + `set -o pipefail` | Debian 12 以前 `/bin/sh`(dash<0.5.12) 直接报错退出 | shell 脚本统一 `#!/usr/bin/env bash`；或确认基础镜像 dash ≥ 0.5.12 |
| `tar --strip-components=1` | 归档根部的单文件（如 `lifecycle.toml`）被静默丢弃 | 不要把根级文件当作必需产物；用 `expect` 显式声明 |
| `stat -c%s` vs `stat -f%z` | Linux/macOS 参数不同 | `common.sh` 里已做双分支兜底 |
| `unzip --version` | 会先打印 `caution: both -n and -o specified` | 自检输出里只取首行，属正常噪音 |
| `set -o pipefail` + `\| head -n1` | 上游写满管道被关闭 → SIGPIPE → 退出码 141，`set -e` 直接终止脚本 | 管道末尾加 `\|\| true`，或改用 `awk 'NR==1'` |
| 只读 `HOME` 下 `go build` | `open ~/.cache/go-build/...: read-only file system` | 显式 `GOCACHE=<仓库>/.cache/go-build` |
| `bundle/<platform>/binaries` 手工改文件 | 下次 fetch 按标记重解压会覆盖 | 不要在 `binaries/` 下做任何手工修改，改 lock 或改脚本 |

---

## 六、运行时与 pind/dind

### 17. qemu-user 下 Podman 报 `function not implemented`

| | |
|---|---|
| 现象 | arm64 pind sidecar 启动失败：`failed to create 2048 locks in /libpod_lock: function not implemented` |
| 原因 | Podman 默认 shm lock 使用 robust process-shared pthread mutex；qemu-user 不完整支持 robust futex / `set_robust_list` |
| 修法 | 真机/arm64 CI 验证；临时探测可用 `[engine] lock_type = "file"` |
| 影响 | 不是 pind 镜像或 podman-static 缺依赖；qemu-user 的限制 |

参考：

- [GUD-005-matrix.md](../runtime-tests/GUD-005-matrix.md)
- [DES-027-concepts.md](../../design/runtime/DES-027-concepts.md)

### 18. lifecycle `singleton connection already in use`

| | |
|---|---|
| 现象 | Docker/Podman Docker-compatible API + exporter `-daemon`，导出 base layers 时报 singleton |
| 原因 | lifecycle `priv/shouldConnectSock` 对 root-owned unix socket 启用单连接；`connectSockOpt` 的 CAS 只允许一个在途请求，第二个请求报错 |
| 修法 | ① Podman 优先 `layout`；② daemon 模式使用非 root builder + `keep-id`；③ 等 lifecycle #1763 修复 |
| dind 备注 | dind 也允许显式 `layout`；默认仍是 daemon |
| pind 备注 | pind 也支持 daemon，使用 Podman Docker-compatible API |
| 注意 | Podman 服务端本身并发 `image get` 正常，问题在 lifecycle 客户端 |

关键代码：

```text
shouldConnectSock: stat(socket).Uid == 0 → true
connectSockOpt: inUse CAS → 只允许一条连接
```

所以 root-owned Docker socket 即使用非 root builder 也会进入 singleton 分支；
必须让 socket 本身属于非 root（rootless Docker 或 socket proxy）。

已观察到的差异：

```text
rootful Podman + CMDB 完整构建  → 未复现
amd64 Docker host daemon       → 成功
arm64 Docker host daemon       → 本次复现 singleton
```

因此不能把这次失败直接归为“此前 Podman 未复现”的同一结论；
需要按 Docker arm64/qemu 路径单独跟踪。

上游：

- https://github.com/buildpacks/lifecycle/issues/1763

### 19. dind 在 root builder 下同样触发 singleton

| | |
|---|---|
| 现象 | `runtime-dind` + root builder 在 analyze/export 阶段失败 |
| 原因 | 与 Podman 场景共享 lifecycle 单连接机制；builder 内 socket 属主为 root |
| 修法 | 使用 `BKS_BUILDER_USER=1000:1000`、`BKS_BUILDER_USERNS=keep-id` |
| 前提 | builder 用户对 workspace/cache 可写；socket 在 builder 内可见且可连接 |

### 20. 不要把 Docker 静态物料重复登记

| | |
|---|---|
| 现象 | 曾新增 `docker-static` asset，与已有 `docker` asset 重复 |
| 原因 | 已有 `docker` asset 本身就是静态 Docker 包，包含 dockerd/containerd/runc/docker CLI |
| 修法 | runtime-dind 直接复用 `bundle/<platform>/binaries/docker/<version>/docker/`；不依赖 `docker:27-dind` 镜像 |
| 教训 | 新增 asset 前先查 `project/assets.toml` |

### 21. arm64 Python buildpack 仍可能下载 x86_64 运行时

| | |
|---|---|
| 现象 | `CNBX_PLATFORM=linux/arm64` 下 cpython buildpack 下载 `cpython-*-linux-x86_64-gnu` |
| 原因 | 解释器架构跟壳走（`uv python install` 按运行平台选），所以下到 x86_64 说明壳本身就是 amd64；缓存 target 由容器内 `uname -m` 算出，与 `CNB_TARGET_ARCH` 无关 |
| 状态 | 缓存 target 已由容器内 `uname -m` + `BP_BUILDER_LIBC` 计算；不再有平台下发通道 |
| 影响 | 不是 dind/pind 运行时问题，是镜像架构与目标平台声明不一致 |

### 22. 测试产物必须带方案/架构

| | |
|---|---|
| 现象 | 过去测试统一生成 `s-mart.tar.gz`，无法区分 host/pind/dind、amd64/arm64 |
| 修法 | 测试产物命名为 `s-mart-<runtime>-<export>-<arch>.tar.gz`，例如 `s-mart-pind-layout-amd64.tar.gz` |
| 位置 | `.cache/tests/full/<platform>/`、`.cache/tests/offline-paketo-bk/<platform>/` |

## 七、跨架构执行（qemu / binfmt）

> 现场：TencentOS Server 4.4（kernel 6.6.110 x86_64，`qemu-user-8.2.2`）用 docker 跑
> arm64 builder；本机 Debian 13（`qemu-user-binfmt` 注册 `POF` + `aarch64-binfmt-P`）不暴露这些问题。
> 三条规则：**有 `F`、用静态 qemu、最好有 `P`**。

### 23. 容器里 arm64 一律 `exec ...: No such file or directory`

| | |
|---|---|
| 现象 | `docker run --platform linux/arm64 <镜像>` 直接 `exec /bin/sh: no such file or directory`；或 buildpack 阶段停在 `exec /cnb/lifecycle/entrypoint.sh: no such file or directory` |
| 原因 | 宿主 binfmt 注册的 `flags` 没有 `F`（fix binary）。内核在**容器 rootfs** 里找 interpreter（如 `/usr/bin/qemu-aarch64`），容器里没有 → execve 返回 ENOENT |
| 修法 | 对应 `/usr/lib/binfmt.d/*.conf` 末尾加 `:F` 并 `systemctl restart systemd-binfmt`；或 `docker run --privileged --rm tonistiigi/binfmt --install arm64` |
| 坑 | 发行版自带的 `qemu-aarch64-dynamic.conf` 默认没有 `F`（`...:/usr/bin/qemu-aarch64:`）；只改 `/proc/sys/fs/binfmt_misc` 会被 systemd-binfmt / 重启冲回去 |
| 确认 | `cat /proc/sys/fs/binfmt_misc/qemu-aarch64` → `flags:` 含 `F` |

### 24. 有 `F` 仍 ENOENT：解释器是动态链接的 qemu

| | |
|---|---|
| 现象 | 确认 `flags: F` 后仍 `exec /bin/busybox: no such file or directory` |
| 原因 | interpreter 是动态链接的 qemu（`file /usr/bin/qemu-aarch64` → `dynamically linked`，`interpreter /lib64/ld-linux-x86-64.so.2`）。内核在**容器 namespace**里执行它，容器里没有 x86-64 的 `ld-linux` → ENOENT |
| 修法 | 用静态 qemu（`qemu-aarch64-static`；`file` 显示 `statically linked` / `static-pie`），conf 的 interpreter 指向它并保留 `:F` |
| 对照 | 本机 Debian 13 的 `/usr/bin/qemu-aarch64` 是 `static-pie`，所以同样注册能跑 |
| 迁移 | 把本机静态 qemu 拷到宿主 `/usr/bin/qemu-aarch64-static`；删 `qemu-*-dynamic.conf`；写带 `F` 的 conf；`systemctl restart systemd-binfmt` |

### 25. 缺 `P`：busybox applet 全报错

| | |
|---|---|
| 现象 | `tail -1` → `-1: applet not found`；`tar -xzf` → `-xzf: applet not found`；`timeout 600 uv ...` → `/usr/bin/sh: can't open '600'` |
| 原因 | 注册 `flags` 只有 `F`、没有 `P`（preserve argv[0]）。内核把 argv[0] 换成解析后的二进制路径；busybox 的 applet 靠 argv[0] 的 basename 分发，于是把第一个参数当 applet 名 |
| 修法（镜像侧，已做） | buildpack 的 applet 显式走 `/bin/busybox <applet>`（`shell-base.sh` 里定义同名函数，覆盖 timeout/tar/tail/ls/…）；distroless base 的 busybox applet 用硬链接；runtime entrypoint 的 mkdir/dirname/rm 同样显式走 busybox |
| 修法（宿主侧） | 注册加 `P` 并配 `-P` 包装（Debian 的 `qemu-user-binfmt` 注册 `POF` + `aarch64-binfmt-P`） |
| 注意 | 硬链接/软链接都会中招；只靠宿主 `P` 不可控时，脚本里显式 `busybox <applet>` 才稳 |

### 26. 排查顺序

```bash
# 1) binfmt 状态：有 F 吗？interpreter 存在且是静态 qemu 吗？
cat /proc/sys/fs/binfmt_misc/qemu-aarch64
file /usr/bin/qemu-aarch64-static

# 2) arm64 到底能不能执行（绕开 entrypoint）
docker run --rm --platform linux/arm64 --entrypoint /bin/busybox <镜像> --list | head -3

# 3) 能跑但脚本里报 applet not found → 缺 P：镜像侧显式 /bin/busybox，或宿主注册加 P
```

- `binfmt` 持久化位置：`/usr/lib/binfmt.d/*.conf`（systemd-binfmt）。
- 本机对照环境：Debian 13 + `qemu-user-binfmt`（`POF`，interpreter `/usr/libexec/qemu-binfmt/aarch64-binfmt-P`）。
