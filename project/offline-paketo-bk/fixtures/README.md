# BK 夹具

被测应用（BK 结构：`app_desc.yaml` + `modules`）。

| 夹具 | 覆盖 |
|---|---|
| `single/` | 单模块 Go 应用 |
| `multi/` | 多模块 Go 应用（web + worker） |
| `go-deps/` | Go 应用 + 外部模块（`github.com/google/uuid`），用于验证 `GOPROXY=off` 下的模块缓存离线 |
| `go-private/` | Go 应用引用私有模块 `example.com/private/lib`，断网时必然缺失（报错点名） |
| `go-versions/` | `go.mod` 写 `go 1.21` 的 Go 应用，供 1.25/1.26 SDK 编译（避免工具链自动升级） |
| `node-express/` | Node + express（含传递依赖，`package-lock.json` 固定），离线矩阵主夹具 |
| `node-private/` | Node 依赖内网私有包 `@fixture-private/missing`，断网时必然缺失（报错点名） |
| `py-pure/` | 纯 wheel 依赖 |
| `py-native/` | 平台标签选择 + 同包多版本按约束选版（只 pin `MarkupSafe==2.1.5`，池里另有 3.0.4） |
| `py-multi/` | 多模块 Python 应用 |
| `py-sdist/` | 源码包依赖 |
| `py-poetry/` | poetry-core 后端（构建隔离需要物料提供的后端 wheel） |
| `py-private/` | 私库包（公网没有，随夹具提供） |
| `py-pkgs/` | **包根** `pkgs/` 离线依赖目录（对齐真实项目 bk_sops：`pkgs/` 与 `app_desc.yaml` 同级、在 `sourceDir` 之外）。验证方式：`BKS_WHEELS_DIR=<夹具>/pkgs`，平台不自动识别 |
| `py-vendor/` | 应用源码树内 `app/vendor/`（对齐官方 Paketo `BP_PIP_DEST_PATH` 的默认目录），用于对照两种约定 |
| `py-real/` | 上游真实项目（microblog，按钉住的提交现场拉取） |

## 依赖预置

Python 夹具的依赖**预置在 `fixtures/py-wheels/`**（各夹具共用一份，入库，15 个文件
约 1.13 MB；每个包对应哪条覆盖点见 [py-wheels/README.md](py-wheels/README.md)），构建时只读挂载为 `BKS_WHEELS_DIR`，因此离线用例不需要联网取依赖。

夹具之间不隔离 wheel 目录：pip/uv 按包名解析，多余的 wheel 不会被安装；
换来的是同一份依赖只存一份（分目录存要 4.5 MB，重复 55%）。

例外：`py-real` 是上游真实项目，依赖（54 个）随上游 requirements 变动且体积大，
仍在测试时由 `scripts/wheelhouse.sh` 现场下载到 `.cache/test-wheels/py-real`。

私库包（`py-private`）不在公网索引，同样在共享目录里提供：
`fixtures/py-wheels/cw_cornerstone-0.6.39-py3-none-any.whl`。

## 增删夹具依赖

```bash
# 取依赖到共享目录
bash project/offline-paketo-bk/scripts/wheelhouse.sh \
  project/offline-paketo-bk/fixtures/<case> \
  project/offline-paketo-bk/fixtures/py-wheels
```

注意保持依赖精简：预置的是二进制，会直接进仓库体积。
