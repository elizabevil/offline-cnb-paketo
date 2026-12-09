# cnb 单二进制与注入边界

> 状态：**已确认**。不再拆分 `cnb` / `cnb-build`。

## 1. 决策

保持单个 `cnb` 二进制。

不做：

```text
cnb / cnb-build
cnb / cnb-image
按命令拆二进制
```

原因：

```text
builder 需要完整 lifecycle
完整二进制仍要进 builder
拆分只缩小宿主 CI，不缩小 builder
增加构建目标、资产、版本、注入路径
收益不成立
```

## 2. 单二进制范围

```text
materials
config
check
generate
buildpack
pipeline
lifecycle
image
sbom
version
```

## 3. 注入边界

| 产物 | cnb |
|---|---|
| offline-paketo builder | 是，`/cnb/tools/cnb` |
| offline-paketo base | 否 |
| offline-paketo runtime | 否 |
| offline-paketo-bk builder | 是，`/cnb/tools/cnb` |
| offline-paketo-bk base | 否 |
| offline-paketo-bk runtime | 否 |
| 交付包 | 是，`bin/cnb` |

builder 内路径统一：

```text
/cnb/tools/cnb
```

## 4. 两个子项目的 CI

### offline-paketo

```text
cnb materials fetch
cnb check
cnb generate buildpack-order
cnb buildpack layout
cnb pipeline run
cnb image build
cnb image save
```

### offline-paketo-bk

```text
cnb materials fetch
cnb check
cnb image load
cnb pipeline run
cnb image build
bksmartpacker
```

## 5. 体积优化边界

不通过拆二进制解决。

可评估：

```text
imagefmt 外部化（skopeo/podman/umoci）
删除未使用命令
UPX（仅发布压缩，非默认）
```

但 12 MB 不是 builder 镜像的主要体积来源，优先级低于镜像层和 runtime 优化。
