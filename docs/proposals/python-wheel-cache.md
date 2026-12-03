# Python wheel 与 uv 缓存方案

> 状态：**已实施（基础路径）**。
> 目标：把 Python 依赖缓存纳入 `BKS_CACHE_HOST_DIR`，用 uv 统一安装与缓存，不再维护第二套 pip 缓存。
> target 键的职责边界见 [cache-target-contract.md](cache-target-contract.md)。

## 1. 结论

```text
Python SDK         uv python install
Python 依赖        uv pip install
uv 缓存            targets/<target>/python/uv，由 uv 自己管理
本地 wheel         targets/<target>/pymirror/local-<hash>/
pip               只保留 ensurepip，作为运行期兼容
```

不引入：

```text
python/http-v2/
python/wheels/
pymirror/shared/
```

## 2. 目录

```text
$BKS_CACHE_HOST_DIR/
└── targets/
    └── linux-amd64-gnu/
        ├── python/
        │   ├── install/
        │   │   └── 3.11.10/
        │   └── uv/                         # uv 自己管理
        └── pymirror/
            └── local-<hash>/
                ├── common/
                │   ├── pure/
                │   └── abi3/
                ├── cp311/
                └── cp312/
```

说明：

```text
target       = linux-<arch>-<libc>
local-<hash> = 一组本地 wheel 的内容 hash
common/pure  = py3-none-any / py2.py3-none-any
common/abi3  = *-abi3-*.whl
cp311/       = cp311 binary wheel
```

`common` 放在 `local-<hash>` 内部，不放到 `pymirror/` 顶层：

- hash 目录自包含，删除即删除整组依赖
- 不同项目的同名 wheel 不互相覆盖
- 并发构建只读，不需要跨项目锁

## 3. local hash

按内容寻址：

```text
hash = sha256(
  sorted(
    relative_path + ":" + sha256(file)
  )
)[:12]
```

示例：

```text
local-8c1d2e3f4a5b/
```

特点：

```text
同一组 wheel → 同一个 hash
换目录 → 仍复用
内容变化 → 新 hash
不同项目 → 不混淆
```

不使用绝对路径 hash，因为 CI 工作目录变化会导致永远不命中。

## 4. BKS_WHEELS_DIR

显式输入，不强制项目目录结构：

```bash
BKS_WHEELS_DIR=/path/to/wheels just package /path/to/app
```

支持结构化：

```text
wheels/
├── common/
│   ├── pure/
│   └── abi3/
├── cp311/
└── cp312/
```

也支持扁平：

```text
wheels/
├── foo-1.0-py3-none-any.whl
├── bar-1.0-cp311-cp311-manylinux_x86_64.whl
└── baz-1.0-cp311-abi3-manylinux_x86_64.whl
```

扁平模式按文件名分类：

```text
py3-none-any / py2.py3-none-any → common/pure
*-abi3-*                        → common/abi3
cp311-cp311                     → cp311
cp312-cp312                     → cp312
```

分类失败时保留在 `local-<hash>/flat/`，由 uv 按 tag 过滤，并输出 warning。

## 5. PIP_FIND_LINKS

当前构建只选一个 Python ABI，因此固定三条：

```text
<root>/common/pure
<root>/common/abi3
<root>/cp311
```

其中 `root`：

```text
/layers/cache/targets/<target>/pymirror/local-<hash>
```

不遍历所有 cpXXX：

```text
不会随支持的 Python 版本数量线性增长
```

如果某个工具只接受单路径，在 workspace 做文件级聚合：

```text
/cnb/work/wheels/
├── foo.whl -> .../common/pure/foo.whl
├── bar.whl -> .../cp311/bar.whl
```

不把聚合目录写入 cache，也不使用目录级 symlink。

## 6. uv 缓存

```text
UV_CACHE_DIR=/layers/cache/targets/<target>/python/uv
```

由 uv 管理：

```text
HTTP 下载缓存
索引元数据
sdist 构建产物
wheel 缓存
解析结果
```

本项目：

```text
只创建目录并挂载
不解析内部结构
不复制 pip 的 http-v2 / wheels
```

uv 自身有锁和原子写，不需要外层文件锁。

## 7. 与 pip 的关系

安装阶段：

```text
uv venv
uv pip install
```

不再使用 pip 安装依赖。

运行期：

```text
python -m ensurepip
```

保留原因：

```text
部分应用运行期 import pip
旧脚本直接调用 pip
```

如果确认目标应用不需要，可在后续版本移除。

## 8. 与私有索引的关系

```text
UV_INDEX_URL       私有索引，生产推荐
PIP_FIND_LINKS     本地 wheel / 离线
UV_CACHE_DIR       已解析包缓存
```

