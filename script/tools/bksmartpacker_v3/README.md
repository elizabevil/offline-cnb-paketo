# bksmartpacker_v3（内部 fork）

把基于 `app_desc.yaml` 的应用构建成蓝鲸 PaaS3.0 的 S-Mart 包。

本目录是上游 `bksmartpacker_v3` 的 fork：

- 上游来源与基线见 [NOTICE](NOTICE)
- 架构与执行链路见 [ARCHITECTURE.md](ARCHITECTURE.md)
- 与官方差异见 [`docs/design/components/bksmartpacker/DES-017-vs-upstream.md`](../../../docs/design/components/bksmartpacker/DES-017-vs-upstream.md)
- 维护与升级见 [`docs/design/components/bksmartpacker/DES-015-fork.md`](../../../docs/design/components/bksmartpacker/DES-015-fork.md)

## 功能

- 读 `app_desc.yaml`，按模块生成 CNB 构建计划
- 在构建容器内执行 lifecycle（detect / build / analyze / export）
- 导出 `layout`（默认）或 `daemon`
- 支持 docker / podman 与目标平台
- 组装 `.Version=cnb-image-layers` 的 S-Mart 包

命令与参数见 [`docs/guides/binaries/GUD-002-bksmartpacker.md`](../../../docs/guides/binaries/GUD-002-bksmartpacker.md)。

## 代码逻辑

```text
cmd/bksmartpacker/   # 入口
pkg/cli/             # 参数解析
pkg/cmd/             # build / inspect 编排
pkg/builder/         # 构建计划与执行器
pkg/source/          # 源码 tar 打包
pkg/plan/            # 模块分组与构建计划
pkg/model/           # 协议 schema 与构建参数
pkg/fsutil/          # 文件复制
pkg/archive/         # tar/tar.gz 归档
pkg/log/             # 日志
```

产物：`script/bin/bksmartpacker-<os>-<arch>`。
