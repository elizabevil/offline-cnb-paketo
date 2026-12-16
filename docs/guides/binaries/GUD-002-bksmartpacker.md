# bksmartpacker 命令参考

> 适用 **bksmartpacker_v3 fork**。版本见 `--version`（JSON）；本文基于 commit `41ad163`。

> 把基于 `app_desc.yaml` 的应用打包成蓝鲸 S-Mart 包。

## 版本

```bash
./bin/bksmartpacker-linux-amd64 --version
```

输出 JSON：

```json
{
  "version": "dev",
  "commit": "6ffe41ac7b05bb05c6ae59445730e45b0965752e",
  "commit_time": "2026-12-03T10:17:30Z",
  "modified": true,
  "go_version": "go1.27.5",
  "os": "linux",
  "arch": "amd64"
}
```

`version` 可由构建时 `VERSION` 覆盖；其余字段来自 Go buildinfo。

## 构建工具

```bash
just --justfile script/tools/bksmartpacker_v3/justfile build
PLATFORM=linux-arm64 just --justfile script/tools/bksmartpacker_v3/justfile build
```

产物：`script/bin/bksmartpacker-<os>-<arch>`。**跑的是宿主架构那一个**（justfile 默认按宿主选：
`bksmartpacker-linux-<host>`；`BPS_BIN` 可覆盖）。

目标平台不是宿主架构时，用 `--platform`（`justfile` 里由 `PLATFORM` / `CNBX_PLATFORM` 映射）：

```bash
BPS_BIN=/path/to/bksmartpacker-linux-amd64 \
bksmartpacker --src /path/to/app --platform linux/arm64 \
  --builder-image localhost/offline-paketo-bk/builder:arm64-debian-gnu \
  --dest ./s-mart.tar.gz
```

## 缓存目录

`bksmartpacker` 自身不建缓存目录；`just package` 会默认给 `BKS_CACHE_HOST_DIR`。直接调用二进制时要显式指定：

```bash
export BKS_CACHE_HOST_DIR="$PWD/.cache/project/offline-paketo-bk/cache"
mkdir -p "$BKS_CACHE_HOST_DIR"
```

宿主目录会挂到容器内：

```text
BKS_CACHE_HOST_DIR  ->  /layers/cache
```

`CNB_CACHE_DIR` 是容器内目标路径，由 bksmartpacker 设置，不要用它代替宿主目录。

缓存内容：

```text
/layers/cache/shared/           跨 target 的下载、GOMODCACHE、GOCACHE
/layers/cache/targets/<target>/ 按 linux-<arch>-<libc> 隔离的 Go/Node/Python SDK
```

不设置 `BKS_CACHE_HOST_DIR` 时：

```text
每次构建重新下载 Go/Node/Python SDK
不会复用 Go module、npm、pip 缓存
```

仓库内 `just package` 默认使用：

```text
<repo>/.cache/project/offline-paketo-bk/cache
```

等价于设置：

```bash
BKS_CACHE_HOST_DIR=<repo>/.cache/project/offline-paketo-bk/cache
```

## 私有 wheel 目录

显式指定 wheel 目录：

```bash
BKS_WHEELS_DIR=/path/to/wheels \
./bin/bksmartpacker-linux-amd64 ... --src /path/to/app
```

目录只读挂载到构建容器的 `/cnb/share/wheels`，由 `pip-install` 作为
`--find-links` 使用；内容不进缓存、不复制。

**真实项目的包根 `pkgs/` 也是这么传的**（例如 `bk_sops`：`pkgs/` 与
`app_desc.yaml` 同级、在 `sourceDir` 之外）：

```bash
BKS_WHEELS_DIR=/path/to/bk_sops/pkgs \
./bin/bksmartpacker-linux-amd64 ... --src /path/to/bk_sops
```

平台**不会自动识别**包内 `pkgs/` 目录——它只负责把显式给出的目录挂成
`/cnb/share/wheels`。这样"项目自带部分依赖 + 平台 wheel 池补齐"才可控：
项目自带的走 `BKS_WHEELS_DIR=<pkg>/pkgs`，平台池走另一个目录或直接合并到同一目录
（`pkgs/` 内容不全时，缺失的包仍会从索引或其它 find-links 解析）。

不需要设置
`PIP_FIND_LINKS`，也不需要挂载 wheel 目录。

需要兼容旧方式时仍可使用
`BKS_CONTAINER_MOUNTS` + `PIP_FIND_LINKS`，见
[PRP-011-python-wheel-cache.md](../../proposals/PRP-011-python-wheel-cache.md)。

## 交付包内直接使用

交付包（`offline-paketo-bk-<ver>-<arch>-<variant>.tar.gz`）内已带
`bin/bksmartpacker-*`、`bin/cnb-*` 与镜像归档，**不依赖仓库的 justfile**：

