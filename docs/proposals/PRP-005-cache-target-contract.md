# cache target 契约与职责边界

> 状态：**部分实施**：target 契约已落地（单一 target、从 builder 镜像推导、
> 经 platform env `CNBX_CACHE_TARGET` 下发）；pymirror wheel 缓存仍待实施。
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
| cnb | 定义 target 键、pipeline libc、builder/runtime 镜像 | 应用 wheel 目录 |
| buildpack | 使用 target 定位缓存、选择 Python ABI | 决定项目 libc |
| bksmartpacker | 整理应用 wheel 到 pymirror、执行 lifecycle | 定义 target 键 |
| just / 项目入口 | 从 pipeline 取 libc，传递 target | 解析 wheel 标签 |

结论：

```text
wheel staging 留在 bksmartpacker
target 键权威来源在 cnb / 项目配置
buildpack 只消费 target
```

## 3. 契约

### 3.1 target 来源（已实施）

target 不再由宿主传入，也不是 `--platform`：它是 **builder 镜像的属性**。

```text
<arch>  builder 镜像架构（bksmartpacker image inspect）
<libc>  builder 镜像 ENV 的 BP_BUILDER_LIBC
          ↓
target = linux-<arch>-<libc>
```

理由：工具链（SDK / 解释器 / 运行时）要在壳里跑，必须与壳同架构；
`--platform` 只决定产物平台声明（`CNB_TARGET_*`），两者不一致属交叉编译。

### 3.2 builder 内协议（已实施）

```text
CNBX_CACHE_TARGET=linux-amd64-gnu
```

由 bksmartpacker 写入 platform env（`/platform/env/CNBX_CACHE_TARGET`）。

用途：

```text
pip-install / cpython / npm 等 buildpack 统一读取
```

buildpack 的 `cache_target()`：

```text
CNBX_CACHE_TARGET 优先
否则本地兜底（容器内 uname -m + 探测 libc）
```

### 3.3 libc 来源（已实施）

```text
libc = builder 镜像 ENV BP_BUILDER_LIBC
```

镜像没声明该变量时，bksmartpacker 不下发 `CNBX_CACHE_TARGET`，
buildpack 本地兜底探测（`_detect_libc()`）。

## 4. 数据流

```text
builder 镜像
  arch（image inspect）
  BP_BUILDER_LIBC（镜像 ENV）
        ↓
bksmartpacker
  CNBX_CACHE_TARGET=linux-<arch>-<libc>   （写 platform env）
        ↓
buildpack
  cache_target() 直接采用
  targets/<target>/python/uv 等
```

## 5. 环境变量

| 变量 | 归属 | 说明 |
|---|---|---|
| `BKS_CACHE_HOST_DIR` | 宿主 | cache 根 |
| `BKS_CACHE_TARGET` | 宿主 | target 键 |
| `BKS_TARGET_LIBC` | 宿主 | 过渡期 libc 覆盖 |
| `BKS_WHEELS_DIR` | 宿主 | 本地 wheel 输入 |
| `CNBX_CACHE_TARGET` | builder | buildpack 读取的 target |
| `BKS_PY_WHEELS_ROOT` | builder | pymirror 根 |

`CNBX_CACHE_TARGET` 只由 bksmartpacker 注入，不让用户直接设置。

## 6. 实施步骤

```text
1. env 增加 BKS_CACHE_TARGET / BKS_TARGET_LIBC / CNBX_CACHE_TARGET
2. just package 解析 pipeline libc，计算 target
3. bksmartpacker 使用 BKS_CACHE_TARGET
4. pkg/wheels 的 Target 改为接收 target，不再拼 gnu
5. runBuild 注入 CNBX_CACHE_TARGET
6. buildpack cache_target() 优先读 CNBX_CACHE_TARGET
7. 测试 amd64 / arm64 / musl
```

## 7. 校验

```text
BKS_CACHE_TARGET 缺失
  → bksmartpacker 报错，还是回退？
```

建议：

```text
just package 必须提供
直接调用 bksmartpacker 允许回退到 platform+gnu，并 warning
```

避免静默写错 target。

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
target 权威：cnb / pipeline
target 消费：bksmartpacker + buildpack
```

当前最需要补的是：

```text
BKS_CACHE_TARGET / CNBX_CACHE_TARGET 的单一来源
```

其次才是 free-threaded、abi3、原子写入等细节。
