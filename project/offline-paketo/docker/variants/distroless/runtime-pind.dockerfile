# syntax=docker/dockerfile:1
# runtime-pind：distroless/static（无 glibc）+ busybox + podman-static（静态二进制）
ARG BASE_IMAGE_TAG
ARG BUNDLE_ARCH=linux-amd64
ARG PODMAN_STATIC_VERSION
ARG PODMAN_STATIC_ARCH=amd64
ARG BUSYBOX_VERSION

FROM scratch AS prep
ARG BUNDLE_ARCH
ARG BUSYBOX_VERSION
ARG PODMAN_STATIC_VERSION
ARG PODMAN_STATIC_ARCH

COPY --from=bundle /${BUNDLE_ARCH}/binaries/busybox-static/${BUSYBOX_VERSION}/busybox /bin/busybox
# OCI 格式会忽略 SHELL，先建立 /bin/sh 供构建期 RUN 使用
RUN ["/bin/busybox", "ln", "-sf", "/bin/busybox", "/bin/sh"]

COPY --from=bundle /${BUNDLE_ARCH}/binaries/podman-static/${PODMAN_STATIC_VERSION}/podman-linux-${PODMAN_STATIC_ARCH}.tar.gz /tmp/podman-static.tar.gz
COPY --from=runtime common/runtime-pind-entrypoint.sh /out/usr/local/bin/runtime-pind-entrypoint

RUN set -eux; \
    busybox mkdir -p /out/bin /out/usr/local/bin /out/etc/containers; \
    busybox tar -xzf /tmp/podman-static.tar.gz --strip-components=1 -C /out; \
    busybox rm -f /tmp/podman-static.tar.gz; \
    busybox cp /bin/busybox /out/bin/busybox; \
    busybox chmod +x /out/bin/busybox /out/usr/local/bin/runtime-pind-entrypoint; \
    for c in sh mkdir rm dirname chmod cat ln test; do busybox ln -sf /bin/busybox /out/bin/$c; done

FROM ${BASE_IMAGE_TAG}
COPY --from=prep /out /
ENV PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
ENTRYPOINT ["/usr/local/bin/runtime-pind-entrypoint"]
