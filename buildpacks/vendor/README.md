# vendor：官方 buildpack 二进制

这里的目录**不入库**（见仓库根 `.gitignore`），由 `just vendor-official` 从
官方 builder 镜像里提取。它们与 `buildpacks/paketo/` 下的自研 buildpack 一起
参与 `cnb buildpack layout`，最终进 builder 镜像的 `/cnb/buildpacks/`。

## 为什么放这里而不是 `buildpacks/paketo/`

- 体积：官方 Go buildpack 单个二进制 68–82 MB（内嵌离线依赖），入库会让仓库膨胀数百 MB
- 校验范围：`cnb check` 只扫 `buildpacks/paketo/`（自研、Buildpack API 0.12）；
  官方组件的 API 可能是 0.7/0.8，不该受我们的规则约束

## 当前收录

（暂无）

`pip` 已改为自研离线实现（`buildpacks/paketo/pip`，用 uv + 解释器自带
`ensurepip/_bundled`，零网络）；本目录留给官方逻辑必须原样复用的组件
（如后续的 `poetry` / `python-start`）。

## 刷新步骤

```bash
# 1. 先有官方 builder 镜像（与 builder-jammy-base 的 pin 版本一致）
podman pull swr.cn-north-4.myhuaweicloud.com/ddn-k8s/docker.io/paketobuildpacks/builder-jammy-base:0.4.681

# 2. 提取（会覆盖本目录对应组件）
just vendor-official
```

`bin/detect`、`bin/build` 是指向 `bin/run` 的符号链接，提取时必须保留
（`cp -a` 或 `tar` 均可），否则 lifecycle 找不到入口。
