# offline-paketo-bk 使用说明

> 本目录只放**使用**。需求、架构、决策在
> [`docs/design/projects/offline-paketo-bk/`](../../../docs/design/projects/offline-paketo-bk/README.md)。

## 常用命令

在仓库根执行：

```bash
just --justfile project/offline-paketo-bk/justfile <recipe>
```

构建 builder：

```bash
just builder              # debian builder
just builder distroless   # distroless builder
```

打包应用（builder 需已存在）：

```bash
just smart /path/to/app
just smart                # 使用默认 fixtures/single
```

打包协议与参数详见 [packaging.md](packaging.md)。

非 root 测试入口：

```bash
just test-quick
just test-runtime pind debian debian layout
just test-runtime dind debian debian layout
just test-runtime dind distroless debian daemon
```

`test-runtime` 参数顺序：

```text
component runtime_variant builder_variant export
```

根目录转发：

```bash
just test-bk-quick
just test-bk-runtime pind debian debian layout
```

## 环境变量

| 变量 | 默认 | 说明 |
|---|---|---|
| `BKS_APP` / `S_MART_SRC` | `fixtures/single` | 应用目录 |
| `BKS_PLATFORM` | 宿主架构 | `linux/amd64` 或 `linux/arm64` |
| `BKS_PACKAGING_VERSION` | `v2` | 打包协议 `v1` / `v2` |
| `BUILDER_IMAGE` | `localhost/offline-paketo-bk/builder:<arch>-debian` | builder 镜像 |
| `CNB_CACHE_DIR` | `.cache/bk-cache` | 跨构建缓存 |
| `S_MART_OUT` | `dist/<platform>` | 产物目录 |

## 产物

```text
dist/<platform>/s-mart.tar.gz
.cache/tests/offline-paketo-bk/<platform>/
```
