#!/usr/bin/env bash
# Debian 13 上安装并启动测试用容器运行时。
# 用法：bash script/setup-runtime.sh [podman|docker]
set -euo pipefail

user_name="$(id -un)"

case "${1:-podman}" in
  podman)
    sudo apt-get update
    sudo apt-get install -y podman qemu-user-static
    grep -q "^${user_name}:" /etc/subuid || \
      sudo usermod --add-subuids 100000-165535 --add-subgids 100000-165535 "${user_name}"
    systemctl --user enable --now podman.socket 2>/dev/null || true
    podman --version
    ;;
  docker)
    sudo apt-get update
    sudo apt-get install -y docker.io qemu-user-static
    sudo systemctl enable --now docker
    sudo usermod -aG docker "${user_name}"
    docker --version
    ;;
  *)
    echo "用法：$0 [podman|docker]" >&2
    exit 2
    ;;
esac