三者不互相替代：

```text
索引 / wheel 提供候选
uv 负责解析和安装
uv cache 负责复用
```

## 9. 缓存边界

```text
pymirror/local-<hash>   输入候选，可删除
python/install          解释器，按版本
python/uv               uv 缓存，由 uv 管理
```

不进入：

```text
最终 layer
最终镜像
```

最终镜像只包含：

```text
Python 解释器
venv 中实际安装的依赖闭包
ensurepip 带来的 pip / setuptools
```

不会包含 `pymirror` 中未被 requirements 选中的 wheel。

## 9.1 实施状态

已完成：

```text
BKS_WHEELS_DIR 输入
内容 hash + local-<hash>
common/pure、common/abi3、cp311 分类
BKS_PY_WHEELS_ROOT 注入
pip-install 计算 python tag 并组装 find-links
```

## 10. 实施顺序

```text
1. 增加 BKS_WHEELS_DIR 输入和 hash 计算
2. 同步 wheel 到 pymirror/local-<hash>/{common,cpXXX}
3. buildpack 计算 python tag，组装 PIP_FIND_LINKS
4. 更新 cache-layout / private-python-deps 文档
5. SOPS 私有 wheel 回归
6. CMDB Go 回归，确认无额外 PIP_FIND_LINKS
7. 评估是否移除 ensurepip
```

## 11. 验收

```text
SOPS:
  BKS_WHEELS_DIR 指向 pkgs
  just package 成功
  日志 find-links 指向 local-<hash>/cp311
  最终镜像不包含未使用 wheel

CMDB:
  无 BKS_WHEELS_DIR
  不注入 PIP_FIND_LINKS

重复构建:
  相同 wheel 集合命中同一 local-<hash>
  uv cache 命中

版本隔离:
  cp311 二进制不进入 cp312 目录
  amd64 / arm64 目录不混用
```

## 12. 非目标

- 不维护 pip 的 `http-v2` / `wheels`
- 不把 uv cache 解析成自定义结构
- 不做跨项目 wheel 去重
- 不自动扫描应用目录

## 13. 外部实践对照

### uv 官方 storage

uv cache 是**可丢弃缓存**，由 `UV_CACHE_DIR` 指定，内部结构不承诺稳定：

```text
https://docs.astral.sh/uv/reference/storage/
```

官方明确：

```text
cache 目录最好与 venv 在同一文件系统
cache 由 uv 自己管理，可用 uv cache prune / clean
```

当前 `BKS_CACHE_HOST_DIR` 是独立 bind mount，`/layers` 与
`/layers/cache` 可能位于不同文件系统，实测 uv 会退化为 copy：

```text
Failed to hardlink files; falling back to full copy
```

因此需要显式选择：

```text
UV_LINK_MODE=copy
```

或调整挂载，让 cache 与 venv 同文件系统。第一版建议显式 copy，
避免依赖运行时自动回退。

### Paketo pip-install

官方 buildpack 使用：

```text
BP_PIP_FIND_LINKS
BP_PIP_DEST_PATH
BP_PIP_REQUIREMENT
```

其中 `BP_PIP_FIND_LINKS` 是标准的本地 wheel 目录入口，支持多个路径。
我们的 `pip-install` 目前只读 `PIP_FIND_LINKS`，可增加：

```text
BP_PIP_FIND_LINKS 优先
PIP_FIND_LINKS 兼容
```

这样和 Paketo 生态保持一致。

参考：

```text
https://pkg.go.dev/github.com/paketo-buildpacks/pip-install@v0.7.38
```

### pip 的 http-v2 / wheels

pip cache 目录包含：

```text
http-v2    HTTP 响应缓存
wheels     从 sdist 构建的 wheel
```

这属于 pip 实现细节；当前安装器是 uv，不复制、不解析，避免两套缓存。

## 14. 可纳入当前方案的优化

```text
1. UV_LINK_MODE=copy
   解决 cache 与 venv 跨文件系统时 hardlink 失败告警

2. BP_PIP_FIND_LINKS 兼容
   与 Paketo pip-install 配置习惯保持一致

3. uv cache 维护文档
   uv cache dir / uv cache prune / uv cache clean

4. 不解析 uv cache 内部
   只提供 UV_CACHE_DIR
```

不纳入：

```text
pip http-v2 复制
pip wheels 复制
自定义 uv cache 结构
```

## 15. 结论补充

```text
uv 缓存目录：保留 targets/<target>/python/uv
uv 链接模式：显式 copy，避免 hardlink 告警
find-links：BP_PIP_FIND_LINKS + PIP_FIND_LINKS
维护：uv cache prune 由使用方执行
```
