# buildpack 包的目录与打包

> 状态：**当前实现**。
> 目录：`buildpacks/paketo/`（自研源码）、`buildpacks/vendor/`（vendored 官方二进制）。

## 是什么

本项目 buildpack 的源码组织方式，以及它如何变成 builder 镜像里的
`/cnb/buildpacks/<id>/<version>/` 布局。

## 目录职责

```text
buildpacks/
├── paketo/                     自研 buildpack 源码（入 git）
│   ├── <leaf>/                 一个目录 = 一个 buildpack（目录名必须匹配 id 的末段）
│   │   ├── buildpack.toml      api / id / version / sbom-formats
│   │   └── bin/{detect,build}  入口脚本，必须可执行
│   ├── common/                 共享脚本单一真源（不是 buildpack，无 buildpack.toml）
│   │   └── uv.sh               layout 时复制为引用它的 buildpack 的 bin/_uv.sh
│   ├── <meta>/                 语言总包：只有 buildpack.toml，用 [[order]] 组合组件
│   └── (buildpack 变量登记已并入 project/build-vars.toml)
└── vendor/                     vendored 官方二进制（不入 git）
        每个目录：bin/{detect,build} → run 的符号链接 + buildpack.toml
```

## 打包流程

```text
1. cnb buildpack layout --dir buildpacks/paketo --out <project>/.build/buildpacks
     → 扫描含 buildpack.toml 的子目录，复制成 <id 下划线化>/<version>/
2. 共享脚本注入（project/common.just 的 layout 配方）
     → buildpack 的 bin/build 里出现 "_uv.sh" 就复制 common/uv.sh 成 bin/_uv.sh
3. vendor 并入（同一条配方）
     → buildpacks/vendor/*/<version>/ 复制进 .build/buildpacks/（保留符号链接）
4. builder.dockerfile: COPY --from=buildpacks / /cnb/buildpacks/
5. RUN chmod +x /cnb/buildpacks/*/*/bin/*   + chown -R root:root /cnb
```

## 规则

| 规则 | 说明 |
|---|---|
| 目录名 == id 末段 | `pip/` ↔ `paketo-buildpacks/pip`；由 `cnb check` 的 `dir-id-match` 强制 |
| Buildpack API 必须 0.12 | 自研组件统一 0.12（`api-supported` 规则）；官方组件若是 0.7/0.8，只能走 vendor |
| 入口必须可执行 | `bin/detect`、`bin/build`（`scripts-executable` 规则） |
| 文件权限 | 共享脚本用 `install -m 0644`，避免 `0600` 进镜像后非 root 读不到 |
| id/version 与官方对齐 | 自研组件沿用官方 id + 版本（如 `cpython:1.18.51`、`pip:0.30.0`），order 可直接复用官方元数据 |
| 二进制不入库 | 官方组件 68–82 MB/个；入库会撑爆仓库，走 `just --justfile script/justfile vendor-official` 提取 |

## vendor 的取舍

刷新：`just --justfile script/justfile vendor-official`（从 pin 住的官方 builder 镜像
`podman cp` 出各组件，覆盖 vendor 目录）。

只有当官方组件**逻辑必须原样复用**（Go 二进制，无法用 shell 等价实现）时才 vendor。
能自研的就自研，例如 `pip`：官方版构建期要访问 `artifacts.paketo.io` 下载 pip，
离线不可用；自研版用 uv + 解释器自带的 `ensurepip/_bundled`，零网络。

## 不负责

- 构建顺序（`docker/common/order.toml` + 各 meta 的 `[[order]]`）
- 镜像构建（`docker/variants/*/builder.dockerfile`）
- 变量注入（executor 按 CLI > 进程环境 > override.env > build.env 汇总，不读 build-vars.toml）

## 共享 shell 库：镜像内 `/cnb/share/shell/`

跨组件复用的 shell 逻辑放在 `buildpacks/paketo/common/`，由 builder 镜像铺到
`/cnb/share/shell/`，buildpack 直接 source（布局阶段不再复制任何 `.sh`）：

```sh
CNBX_SHELL_DIR="${CNBX_SHELL_DIR:-/cnb/share/shell}"
. "${CNBX_SHELL_DIR}/shell-base.sh"
```

| 文件 | 内容 |
|---|---|
| `shell-base.sh` | `resolve_app_dir`、`cache_target` |
| `python-sources.sh` | Python 依赖来源解析（find-links / index / 解释器定位） |
| `uv.sh` | uv 契约（可执行文件定位、缓存目录、调用封装） |

镜像侧的 `COPY --from=shell` 与 build context 见
[DES-003-builder-filesystem.md](../base/DES-003-builder-filesystem.md)。

## 层协议产物统一由 `cnb buildpack layer env` 写

`<layer>.toml` 的 `[types]` 与 `<layer>/env/*` 属于 CNB spec 固定的协议产物，
由 `cnb buildpack layer env` 统一生成（不要在 buildpack 里手写 heredoc）：

```bash
"${CNBX_TOOL:-/cnb/tools/cnb}" buildpack layer env --layer "${layer}" \
  --types launch,build --prepend "PATH=${venv}/bin" --delim "PATH=:"
```

好处：`--types` 与 env 文件名/后缀（`.prepend`/`.default`/`.delim`…）的校验集中一处，
不会出现某个组件把 `cache=false` 写错或漏写 `.delim` 的情况。

当前 8 个自研组件全部使用该命令：cpython、pip、pip-install、poetry-install、
go-build、go-dist、node-engine、npm-install。
