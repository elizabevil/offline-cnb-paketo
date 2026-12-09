# runtime 镜像变体测试

每个变体一个脚本：

```text
runtime-pind-debian.sh
runtime-pind-distroless.sh
runtime-dind-debian.sh
runtime-dind-distroless.sh
```

运行：

```bash
just component=pind variant=distroless image-test
just images-test
```

依赖：

- 对应 runtime bundle 已构建
- podman
- dind 测试需要 docker CLI
