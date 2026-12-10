# 与 offline-paketo 的差异

> 状态：**当前实现**。

两个项目是**递进关系**：`offline-paketo` 是纯 CNB 离线构建，本项目在其之上
增加 BK 平台契约。目录结构保持一致，差异如下。

| 维度 | offline-paketo | offline-paketo-bk |
|---|---|---|
| 目标平台 | CNB / pack | BK PaaS |
| 产物 | 完整镜像（含 OS） | **只含应用层**（run=scratch） |
| 入口契约 | `cnb pipeline run` | `cnb pipeline run` + `lifecycle-entrypoint.sh`（BK 契约） |
| 交付形式 | 镜像 tag | s-mart.tar.gz（bksmartpacker 打包） |
| 测试夹具 | `project/offline-paketo/fixtures`（普通应用） | `project/offline-paketo-bk/fixtures`（含 `app_desc.yaml`，BK 结构） |
| 特有文档 | — | `project/offline-paketo-bk/docs/`（使用说明），设计见 `docs/design/projects/offline-paketo-bk/` |

## 保持不变（刻意一致）

- `pipeline.toml` / `justfile` 的位置与职责
- 仓库级 `buildpacks/paketo/` 的组件（同一套自研实现）
- 离线优先级：挂载运行时 → `/layers/cache` → 镜像源
- 仓库级 `bundle/` 与 `project/*/pipeline.toml` 配置方式

## 命名差异（只做加法，不改名）

| 文件 | paketo | paketo-bk |
|---|---|---|
| Dockerfile | `docker/variants/<variant>/base.dockerfile` / `builder.dockerfile` | 同左 |
| 镜像契约 | `pipeline.toml` 的 `[[images.contracts]]`（v2 起不再有 images.toml） | 同左 |

> 两项目目录与变体结构保持一致，tag 前缀分别为 `offline-paketo` 与 `offline-paketo-bk`。

## 层包导出：默认走 layout

podman 下 lifecycle 的 `-daemon` 有单连接限制，因此 BK 默认走 layout：

```
容器内：exporter -layout → /layers/oci
        cnb 打包镜像目录 → /cnb-layer/<group>.tar（挂载自宿主）
宿主：  bksmartpacker 按构建组写 <group>.tar + artifact.json → s-mart.tar.gz
```

`BKS_IMAGE_EXPORT_MODE=daemon` 才会退回 `image save`（仅真 dockerd）。
cnb 不读 `BKS_*` 变量；`BKS_*` 是 bksmartpacker 自己的开关。
