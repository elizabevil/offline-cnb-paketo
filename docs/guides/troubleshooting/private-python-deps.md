# SOPS 私有 Python 依赖

> 记录 `cw-cornerstone` 这类私有包在离线构建中的处理方式。

## 现象

SOPS v2 打包失败：

```text
Because cw-cornerstone was not found in the package registry
and you require cw-cornerstone==0.6.39
```

或者完全离线时：

```text
Because poetry-core was not found in the provided package locations
```

## 结论

这不是：

```text
权限问题
podman 挂载问题
基础网络问题
cnb/buildpack 缺陷
```

而是：

```text
cw-cornerstone 不在公开 PyPI
```

公开依赖仍可正常自动下载。

## 统一方案（提案，待实施）

后续统一为：

```text
BKS_WHEELS_DIR=/path/to/wheels
```

wheel 落到：

```text
targets/<target>/pymirror/local-<hash>/
├── common/pure/
├── common/abi3/
└── cp311/
```

uv 负责安装和自身缓存：

```text
targets/<target>/python/uv
```

完整设计见
[python-wheel-cache.md](../../proposals/python-wheel-cache.md)。

当前已支持 `BKS_WHEELS_DIR`：

```bash
BKS_WHEELS_DIR=/path/to/wheels \
just package /path/to/bk_sops
```

bksmartpacker 会按 target + 内容 hash 归档到 `pymirror/local-<hash>/`，
不再需要手工设置 find-links。

本文下面的手工 cache / mount 方式保留作为兼容手段。

## 源码包（sdist）依赖

### 现象

离线构建失败，日志停在构建隔离阶段：

```text
Failed to download and build `docopt==0.6.2`
Because setuptools was not found in the provided package locations
and you require setuptools>=40.8.0
```

### 原因

源码包（`.tar.gz` / `.zip`）安装前要建隔离环境，uv 会先解析
`pyproject.toml` / `setup.py` 的构建依赖。离线时这些构建依赖
（通常 `setuptools`、`wheel`）也必须来自 find-links。

分发目录里只有源码包、没有构建后端时就会失败；pip-install 会在
构建前打印提示：

```text
⚠ find-links 含源码包，但缺 setuptools/wheel：离线构建会在构建隔离阶段失败
```

### 修法

构建后端随 builder 镜像提供：`pip-install/bootstrap/` 内的
`setuptools` 与 `wheel` 会被自动追加到 find-links 末尾，通常无需处理。

只有自制 builder、未带 bootstrap 时，才需要自己补：

```bash
pip download -d wheels setuptools wheel
```

源码包本身这样取（`pip download --no-binary` 才会拿 sdist）：

```bash
pip download -d wheels --no-deps --no-binary=:all: docopt==0.6.2
```

之后按 [统一方案](#统一方案提案待实施) 用 `BKS_WHEELS_DIR` 构建即可；
源码包会被归到 `pymirror/local-<hash>/flat/`。

## 断网构建的前置条件

`--network none` 下构建要求解释器已经在缓存里，否则 uv 无法下载 CPython：

```text
✗ cpython 3.11 安装后仍不可用
cause: Failed to download cpython-3.11...tar.gz
```

两条路：

```bash
# 1) 先在联网环境预热一次缓存
BKS_CACHE_HOST_DIR=/path/to/cache just package /path/to/app

# 2) 或挂载本地运行时（按 <lang>/<version> 组织）
BKS_RUNTIME_HOST_DIR=/opt/cnb-runtimes just package /path/to/app
```

## sourceDir 与 /workspace

`/workspace` 不是应用根目录，而是 `app_desc.yaml` 中模块的 `sourceDir`：

```yaml
modules:
- name: default
  sourceDir: ./src
```

SOPS：

```text
app root/
├── app_desc.yaml
├── pkgs/
└── src/            ← /workspace
```

因此 `pkgs/` 不在 `/workspace` 内。

CMDB Go 模块：

```yaml
sourceDir: "main"
```

```text
release-arm64/
├── app_desc.yaml
└── main/           ← /workspace
    ├── go.mod
    ├── main.go
    └── Procfile
```

Go 直接使用 `go.mod` 和模块缓存，没有 Python 的 `pkgs/` 目录，这是语言差异，不是构建异常。

## 为什么本地 wheel 没自动生效

SOPS 的 `app_desc.yaml`：

```yaml
modules:
- name: default
  sourceDir: ./src
```

wheel 在应用根目录：

```text
<bk_sops>/
├── app_desc.yaml
├── pkgs/
│   └── cw_cornerstone-0.6.39-py3-none-any.whl
└── src/
```

构建工作目录是：

```text
/workspace  ← 对应 <bk_sops>/src
```

buildpack 自动探测：

```text
/workspace/pkgs
```

因此根目录 `pkgs/` 不会自动进入构建容器。

## 方案一：缓存目录 + find-links（已验证）

把应用本地包放入构建缓存：

```bash
CACHE=<repo>/.cache/cnb-cache
mkdir -p "$CACHE/pkgs"
cp <bk_sops>/pkgs/* "$CACHE/pkgs/"
```

构建：

```bash
BKS_CACHE_HOST_DIR="$CACHE" \
BKS_PACKAGING_VERSION=v2 \
BKS_BUILD_ENV="BP_PIP_FIND_LINKS=file:///layers/cache/pkgs UV_HTTP_TIMEOUT=600" \
just package <bk_sops>
```

该方式：

```text
私有包从 find-links 解析
公开包继续从索引下载
```

验证：

```text
✓ s-mart.tar.gz
✓ default.tar
✓ app_desc.yaml
✓ artifact.json
```

## 方案四：挂载 wheel 目录（已验证）

不复制 wheel，直接把宿主目录挂进构建容器：

```bash
BKS_CONTAINER_MOUNTS='--mount type=bind,source=/path/to/bk_sops/pkgs,target=/cnb-pkgs,readonly' \
BKS_BUILD_ENV='BP_PIP_FIND_LINKS=/cnb-pkgs UV_HTTP_TIMEOUT=600' \
just package /path/to/bk_sops
```

目标目录不要用 `/workspace/pkgs`：`/workspace` 是 lifecycle 解压源码的位置，
嵌套挂载可能被源码快照覆盖。使用独立路径 `/cnb-pkgs`。

`just package` 会透传外部 `BKS_CONTAINER_MOUNTS`。

## 方案二：完全离线

```bash
BKS_BUILD_ENV="BP_PIP_FIND_LINKS=file:///layers/cache/pkgs UV_NO_INDEX=1" \
just package <bk_sops>
```

要求 `pkgs/` 包含**全部**依赖，包括构建依赖：

```text
cw-cornerstone
django-tastypie
poetry-core
...
```

缺少任意一个都会失败。

只拷贝 `*.whl` 不够，sdist 也要：

```text
django_tastypie-0.15.0.tar.gz
```

## 方案三：私有索引

```bash
BKS_BUILD_ENV="UV_INDEX_URL=https://<private-index>/simple" \
just package <bk_sops>
```

凭据通过 CI secret 注入，不写入仓库。

## 验证命令

```bash
script/bin/bksmartpacker-linux-amd64 \
  --inspect <out>/s-mart.tar.gz
```

期望包含：

```text
.Version
app_desc.yaml
artifact.json
default.tar
logo.png
```

## 边界

```text
不修改应用 app_desc
不把私有 wheel 提交进仓库
不把凭据写入 build.env
```

生产构建应使用私有索引或 CI 预置的 wheel 缓存。
