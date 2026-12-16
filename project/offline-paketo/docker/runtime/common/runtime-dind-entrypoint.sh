#!/bin/sh
set -eu

# distroless 只有 busybox：显式调 /bin/busybox，不依赖 applet 链接的 argv[0]
if [ -x /bin/busybox ]; then
  mkdir() { /bin/busybox mkdir "$@"; }
  dirname() { /bin/busybox dirname "$@"; }
  rm() { /bin/busybox rm "$@"; }
fi

socket="${BKS_RUNTIME_SOCKET:-/cnb/work/run/docker.sock}"
cache_root="${BKS_RUNTIME_CONTAINER_ROOT:-/layers/cache}"

# data-root 必须跨构建保留并与 /cnb/work 隔离。
if [ -d "$cache_root" ]; then
  data_root="${BKS_RUNTIME_STORAGE_ROOT:-$cache_root/docker/data}"
else
  data_root="${BKS_RUNTIME_STORAGE_ROOT:-/tmp/cnb-runtime/docker/data}"
fi
# runroot 只放 pid/socket 等临时状态，必须随构建清理，不能留在持久卷里。
run_root="${BKS_RUNTIME_RUNROOT:-/cnb/work/runtime/docker}"
rm -f "$run_root/docker.pid"

mkdir -p "$data_root" "$run_root" "$(dirname "$socket")"

# 不启用 TLS；由构建器通过 unix socket 访问。
export DOCKER_TLS_CERTDIR=""

exec dockerd \
  --host "unix://${socket}" \
  --data-root "$data_root" \
  --exec-root "$run_root" \
  --pidfile "$run_root/docker.pid" \
  --storage-driver=vfs \
  --iptables="${CNBX_DIND_IPTABLES:-false}" \
  --ip6tables="${CNBX_DIND_IPTABLES:-false}" \
  --ip-forward="${CNBX_DIND_IP_FORWARD:-false}" \
  --bridge="${CNBX_DIND_BRIDGE:-none}" \
  --userland-proxy=false
