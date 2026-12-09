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

arm64 部分在 `just ci-full` 里，对应三个 recipe：

```bash
just arm64-tools    # 交叉编译 cnb / bksmartpacker 两个 arm64 工具（并行）
just arm64-verify   # 校验 bundle/linux-arm64 的物料
just arm64-plan     # 每个子项目各生成一次 arm64 计划（只展开，不执行）
```

也可以只跑其中一段。等价的底层命令：

```bash
TARGET=linux-arm64 just --justfile script/tools/cnb/justfile build
TARGET=linux-arm64 just --justfile script/tools/bksmartpacker_v3/justfile build
script/bin/cnb-linux-amd64 --platform linux-arm64 materials verify
script/bin/cnb-linux-amd64 pipeline plan project/offline-paketo-bk/pipeline.toml --platform linux-arm64
```

真正的镜像构建与打包需要 arm64 运行环境（原生或 qemu），不在任何门禁里执行；
GitHub workflow 也不跑这一段（不下载物料）。

## 四、完整构建（arm64 环境）

```bash
cd Learn-cnb-paketo/project/offline-paketo-bk
CNB_BIN=../../script/bin/cnb-linux-amd64 PLATFORM=linux-arm64 just builder

CNB_BIN=../../script/bin/cnb-linux-amd64 \
BPS_BIN=../../script/bin/bksmartpacker-linux-arm64 \
CNB_PLATFORM=linux/arm64 \
BUILDER_IMAGE=localhost/offline-paketo-bk/builder:arm64-debian-gnu \
just src=/path/to/release-arm64 package
```

## 五、断言

```bash
W=$(mktemp -d)
tar -xzf dist/linux-<arch>/s-mart.tar.gz -C "$W" web.tgz
mkdir -p "$W/oci" && tar -xf "$W/web.tgz" -C "$W/oci"

python3 - "$W/oci" <<'PY'
import glob, json, sys
for f in glob.glob(sys.argv[1] + "/blobs/sha256/*"):
    try:
        d = json.load(open(f))
    except Exception:
        continue
    if "architecture" in d:
        print("architecture:", d["architecture"], "| os:", d.get("os"))
PY
```

期望：`architecture: arm64`。

## 六、x86 + qemu 备选

```bash
sudo podman run --privileged --rm tonistiigi/binfmt --install arm64
podman run --rm --platform linux/arm64 debian:trixie-slim uname -m   # aarch64
```

注意：bksmartpacker 启动 builder 时目前没有 `--platform` 透传，qemu 场景需要额外参数支持。

平台命名与架构边界见 [`docs/design/base/DES-007-constraints.md`](../design/base/DES-007-constraints.md)。
