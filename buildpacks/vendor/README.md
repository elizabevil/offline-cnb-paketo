# vendor：官方 buildpack 二进制

这里的目录**不入库**（见仓库根 `.gitignore`），由 `just vendor-official` 从
官方 builder 镜像里提取。它们与 `buildpacks/paketo/` 下的自研 buildpack 一起
参与 `cnb buildpack layout`，最终进 builder 镜像的 `/cnb/buildpacks/`。

## 为什么放这里而不是 `buildpacks/paketo/`

- 体积：官方 Go buildpack 单个二进制 68–82 MB（内嵌离线依赖），入库会让仓库膨胀数百 MB
- 校验范围：`cnb check` 只扫 `buildpacks/paketo/`（自研、Buildpack API 0.12）；
  官方组件的 API 可能是 0.7/0.8，不该受我们的规则约束

## 当前收录

| 目录 | 版本 | 提供 |
|---|---|---|
| `paketo-buildpacks_python-start` | 0.18.6 | 启动进程生成（官方逻辑原样复用） |

`pip` 没有 vendor：官方版构建期要访问 `artifacts.paketo.io` 下载 pip，离线不可用；
自研版（`buildpacks/paketo/pip`）用 uv + 解释器自带 `ensurepip/_bundled`，零网络。

`poetry` / `poetry-install` 也没有 vendor：poetry CLI 的依赖集（dulwich/keyring 等
约 20 个包）离线无法保证可得；改为自研 `buildpacks/paketo/poetry-install`
（uv + poetry-core 后端，find-links 离线可用）。

`poetry-run` 暂未收录：`python-start` 的 plan 已含 poetry 分支
（cpython + poetry + poetry-venv），足以生成 poetry 应用的启动进程；
`poetry-run` 需要更明确的触发条件后再评估。

## 刷新步骤

```bash
# 1. 先有官方 builder 镜像（与 builder-jammy-base 的 pin 版本一致）
podman pull swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/paketobuildpacks/builder-jammy-base:0.4.681

# 2. 提取（会覆盖本目录对应组件）
just vendor-official
```

`bin/detect`、`bin/build` 是指向 `bin/run` 的符号链接，提取时必须保留
（`cp -a` 或 `tar` 均可），否则 lifecycle 找不到入口。
