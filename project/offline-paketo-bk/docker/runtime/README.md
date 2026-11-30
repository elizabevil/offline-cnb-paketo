# runtime 镜像消费说明

runtime-pind / runtime-dind 由 `project/offline-paketo/docker/runtime` 生产，
BK 项目只消费 `bundle/<platform>/images/` 中的产物。

## 加载

```bash
sh docker/runtime/load.sh pind linux-amd64
sh docker/runtime/load.sh dind linux-amd64
```

变体：

```bash
RUNTIME_VARIANT=distroless sh docker/runtime/load.sh pind linux-amd64
```

默认 `debian`；如果 `<component>-<variant>.tar` 不存在，回退到旧的无变体
`<component>.tar`。

## 约定了什么

- 产物位置：`bundle/<platform>/images/`
- 产物名：`runtime-<component>-<variant>.tar`
- 镜像入口：由 producer 的 Dockerfile 保证
- BK 不构建 runtime，只加载

## images.toml

BK 的 `docker/images.toml` 中 runtime 条目为 `mode = "consume"`。
