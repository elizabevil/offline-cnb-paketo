# 宿主 `.cache` 操作约束

> 项目级约束，可随时修改。布局与生命周期定义见
> [DES-004-cache-layout](../design/base/DES-004-cache-layout.md)「宿主侧 `.cache`」，
> 本文只写操作边界，不复制布局表。

## 可删性

| 目录 | 什么时候可以删 | 命令 |
|---|---|---|
| `runs/`（产物、日志、scratch） | 随时 | `just ... cache-prune` |
| `deps/`（wheelhouse、上游源码） | 不再需要离线复跑时 | `just ... cache-prune deps` |
| `project/`（构建缓存） | 只影响首次构建速度 | `just ... cache-prune all` |
| `toolchain/`（Go/uv 工具） | 需要重编工具时 | `cache-prune all` 会一并删除 |

## 常用命令

```bash
cd /home/debi/IdeaProjects/Learn-cnb-paketo/project/offline-paketo-bk
just cache-size          # 按层看占用
just cache-prune         # 清单次产物/日志/scratch（日志保留 14 天）
```

## 约束

1. `.cache` 全部 gitignore，**不得入库**（`.gitignore` 有 `/.cache/`）
2. 路径默认值由 `project/offline-paketo-bk/justfile` 与 `tests/lib/matrix.sh` 提供，
   环境变量名不变（`BKS_TEST_*`、`BKS_CACHE_HOST_DIR`、`BKS_PACKAGE_LOG`）
3. 需要临时验证产物时放 `runs/offline-paketo-bk/scratch/`，不要新增顶层目录
