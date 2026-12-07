# 测试目录分层与迁移方案

> 状态：**方案**。先落盘，再按步骤实施。
> 目标：区分「通用 CNB」与「BK 私有协议」，让仓库根的 `test/` 只保留公共内容。

## 1. 分层原则

### 1.1 两类内容

| 类别 | 判定 | 归属 |
|---|---|---|
| **公共（协议中立）** | 只依赖 CNB 标准：`pack`、`lifecycle`、`buildpack`、`Procfile`、`project.toml`、`CNB_*` 环境变量 | 仓库根 `test/` |
| **BK 私有** | 依赖 BK 私有协议：`app_desc.yaml`、`.Version`、`cnb-image-layers`、`artifact.json`、`procCommand`、`s-mart` 包、`BKS_*` | `project/offline-paketo-bk/` |

### 1.2 硬性规则

| 规则 | 说明 | 校验方式 |
|---|---|---|
| R1 | `test/` 下不得出现 BK 私有协议关键字 | `just check` 增加 grep 断言 |
| R2 | 通用夹具必须能被 `pack` / `lifecycle` 直接消费（只有源码 + 标准文件），不得含 `app_desc.yaml` | 目录检查 |
| R3 | BK 夹具、哈希清单、构建脚本一律放在 `project/offline-paketo-bk/` 内 | 目录检查 |
| R4 | 私有协议逻辑不得进入 `script/tools/cnb`（通用工具） | 已有断言（`docs/ai/go-build.md` 记录） |

### 1.3 判定速查

| 东西 | 公共 / 私有 |
|---|---|
| `test/fixtures/go-app`、`node-app`、`procfile-app`、`python-app` | 公共 |
| `test/contract/*.sh`（materials / plan / validate 契约） | 公共 |
| `test/e2e/*.sh`（pack / lifecycle 驱动） | 公共 |
| `test/lib/common.sh` | 公共 |
| `project/offline-paketo-bk/fixtures/single`、`multi` | 私有（app_desc 结构） |
| `project/offline-paketo-bk/fixtures/py-*` | 私有（app_desc + BK 构建变量） |
| `project/offline-paketo-bk/tests/python/python-matrix.sh` | 私有 |
| `project/offline-paketo-bk/tests/python/wheel-hashes/` | 私有 |
| `project/offline-paketo/fixtures/go-app` | 公共（但是重复项，见 M3） |

## 2. 现状盘点

```
test/                                  ← 公共（目标保持）
├── contract/  get / plan-formats / sync-marker / validate-rejects
├── e2e/       auto / lifecycle / run / README
├── external/  .gitkeep（临时验证项目）
├── fixtures/  go-app  node-app  procfile-app  python-app
├── fixtures-src/procfile-app/        ← 源码，编译产物进 fixtures/
├── lib/common.sh
└── justfile                            ← 被根 justfile import

project/offline-paketo/                ← 通用 CNB 项目
├── fixtures/go-app                    ← 与 test/fixtures/go-app 重复
├── fixtures/justfile
└── tests/{quick.sh, images/}

project/offline-paketo-bk/             ← BK 项目（私有协议）
├── fixtures/
│   ├── justfile                       ← 含过期路径与不一致镜像名
│   ├── single/  multi/               ← 产品夹具（just package 用）
│   └── py-pure/ py-native/ py-multi/ py-sdist/ py-private/ py-real/   ← 测试夹具
├── tests/
│   ├── quick.sh export-modes.sh managed.sh variants.sh images/
│   └── python/
│       ├── python-matrix.sh
│       └── wheel-hashes/
```

## 3. 已存在的问题

| # | 问题 | 证据 |
|---|---|---|
| P1 | **BK 项目的测试夹具与产品夹具混放** | `fixtures/py-*` 只被 `tests/python/python-matrix.sh` 使用，与 `fixtures/single`、`fixtures/multi`（`just package` 用）性质不同 |
| P2 | **过期路径** | `test/justfile:10`、`project/offline-paketo-bk/fixtures/justfile:14` 仍指向已不存在的 `config/projects/*.toml`（已迁至 `project/<name>/pipeline.toml`） |
| P3 | **go-app 重复** | `test/fixtures/go-app`（go 1.21）与 `project/offline-paketo/fixtures/go-app`（go 1.27.4）内容近似 |
| P4 | **builder 镜像名不一致** | `fixtures/justfile` 用 `:latest-debian`，主 justfile 用 `:<arch>-debian-gnu` |
| P5 | **通用项目里混入 BK 变量名** | `project/offline-paketo/justfile:46` 与 `tests/quick.sh:10` 使用 `BKS_APP` |
| P6 | **无协议泄漏校验** | `test/` 目前确实干净，但没有规则防止回归 |

## 4. 目标结构

```
test/                                   公共：流程 + cnb 工具调用
├── contract/  e2e/  lib/  external/
├── fixtures/                           通用最小应用（无 app_desc）
│   ├── go-app/  node-app/  procfile-app/  python-app/
├── fixtures-src/procfile-app/
└── justfile

project/offline-paketo/                 通用 CNB 项目
├── fixtures/justfile                   指向 test/fixtures，不再自建 go-app
├── pipeline.toml
└── tests/{quick.sh, images/}

project/offline-paketo-bk/              BK 项目
├── fixtures/                           仅产品夹具
│   ├── justfile  single/  multi/
├── tests/
│   ├── quick.sh  export-modes.sh  managed.sh  variants.sh  images/
│   └── python/                         Python 矩阵（夹具+脚本+哈希 同居）
│       ├── python-matrix.sh
│       ├── fixtures/
│       │   ├── py-pure/  py-native/  py-multi/
│       │   ├── py-sdist/  py-private/  py-real/
│       └── wheel-hashes/
```

