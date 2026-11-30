# 定制 base-debian13：保留 glibc，同时补 busybox 与最小用户管理工具。
ARG BASE_IMAGE=gcr.io/distroless/base-debian13
ARG PREP_IMAGE

FROM ${PREP_IMAGE} AS prep

RUN apt-get update && apt-get install -y --no-install-recommends \
    busybox-static \
    ca-certificates \
    && rm -rf /var/lib/apt/lists/*

FROM ${BASE_IMAGE}

COPY --from=prep /bin/busybox /bin/busybox
COPY --from=prep /etc/ssl/certs /etc/ssl/certs
COPY docker/variants/distroless/useradd.sh /usr/sbin/useradd

# OCI 格式会忽略 SHELL，先建立 /bin/sh，后续 RUN 才能执行。
RUN ["/bin/busybox", "ln", "-sf", "/bin/busybox", "/bin/sh"]

RUN printf 'PRETTY_NAME="Debian GNU/Linux 13 (trixie)"\nNAME="Debian GNU/Linux"\nVERSION_ID="13"\nVERSION="13 (trixie)"\nVERSION_CODENAME=trixie\nID=debian\nHOME_URL="https://www.debian.org/"\n' > /etc/os-release; \
    printf '13.0\n' > /etc/debian_version

LABEL io.buildpacks.base.distro.name="debian" \
      io.buildpacks.base.distro.version="13"

RUN set -eux; \
    /bin/busybox mkdir -p /usr/sbin /etc; \
    /bin/busybox chmod +x /usr/sbin/useradd; \
    for c in sh mkdir rm chmod ln cp mv cat test tar gzip chown id su; do \
      /bin/busybox ln -sf /bin/busybox /bin/$c; \
    done

ENV PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
