# runtime 镜像消费说明

runtime-pind / runtime-dind 由 `project/offline-paketo/docker/runtime` 生产，
BK 项目只消费 `bundle/<platform>/images/` 中的产物。

## 加载

```bash
sh docker/runtime/load.sh pind /path/to/bundle/linux-amd64/images/runtime-pind-debian.tar
sh docker/runtime/load.sh dind /path/to/bundle/linux-amd64/images/runtime-dind-debian.tar
```

归档路径由流水线传来——脚本阶段的 argv 是 `${artifact.<id>}`，路径的唯一来源是
`[[images]].artifact`；`load.sh` 不再自己拼 bundle 路径。

归档由 producer 的流水线产出（`<stage>.save@<target>`），附同名 `.sha256`，
`load.sh` 在加载前会校验。

## 约定了什么

- 产物位置：`bundle/<platform>/images/`
- 产物名：`runtime-<component>-<variant>.tar`
- 镜像入口：由 producer 的 Dockerfile 保证
- BK 不构建 runtime，只加载

## 镜像契约

BK 的 `project/offline-paketo-bk/pipeline.toml` 中 runtime 条目**没有 image 阶段**
（即"本项目消费"），对应的加载动作是 `[[stages.script]]` 阶段（`docker/runtime/load.sh`）。
契约规范见 [PRT-004-pipeline-protocol.md](../../../../docs/design/base/protocol/PRT-004-pipeline-protocol.md)。
