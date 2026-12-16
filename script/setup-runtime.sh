#!/usr/bin/env bash
# 在 Debian 13 (trixie) 上安装并启动测试需要的容器运行时。
#
# 用法：bash script/setup-runtime.sh [podman|docker|all]
#   默认 podman（项目主用，rootless，无需 daemon）
# 前置：Debian 13；非 root 需要 sudo。
set -euo pipefail

target="${1:-podman}"
case "${target}" in
  podman|docker|all) ;;
  *) echo "用法：$0 [podman|docker|all]" >&2; exit 2 ;;
esac

if [ -r /etc/os-release ]; then . /etc/os-release; fi
if [ "${ID:-}" != "debian" ] || [ "${VERSION_ID:-}" != "13" ]; then
  echo "仅支持 Debian 13（检测到 ${PRETTY_NAME:-unknown}）" >&2
  exit 1
fi

if [ "$(id -u)" -ne 0 ] && ! command -v sudo >/dev/null 2>&1; then
  echo "需要 root 或 sudo" >&2
  exit 1
fi
as_root() { if [ "$(id -u)" -eq 0 ]; then "$@"; else sudo "$@"; fi; }
user_name="$(id -un)"
have_systemd=0
[ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1 && have_systemd=1

want_podman=0 want_docker=0
case "${target}" in
  podman) want_podman=1 ;;
  docker) want_docker=1 ;;
  all) want_podman=1; want_docker=1 ;;
esac

echo "── 安装 qemu-user（arm64 镜像测试需要）──"
as_root apt-get update
as_root apt-get install -y qemu-user-static

if [ "${want_podman}" -eq 1 ]; then
  echo "── 安装 podman ──"
  as_root apt-get install -y podman uidmap slirp4netns fuse-overlayfs
  # rootless 子 uid/gid 映射（该用户还没有条目时补上）
  if [ -n "${user_name}" ] && ! grep -q "^${user_name}:" /etc/subuid 2>/dev/null; then
    as_root usermod --add-subuids 100000-165535 --add-subgids 100000-165535 "${user_name}"
  fi
  # pack 需要 Docker API：有 systemd user session 就用 socket 服务
  if [ "${have_systemd}" -eq 1 ] && systemctl --user show >/dev/null 2>&1; then
    systemctl --user enable --now podman.socket 2>/dev/null || true
  else
    echo "  · 无 systemd --user；pack 测试会自动临时拉起 podman system service"
  fi
fi

if [ "${want_docker}" -eq 1 ]; then
  echo "── 安装 docker ──"
  as_root apt-get install -y docker.io
  if [ "${have_systemd}" -eq 1 ]; then
    as_root systemctl enable --now docker
  else
    echo "  · 无 systemd；docker 未自动启动（需要 dockerd）"
  fi
  if ! id -nG "${user_name}" 2>/dev/null | grep -qw docker; then
    as_root usermod -aG docker "${user_name}"
    echo "  · 已把 ${user_name} 加入 docker 组（重新登录后生效，或 newgrp docker）"
  fi
fi

echo "── 验证 ──"
if [ "${want_podman}" -eq 1 ]; then command -v podman >/dev/null 2>&1 && podman --version; fi
if [ "${want_docker}" -eq 1 ]; then command -v docker >/dev/null 2>&1 && docker --version; fi
if [ -d /proc/sys/fs/binfmt_misc ]; then
  ls /proc/sys/fs/binfmt_misc 2>/dev/null | grep -qi aarch64 && echo "  ✓ qemu-user aarch64 binfmt 已注册"
fi
