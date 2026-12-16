# 容器运行时准备（Debian 13）

> 状态：**当前实现**。
> 测试（e2e / runtime / 语言矩阵）需要可用的容器运行时：podman 或 docker；
> arm64 镜像还需要 qemu-user。本文给 Debian 13 (trixie) 上的安装与启动命令。

## 一键安装

```bash
bash /home/debi/IdeaProjects/Learn-cnb-paketo/script/setup-runtime.sh          # podman（默认）
bash /home/debi/IdeaProjects/Learn-cnb-paketo/script/setup-runtime.sh docker   # 只装 docker
bash /home/debi/IdeaProjects/Learn-cnb-paketo/script/setup-runtime.sh all      # podman + docker
```

脚本会：apt 安装 `qemu-user-static`；按参数安装 podman（+ uidmap/slirp4netns/fuse-overlayfs）
或 docker.io；补 rootless 的 subuid/subgid 映射；启用 podman.socket / docker 服务；
最后打印版本与 qemu binfmt 状态。

## 手动命令

### podman（rootless，无需 daemon）

```bash
sudo apt-get update
sudo apt-get install -y podman uidmap slirp4netns fuse-overlayfs qemu-user-static

# rootless 子 uid/gid（/etc/subuid 里没有当前用户时）
sudo usermod --add-subuids 100000-165535 --add-subgids 100000-165535 "$USER"

# 可选：pack 走 Docker API，需要 podman socket
systemctl --user enable --now podman.socket

podman --version
```

podman 本身**不用启动**（daemonless）。缺 socket 时，测试脚本会临时拉起
`podman system service`（见 `test/lib/common.sh` 的 `pack_docker_host`）。

验证 rootless：

```bash
podman info --format '{{.Host.Security.Rootless}}'   # 期望 true
podman unshare id                                    # 期望能进入 userns
```

### docker

```bash
sudo apt-get update
sudo apt-get install -y docker.io
sudo systemctl enable --now docker
sudo usermod -aG docker "$USER"     # 重新登录后生效（或 newgrp docker）
docker --version
```

### qemu-user（arm64 镜像）

```bash
sudo apt-get install -y qemu-user-static
ls /proc/sys/fs/binfmt_misc | grep aarch64        # 期望有 qemu-aarch64 条目
podman run --rm --platform linux/arm64 debian:trixie-slim uname -m   # 期望 aarch64
```

## 验证

| 命令 | 预期 |
|---|---|
| `podman --version` | `podman version 5.4.x` |
| `docker --version` | `Docker version 26.x` |
| `podman run --rm --platform linux/arm64 debian:trixie-slim uname -m` | `aarch64` |

装完即可跑测试，例如：

```bash
cd /home/debi/IdeaProjects/Learn-cnb-paketo && just platform=linux-arm64 tools
```
