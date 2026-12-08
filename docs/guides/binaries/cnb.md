# cnb 命令参考

> 适用 **cnb v3.0.0**（go1.27.4）。版本见 `cnb version`（JSON）；本文基于 git commit `41ad163`。

> `cnb` 是仓库自研的基座工具：物料、pipeline、buildpack、check、image、lifecycle 的统一入口。
> 设计见 [`docs/design/`](../../design/README.md)，这里只讲命令。

## 全局选项

```text
--file      manifest 路径（默认 ./assets.toml，其次 LOCK_FILE）
--bundle    物料目录（默认 <lock 目录>/bundle）
--platform  linux-amd64 | linux-arm64
--registry  镜像 registry 前缀
--repo      仓库根（默认 $CNB_REPO_ROOT 或从可执行文件路径推导）
--strict    未固定 sha256 视为错误
--quiet     只输出失败项
--log-level debug|info|warn|error
```

## 命令组

```text
cnb materials   物料管理
cnb pipeline    流水线（plan / run / variables）
cnb buildpack   buildpack 布局、参数与 SBOM
cnb check       静态项目检查
cnb generate    生成派生文件
cnb image       镜像与容器操作
cnb config      构建变量注册表
cnb lifecycle   CNB lifecycle 运行器
cnb version     版本信息（JSON）
```

## 版本

```bash
cnb version
cnb --version
```

两者都输出 JSON：

```json
{
  "version": "3.0.0",
  "commit": "6ffe41ac7b05bb05c6ae59445730e45b0965752e",
  "commit_time": "2026-12-03T10:17:30Z",
  "modified": true,
  "go_version": "go1.27.4",
  "os": "linux",
  "arch": "amd64"
}
```

`commit` / `commit_time` / `modified` 来自 Go buildinfo 的 VCS 信息。

## materials

```bash
cnb materials fetch [ids...]      # 下载、校验、解包
cnb materials list                # TSV：id version kind platforms
cnb materials lock [ids...]       # 生成/刷新 assets.lock.toml
cnb materials path <id>           # 打印物料 bundle 路径
cnb materials hash [ids...]        # 由本地归档反推 sha256
cnb materials platforms           # 平台矩阵
cnb materials stage <id>        # 发布本地产物并 pin 哈希
cnb materials update <id>         # 更新版本并重写 URL
cnb materials verify [ids...]     # 校验哈希/解包/预期文件
cnb materials version <id>        # 打印默认版本
```

## pipeline

```bash
cnb pipeline plan [profile]         # 打印展开后的执行计划
cnb pipeline run [profile]          # 按 stage 顺序执行
cnb pipeline variables [profile]    # 列出占位符与来源
cnb pipeline profile show           # 查看 profile
```

## buildpack

```bash
cnb buildpack layout --dir <src> --out <dest>   # 生成 /cnb/buildpacks 布局
cnb buildpack args                              # 从 buildpack.toml 打印构建参数
cnb buildpack sbom <layer|go|python|node>       # 生成 CycloneDX SBOM
```

### sbom

buildpack 统一通过本命令生成 CycloneDX 记录：

```bash
# SDK / 单组件层
cnb buildpack sbom layer \
  --output <layer>.sbom.cdx.json \
  --name go --version 1.27.4 --arch amd64 \
  --purl pkg:generic/go --license BSD-3-Clause --layer-type build

# Go 依赖：读取二进制内嵌的模块信息
cnb buildpack sbom go --binary <binary> --output <layer>.sbom.cdx.json

# Python 依赖：扫描 venv 内的 dist-info
cnb buildpack sbom python --venv <venv> --output <layer>.sbom.cdx.json

# Node 依赖：扫描 node_modules 内的 package.json（npm/yarn/pnpm 布局均可）
cnb buildpack sbom node --modules <node_modules> --output <layer>.sbom.cdx.json
```

## check

```bash
cnb check [project...]              # 检查指定项目
cnb check --all                     # 检查 project/* 全部
cnb check --scope buildpack         # 只查 buildpack
cnb check --format json             # JSON 输出
cnb check --strict                  # warning 视为 error
cnb check --fail-fast               # 首个失败即停
```

scope：

```text
layout images pipeline buildpack config materials
```

## generate

```bash
cnb generate buildpack-order \
  --dir buildpacks/paketo \
  --order project/offline-paketo-bk/docker/common/order.toml \
  --assets project/assets.toml
```

## image

```bash
cnb image build --cli auto -f Dockerfile -t <ref> --context .
cnb image load --cli auto --archive <tar>
cnb image save --cli auto --archive <tar> --image <ref> --image <ref2>
cnb image exists --cli auto --image <ref>
cnb image convert <src> <dst>        # oci-layout ↔ docker-archive
cnb image manifest --cli auto --name <ref> --image <ref> [...]
cnb image push --cli auto --image <ref>
cnb image run --cli auto --image <ref> -- <cmd>
cnb image logs --name <container>
cnb image rm --name <container>
```

## config

```bash
cnb config list                     # 列出注册的构建变量
cnb config list --build-vars <path> # 指定 build-vars.toml
```

## lifecycle

```bash
cnb lifecycle run                   # detect → analyze → restore → build → export
```

## 常见流程

```bash
# 准备物料
just fetch
cnb materials fetch lifecycle

# 校验
cnb materials verify
cnb check --all

# 生成 order
cnb generate buildpack-order --assets project/assets.toml

# 构建 builder
cnb pipeline run project/offline-paketo-bk/pipeline.toml --until builder

# 打包前自检
cnb check --scope pipeline project/offline-paketo-bk
```

## 退出码

```text
0  成功
1  检查失败 / 命令执行失败
2  参数错误
```

## 设计约束

- 全局选项（`--file/--bundle/--platform/--strict`）可出现在子命令前后。
- `cnb` 只做展开与顺序执行，不解析 stage 命令行语义。
- 版本与 URL 只写在 `project/assets.toml`。
