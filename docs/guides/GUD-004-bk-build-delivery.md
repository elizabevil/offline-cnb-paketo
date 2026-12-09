# BK 构建方案交付包

> 面向其他团队/CI 的离线交付。不是应用 s-mart 包。

## 1. 交付物

```text
offline-paketo-bk-<version>-<arch>-<variant>/
├── README.md
├── assets.toml
├── SHA256SUMS
├── bin/
│   ├── bksmartpacker-linux-<arch>
│   └── cnb-linux-<arch>
├── images/
│   └── images-<arch>-<variant>.tar    # builder + runtime 共享层，单归档
└── assets.toml
```

## 2. 生成

在仓库内：

```bash
cd project/offline-paketo-bk
just deliver_version=1.0.0 variant=debian deliver
```

默认缺少 runtime 镜像会失败。调试时可显式跳过：

```bash
just deliver_version=1.0.0 variant=debian allow_missing=true deliver
```


输出：

```text
dist/linux-amd64/deliver/offline-paketo-bk-1.0.0-amd64-debian.tar.gz
```

## 3. 消费方使用

### 3.1 解压

```bash
tar xzf offline-paketo-bk-1.0.0-amd64-debian.tar.gz
cd offline-paketo-bk-1.0.0-amd64-debian
```

### 3.2 加载镜像

```bash
./bin/cnb-linux-amd64 image load --archive images/images-amd64-debian.tar
```

或使用 podman：

```bash
podman load -i images/images-amd64-debian.tar
```

归档是 docker-archive，包含：

```text
localhost/offline-paketo-bk/builder:amd64-debian-gnu
localhost/offline-paketo/runtime-pind:amd64-debian
localhost/offline-paketo/runtime-dind:amd64-debian
```

### 3.3 打包应用

```bash
./bin/bksmartpacker-linux-amd64 \
  --src /path/to/app \
  --builder-image localhost/offline-paketo-bk/builder:amd64-debian-gnu \
  --packaging-version v2 \
  --dest /tmp/s-mart.tar.gz
```

### 3.4 校验

```bash
./bin/bksmartpacker-linux-amd64 --inspect /tmp/s-mart.tar.gz
sha256sum /tmp/s-mart.tar.gz
```

## 4. CI 示例

```yaml
steps:
  - run: tar xzf offline-paketo-bk-1.0.0-amd64-debian.tar.gz
  - run: ./bin/cnb-linux-amd64 image load --archive images/images-amd64-debian.tar
  - run: |
      ./bin/bksmartpacker-linux-amd64 \
        --src "$APP_DIR" \
        --builder-image localhost/offline-paketo-bk/builder:amd64-debian-gnu \
        --packaging-version v2 \
        --dest "$OUT/s-mart.tar.gz"
  - run: sha256sum "$OUT/s-mart.tar.gz"
```

## 5. 约束

- 不包含应用源码
- 不包含应用 s-mart
- 不包含 BK 平台凭证
- 不包含个人绝对路径
- 镜像 tar 必须与 manifest 版本一致
- 交付包必须离线可用

## 6. 校验清单

- [ ] `SHA256SUMS` 校验通过
- [ ] builder 可加载
- [ ] runtime 可加载（如使用 managed runtime）
- [ ] `bksmartpacker --inspect` 可用
- [ ] 任意示例应用可打包
- [ ] `s-mart` 可被平台识别