## 5. 迁移步骤

每步一个提交，可独立回退。

### M1 修正过期路径（P2）

| 文件 | 改法 |
|---|---|
| `test/justfile` | `_profile` 默认值改为 `project/offline-paketo/pipeline.toml` |
| `project/offline-paketo-bk/fixtures/justfile` | `_profile` 默认值改为 `project/offline-paketo-bk/pipeline.toml` |

### M2 统一 builder 镜像名（P4）

`project/offline-paketo-bk/fixtures/justfile` 的 `builder` 改为与主 justfile 同规则：

```bash
_registry := env_var_or_default("REGISTRY", "localhost")
_target_arch := if _platform == "linux-arm64" { "arm64" } else { "amd64" }
builder := env_var_or_default("BUILDER_IMAGE", _registry + "/offline-paketo-bk/builder:" + _target_arch + "-debian-gnu")
```

### M3 Python 夹具归位（P1）

```bash
git mv project/offline-paketo-bk/fixtures/py-pure   project/offline-paketo-bk/tests/python/fixtures/py-pure
# …其余五个夹具同理
```

同步修改 `python-matrix.sh`：

```bash
FX="$PB/tests/python/fixtures"          # 原 "$PB/fixtures"
HASHES="$PB/tests/python/wheel-hashes"   # 原 "$ROOT/project/offline-paketo-bk/tests/python/wheel-hashes"
```

要点：

- 脚本内 `FX` 与 `HASHES` 都指向自身目录，去掉跨目录硬编码
- `ROOT` 仍为仓库根（用于 `.cache/test-*` 与 `script/bin/cnb-linux-amd64`）

### M4 消除 go-app 重复（P3）

保留 `test/fixtures/go-app` 为唯一通用夹具：

- `project/offline-paketo/fixtures/go-app` 删除
- `project/offline-paketo/justfile` 的 `_fx` 指向 `../../test/fixtures/go-app`
- `project/offline-paketo/tests/quick.sh` 的 `APP` 默认值同上
- `project/offline-paketo/fixtures/justfile` 的 `test-all` 用 `E2E_FIXTURES=<repo>/test/fixtures`

保留理由：`test/fixtures/` 是公共夹具库，多语言通用；项目目录不再私建。

### M5 通用项目去掉 BK 变量名（P5）

`BKS_APP` → `PKG_APP`（或 `TEST_APP`），同时改 `project/offline-paketo/justfile` 传参。

理由：通用项目不该出现 `BKS_` 前缀，那属于 BK 私有命名空间。

### M6 增加协议泄漏校验（P6）

在 `script/justfile` 的 `check` 中增加：

```bash
bad=$(grep -rnE 'app_desc|s-mart|cnb-image-layers|artifact\.json|procCommand|BKS_' \
      --include='*.sh' --include='*.go' --include='*.toml' --include='*.yaml' \
      test/ 2>/dev/null || true)
```

命中即失败，输出命中文件与行。

注意：`test/fixtures/` 内允许出现 `Procfile`（CNB 标准），只禁 `procCommand`（BK 私有字段名）。

## 6. 放置规则（新增文件时用）

| 新增内容 | 放哪 |
|---|---|
| 只用 pack/lifecycle 的最小应用 | `test/fixtures/<lang>-app/` |
| BK app_desc 应用夹具 | `project/offline-paketo-bk/fixtures/<case>/` |
| BK 专用测试脚本 | `project/offline-paketo-bk/tests/` |
| BK 测试夹具 | 与其测试脚本同目录的 `fixtures/` |
| cnb 工具契约测试 | `test/contract/` |
| 跨语言 e2e 驱动 | `test/e2e/` |

## 7. 风险与回退

| 风险 | 处置 |
|---|---|
| 移动后脚本路径写错 | 每步独立提交，`bash -n` + 语法检查 + 干跑 |
| 夹具移动影响外部引用 | 迁移前 `grep -rn 'fixtures/py-'` 确认无遗漏引用 |
| go-app 合并影响通用项目 quick 测试 | 迁移后跑 `just test-bk-quick` 与 `just test-e2e-core-all` |
| 校验规则误伤 | 断言只在 `test/` 生效；BK 目录不受影响 |

回退：每步一个提交，`git revert <sha>` 即可。

## 8. 验收

1. `grep -rnE 'app_desc|s-mart|cnb-image-layers|BKS_' test/` 无输出
2. `just check` 通过（含新增协议校验）
3. `just test-e2e-core-all` 通过
4. `just --justfile project/offline-paketo-bk/justfile test-python-matrix py-pure` 通过
5. `just --justfile project/offline-paketo/justfile test-quick` 通过
6. `project/offline-paketo-bk/fixtures/` 下只剩 `justfile`、`single/`、`multi/`

## 9. 与已归档方案的关系

| 归档文档 | 关系 |
|---|---|
| `docs/archive/package-size-optimization.md` | 无关（包体积） |
| `docs/archive/offline-paketo-bk-history.md` | 记录了 `config/projects` → `project/<name>/pipeline.toml` 的迁移，本次 M1 是它的收尾 |

## 10. 待定

- M4 是否保留 `project/offline-paketo/fixtures/` 目录（若只放 justfile，可直接并入项目根）
- M5 通用项目的应用覆盖变量最终命名（`PKG_APP` / `TEST_APP`）
- 是否把 `test/external/` 也纳入协议校验范围（当前是空占位）
