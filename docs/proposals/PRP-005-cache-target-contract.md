# cache target 契约与职责边界

> 状态：**提案（部分实施）**：单一 target 的语义已定（buildpack 在容器内用
> `uname -m` + `BP_BUILDER_LIBC` 计算，不设平台下发通道）；pymirror wheel 缓存待实施。
> 关联：[PRP-011-python-wheel-cache.md](PRP-011-python-wheel-cache.md)、[DES-004-cache-layout.md](../design/base/DES-004-cache-layout.md)。

## 1. 问题

缓存 target 键目前在三个地方各自计算：

```text
cnb 文档                 linux-<arch>-<libc>
buildpack cache_target() os-arch-libc
bksmartpacker wheels     platform + 硬编码 gnu
```

其中 bksmartpacker 只拿到：

```text
--platform linux-amd64
```

不知道 pipeline 的：

```toml
[spec.project]
libc = "gnu"
```

因此 `pkg/wheels.Target()` 只能写死：

```go
DefaultLibc = "gnu"
```

这会在引入 musl、或多 libc 项目时漂移。

## 2. 职责

| 层 | 职责 | 不负责 |
|---|---|---|
| cnb | 定义 target 键、builder/runtime 镜像 | 应用 wheel 目录 |
| buildpack | 计算 target，用它定位缓存、选择 Python ABI | — |
| bksmartpacker | 整理应用 wheel 到 pymirror、执行 lifecycle | 定义 target |
| just / 项目入口 | 构建镜像、选择 platform | 解析 wheel 标签 |

结论：

```text
wheel staging 留在 bksmartpacker
target 由 buildpack 在容器内计算（uname -m + BP_BUILDER_LIBC）
```

## 3. 契约

### 3.1 target 定义（已实施）

target 是容器环境（builder 镜像）的属性，由 buildpack 在容器内计算：

```text
<arch>  容器内 uname -m（= builder 镜像架构；QEMU 下也是镜像架构）
<libc>  builder 镜像 ENV 的 BP_BUILDER_LIBC；缺省探测
          ↓
target = linux-<arch>-<libc>
```

理由：单架构二进制 + 任意架构镜像即可覆盖多架构构建（QEMU 模拟下工具链
必须与镜像同架构）；`--platform` 只决定 CNB 目标平台声明（`CNB_TARGET_*`），
两者不一致属交叉编译。

### 3.2 不设平台下发通道

原提案的 `CNBX_CACHE_TARGET`（bksmartpacker 写入 platform env）已删除：
buildpack 在容器内就能算出 target，不需要平台算一遍再传。

### 3.3 libc 来源

libc = builder 镜像 ENV `BP_BUILDER_LIBC`；未声明时 `_detect_libc()` 探测
（`/etc/alpine-release`、`ld-musl`）。

## 4. 数据流

```text
容器内
  uname -m
  BP_BUILDER_LIBC
        ↓
buildpack cache_target() = linux-<arch>-<libc>
        ↓
targets/<target>/python/uv 等
```

## 5. 环境变量

| 变量 | 归属 | 说明 |
|---|---|---|
| `BKS_CACHE_HOST_DIR` | 宿主 | cache 根 |
| `BKS_WHEELS_DIR` | 宿主 | 本地 wheel 输入 |
| `BKS_PY_WHEELS_ROOT` | builder | pymirror 根 |
| `BP_BUILDER_LIBC` | builder | 镜像 libc |

target 不需要环境变量传递。

## 6. 实施步骤

```text
1. 单一 target：buildpack 容器内计算（uname -m + BP_BUILDER_LIBC）
2. 不设平台下发通道（CNBX_CACHE_TARGET 已删）
3. pymirror wheel 缓存待实施
```

## 7. 校验

target 由容器内 `uname -m` + `BP_BUILDER_LIBC` 计算，无需校验输入缺失。

## 8. review 遗漏项

以下问题当前方案也需要注意：

### 8.1 free-threaded Python

buildpack 当前：

```sh
cp{major}{minor}
```

无法区分：

```text
cp313
cp313t
```

应从解释器读取 ABI：

```text
sysconfig.get_config_var("SOABI")
```

或读取 `sys.abiflags`，生成正确的 tag。

### 8.2 abi3 兼容性

`common/abi3` 不能混放不同最低版本：

```text
cp39-abi3
cp311-abi3
```

需要按最低版本拆分，或只放最低支持版本。

### 8.3 `PIP_FIND_LINKS` 空格

当前按空格拆路径：

```sh
for d in ${find_links}
```

路径含空格会拆错。

建议：

```text
约定缓存路径不含空格
或改用换行/冒号分隔
```

### 8.4 target 与平台不一致（已实施）

target 取自 builder 镜像，与 `--platform`/`CNB_TARGET_*` 是两回事：
两者不一致属交叉编译（合法）。bksmartpacker 在启动时比对
target 平台与 `--platform`，不一致只告警，不拦。

### 8.5 并发 staging

`pymirror/local-<hash>` 当前直接写。

需要：

```text
local-<hash>.tmp-<pid>
→ 完整写入
→ rename
```

避免并发构建读到半写入 wheel。

### 8.6 cache 清理

`local-<hash>` 会随时间累积。当前设计不自动清理，需要明确：

```text
由使用方清理
或按最后访问时间淘汰
```

### 8.7 sdist

`BKS_WHEELS_DIR` 只处理 `.whl`。

sdist 仍由 uv 下载/构建，进入 `python/uv`。

### 8.8 多模块 Python 版本

一个构建组可能包含多个模块，但 `sourceDir` 相同、buildpack 相同。

`PIP_FIND_LINKS` 以 buildpack 实际解释器为准，不能按模块名选择。

## 9. 非目标

- 不把 wheel staging 移到 cnb
- 不改变 buildpack 版本解析
- 不引入新的包管理器
- 不自动扫描应用目录

## 10. 结论

```text
wheel 整理：bksmartpacker
target：buildpack 在容器内计算（uname -m + BP_BUILDER_LIBC）
不做 CNBX_CACHE_TARGET 下发通道
```

其次才是 free-threaded、abi3、原子写入等细节。
