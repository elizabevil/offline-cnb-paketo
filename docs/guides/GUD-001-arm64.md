# arm64 验证指南

## 一、前置：固定 arm64 物料哈希

arm64 条目的 `sha256` 已回填。若新增物料尚无哈希，在 arm64 机器上执行：

```bash
# 逐个下载后回填 sha256（一次性）
script/bin/cnb-linux-arm64 materials list --platform linux-arm64
# 按输出逐个下载 url，计算 sha256，写入对应 [asset.platform.linux-arm64] 的 sha256
```

`cnb materials hash` 只能由已下载的归档反推哈希并打印，不写回 lock。

## 三、CI 覆盖范围

arm64 部分在 `just ci-full` 里，用 platform 参数切换：

```bash
just platform=linux-arm64 tools    # 交叉编译 arm64 的 cnb / bksmartpacker
just platform=linux-arm64 verify   # 校验 bundle/linux-arm64 的物料
just platform=linux-arm64 plan     # 每个子项目生成一次 arm64 计划（只展开，不执行）
```

也可以只跑其中一段。等价的底层命令：

```bash
PLATFORM=linux-arm64 just --justfile script/tools/cnb/justfile build
PLATFORM=linux-arm64 just --justfile script/tools/bksmartpacker_v3/justfile build
script/bin/cnb-linux-amd64 --platform linux-arm64 materials verify
script/bin/cnb-linux-amd64 pipeline plan project/offline-paketo-bk/pipeline.toml --platform linux-arm64
```

真正的镜像构建与打包需要 arm64 运行环境（原生或 qemu），不在任何门禁里执行；
GitHub workflow 也不跑这一段（不下载物料）。

## 四、完整构建（arm64 环境）

```bash
cd Learn-cnb-paketo/project/offline-paketo-bk
CNBX_BIN=../../script/bin/cnb-linux-amd64 PLATFORM=linux-arm64 just builder

CNBX_BIN=../../script/bin/cnb-linux-amd64 \
BPS_BIN=../../script/bin/bksmartpacker-linux-arm64 \
CNBX_PLATFORM=linux/arm64 \
BUILDER_IMAGE=localhost/offline-paketo-bk/builder:arm64-debian-gnu \
just src=/path/to/release-arm64 package
```

**构建耗时**：主要在 `base` 阶段 —— debian 变体要 `apt-get install ca-certificates`，
arm64 在 x86 上还要经 qemu 模拟（就很慢）；distroless 变体的 base 已经没有任何下载
（busybox 走 bundle 物料、CA 证书由上游 distroless 自带）。

## 五、断言

v2 包（默认 `BKS_PACKAGING_VERSION=v2`）的 `s-mart.tar.gz` 里是 `artifact.json` + `default.tar`，
架构写在 `artifact.json` 的 `runtime.architecture`：

```bash
tar xzOf dist/linux-arm64/s-mart.tar.gz artifact.json | grep '"architecture"'
```

期望：`  "architecture": "arm64",`

（v1 包才是 `<module>.tgz` 的结构。）

## 六、测试命令（arm64）

测试脚本与 justfile 都认 `PLATFORM` / `CNBX_PLATFORM`（e2e 还认 `E2E_PLATFORM`）：

```bash
cd /home/debi/IdeaProjects/Learn-cnb-paketo && PLATFORM=linux-arm64 just test-bk-python-matrix py-pure
cd /home/debi/IdeaProjects/Learn-cnb-paketo/project/offline-paketo-bk && PLATFORM=linux-arm64 just test-go-matrix
cd /home/debi/IdeaProjects/Learn-cnb-paketo/project/offline-paketo-bk && PLATFORM=linux-arm64 just test-node-matrix
cd /home/debi/IdeaProjects/Learn-cnb-paketo && PLATFORM=linux-arm64 just test-e2e-core go-app
```

矩阵第一行应是：

```
PASS   builder 镜像存在（localhost/offline-paketo-bk/builder:arm64-debian-gnu）
```

若仍显示 `amd64`，那就是旧脚本只读 `CNBX_PLATFORM` 的行为（已修）。

## 七、x86 + qemu 备选

```bash
sudo podman run --privileged --rm tonistiigi/binfmt --install arm64
podman run --rm --platform linux/arm64 debian:trixie-slim uname -m   # aarch64
```

注意：bksmartpacker 启动 builder 时目前没有 `--platform` 透传，qemu 场景需要额外参数支持。

平台命名与架构边界见 [`docs/design/base/DES-007-constraints.md`](../design/base/DES-007-constraints.md)。
