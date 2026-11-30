# syntax=docker/dockerfile:1
# runtime-dind：distroless/static（无 glibc）+ busybox + docker-static（静态二进制）
ARG BASE_IMAGE_TAG
ARG BUNDLE_ARCH=linux-amd64
ARG DOCKER_VERSION
ARG BUSYBOX_VERSION

FROM scratch AS prep
ARG BUNDLE_ARCH
ARG BUSYBOX_VERSION
ARG DOCKER_VERSION
ARG BUSYBOX_VERSION

COPY --from=bundle /${BUNDLE_ARCH}/binaries/busybox-static/${BUSYBOX_VERSION}/busybox /bin/busybox
# OCI 格式会忽略 SHELL，先建立 /bin/sh 供构建期 RUN 使用
RUN ["/bin/busybox", "ln", "-sf", "/bin/busybox", "/bin/sh"]

COPY --from=bundle /${BUNDLE_ARCH}/binaries/docker/${DOCKER_VERSION}/docker/ /out/usr/local/bin/
COPY --from=runtime common/runtime-dind-entrypoint.sh /out/usr/local/bin/runtime-dind-entrypoint

RUN set -eux; \
    busybox mkdir -p /out/bin /out/usr/local/bin; \
    busybox cp /bin/busybox /out/bin/busybox; \
    busybox chmod +x /out/bin/busybox /out/usr/local/bin/runtime-dind-entrypoint /out/usr/local/bin/*; \
    for c in sh mkdir rm dirname chmod cat ln test; do busybox ln -sf /bin/busybox /out/bin/$c; done

FROM ${BASE_IMAGE_TAG}
COPY --from=prep /out /
ENV PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
ENTRYPOINT ["/usr/local/bin/runtime-dind-entrypoint"]