```bash
tar xzf offline-paketo-bk-1.0.0-amd64-debian.tar.gz
cd offline-paketo-bk-1.0.0-amd64-debian
sha256sum -c SHA256SUMS

# 1. 加载 builder + runtime
./bin/cnb-linux-amd64 image load --archive images/images-amd64-debian.tar

# 2. 准备缓存
export BKS_CACHE_HOST_DIR="$PWD/.cache/project/offline-paketo-bk/cache"
mkdir -p "$BKS_CACHE_HOST_DIR"

# 3. 打包
./bin/bksmartpacker-linux-amd64 \
  --src /path/to/app \
  --builder-image localhost/offline-paketo-bk/builder:amd64-debian-gnu \
  --packaging-version v2 \
  --dest ./s-mart.tar.gz

# 4. 校验
./bin/bksmartpacker-linux-amd64 --inspect ./s-mart.tar.gz
```

常用运行时选择：

```bash
# pind（默认）
BKS_CACHE_HOST_DIR="$PWD/.cache/project/offline-paketo-bk/cache" \
BKS_RUNTIME_MODE=pind ./bin/bksmartpacker-linux-amd64 ...

# dind
BKS_CACHE_HOST_DIR="$PWD/.cache/project/offline-paketo-bk/cache" \
BKS_RUNTIME_MODE=dind BKS_IMAGE_EXPORT_MODE=daemon ./bin/bksmartpacker-linux-amd64 ...

# 宿主 docker
BKS_CACHE_HOST_DIR="$PWD/.cache/project/offline-paketo-bk/cache" \
BKS_RUNTIME_MODE=host-docker BKS_DOCKER_HOST_SOCK=/var/run/docker.sock ./bin/bksmartpacker-linux-amd64 ...
```

## 仓库内使用

```bash
BKS_CACHE_HOST_DIR="$PWD/.cache/project/offline-paketo-bk/cache" \
bksmartpacker \
  --src /path/to/app \
  --dest ./s-mart.tar.gz \
  --env-file project/offline-paketo-bk/build.env
```

`--src` 必须是含 `app_desc.yaml` 的目录。

## 参数

| 参数 | 说明 |
|---|---|
| `--src` | 应用源码目录（必填） |
| `--dest` | 输出路径，默认 `./s-mart.tar.gz` |
| `--builder-image` | builder 镜像（完整引用） |
| `--platform` | 手动指定镜像平台（os/arch），可选 |
| `--network` | 构建容器与 sidecar 网络：`host` / `bridge` / `none` |
| `--saas-artifact-field` | v2 覆盖 artifact.json 字段（KEY=VALUE） |
| `--cache-registry` | 构建缓存镜像仓库 |
| `--registry-auth` | 仓库凭证（JSON） |
| `--env-file <path>` | dotenv，可重复，按顺序覆盖 app_desc |
| `--packaging-version` | `v1` / `v2`，默认 `v2` |
| `--base-image-id` | artifact.json 的 runtime.base_image_id |
| `--architecture` | artifact.json 目标架构 |
| `--env KEY=VALUE` | 运行时覆盖，优先级最高 |
| `--module <name>` | 只构建指定模块，可重复 |
| `--allow-partial` | 允许生成部分调试包 |
| `--timeout` | 单次构建总超时，默认 `2h` |
| `--version` | 输出版本 JSON 并退出 |
| `--inspect <pkg>` | 只检查已有包 |

## 环境变量

host 侧输入统一用 `BKS_<SCOPE>_<ATTR>`；`CNB_*` 只用于容器内协议变量。

| 变量 | 作用 |
|---|---|
| `BKS_RUNTIME_MODE` | `pind` / `dind` / `host-podman` / `host-docker` |
| `BKS_CONTAINER_CLI` | 覆盖后端二进制 |
| `BKS_DOCKER_HOST_SOCK` | 宿主 socket |
| `BKS_CONTAINER_NETWORK` | 构建容器与 sidecar 网络：`host` / `bridge` / `none`，不传用运行时默认 |
| `BKS_CACHE_HOST_DIR` | 宿主缓存目录，挂到 `/layers/cache`；目录需预先存在，未设置则不挂载 |
| `BKS_WHEELS_DIR` | 本地 Python wheel 目录，只读挂载为 find-links |
| `BKS_WORKSPACE_HOST_DIR` | workspace 根，容器内 `/cnb/work` |
| `BKS_RUNTIME_DRIVER` | `host` / `managed` |
| `BKS_RUNTIME_IMAGE` | managed sidecar 镜像 |
| `BKS_INNER_CONTAINER_CLI` | inner runtime CLI |
| `BKS_BUILDER_USER` / `BKS_BUILDER_USERNS` | builder 用户 / namespace |
| `BKS_SIDECAR_TIMEOUT` | sidecar socket 就绪超时 |
| `BKS_IMAGE_EXPORT_MODE` | `layout` / `daemon` |
| `BKS_CONTAINER_MOUNTS` | 追加 `--mount` |
| `BKS_BUILDPACK_ALIASES` | buildpack 别名 |
| `BKS_LOG_LEVEL` | `debug` / `info` / `warn` / `error` |

## 检查产物

```bash
bksmartpacker --inspect dist/linux-amd64/s-mart.tar.gz
bksmartpacker --inspect dist/s-mart.tar.gz
```

输出含 `path`、`size`、`.Version`、`app_desc`、文件清单与层包摘要。

## 已知限制

- `daemon` 导出仅适用真 dockerd；podman 下用 `layout`。
- 上游无 executor 级测试，升级后需手工验证 amd64/arm64。
