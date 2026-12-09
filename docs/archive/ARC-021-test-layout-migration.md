# 测试目录分层与迁移

> 状态：**已实施**（M1–M6 全部完成，2026-12-07）。
> 目标：区分「通用 CNB」与「BK 私有协议」，让仓库根的 `test/` 只保留公共内容。

实施结果：

| 步骤 | 结果 |
|---|---|
| M1 | 过期路径 `config/projects/*.toml` → `project/<name>/pipeline.toml` |
| M2 | builder 镜像名统一为 `:<arch>-debian-gnu` |
| M3 | Python 夹具归项目唯一夹具根 `project/offline-paketo-bk/fixtures/py-*` |
| M4 | 通用夹具归 `project/offline-paketo/fixtures/`，取消 `test/fixtures-src/` |
| M5 | 通用项目 `BKS_APP` → `TEST_APP` |
| M6 | `just check` 增加协议泄漏与"唯一夹具根"断言 |

另经后续演进：依赖预置入库（`fixtures/<case>/wheels/`）、`wheel-hashes/` 删除、
`tests/python/` 只留用例编排与断言。

## 1. 分层原则

### 1.1 两类内容

| 类别 | 判定 | 归属 |
|---|---|---|
| **公共（协议中立）** | 只依赖 CNB 标准：`pack`、`lifecycle`、`buildpack`、`Procfile`、`project.toml`、`CNB_*` 环境变量 | 仓库根 `test/` |
| **BK 私有** | 依赖 BK 私有协议：`app_desc.yaml`、`.Version`、`cnb-image-layers`、`artifact.json`、`procCommand`、`s-mart` 包、`BKS_*` | `project/offline-paketo-bk/` |

### 1.1b 归属优先级：项目自包含优先

当"公共"与"项目自包含"冲突时，**按消费方归属**：

```
夹具/测试资产 → 归消费它的项目目录
流程与工具调用 → 留在仓库根 test/
```

判据：谁消费它。

| 资产 | 消费方 | 归属 |
|---|---|---|
| 通用最小应用 | `project/offline-paketo` 的 builder 与 e2e | `project/offline-paketo/fixtures/` |
| BK app_desc 夹具 | `project/offline-paketo-bk` | `project/offline-paketo-bk/fixtures/` |
| e2e/contract 驱动脚本 | 两个项目都调用 | 仓库根 `test/` |
| 断言与公共函数 | 所有测试脚本 | 仓库根 `test/lib/` |

依据：仓库既有的「项目自包含」方向（`config/projects/<name>.toml` → `project/<name>/pipeline.toml`），
以及 `project/offline-paketo/justfile` 的 `test-case` 已经直接复用 `test/e2e/lifecycle.sh`——
即通用项目本来就只复用 `test/` 的**流程**，不共用它的**夹具**。

### 1.2 硬性规则

| 规则 | 说明 | 校验方式 |
|---|---|---|
| R1 | `test/` 下不得出现 BK 私有协议关键字 | `just check` 增加 grep 断言 |
| R2 | 通用夹具必须能被 `pack` / `lifecycle` 直接消费（只有源码 + 标准文件），不得含 `app_desc.yaml` | 目录检查 |
| R3 | BK 夹具、构建脚本一律放在 `project/offline-paketo-bk/` 内 | 目录检查 |
| R4 | 私有协议逻辑不得进入 `script/tools/cnb`（通用工具） | 已有断言（`docs/ai/AI-004-go-build.md` 记录） |
| R5 | **每个项目只有一个夹具根目录**：`project/<name>/fixtures/`；`project/<name>/tests/` 下不得再出现 `fixtures/` 子目录 | `just check` 断言 |

### 1.3 判定速查

| 东西 | 公共 / 私有 |
|---|---|
| `test/fixtures/go-app`、`node-app`、`procfile-app`、`python-app` | 公共**资产**，但归属通用项目目录（见 1.1b） |
| `test/fixtures-src/procfile-app/server.go` | 公共**源码**，与产物同目录（见 M4） |
| `test/contract/*.sh`（materials / plan / validate 契约） | 公共 |
| `test/e2e/*.sh`（pack / lifecycle 驱动） | 公共 |
| `test/lib/common.sh` | 公共 |
| `project/offline-paketo-bk/fixtures/single`、`multi` | 私有（app_desc 结构） |
| `project/offline-paketo-bk/tests/python/fixtures/py-*` | 私有（app_desc + BK 构建变量） |
| `project/offline-paketo-bk/tests/python/python-matrix.sh` | 私有 |
| `project/offline-paketo/fixtures/go-app` | 公共（重复项，见 M4） |

## 2. 现状盘点

```
test/                                  ← 公共（目标保持）
├── contract/  get / plan-formats / sync-marker / validate-rejects
├── e2e/       auto / lifecycle / run / README
├── external/  .gitkeep（临时验证项目）
├── fixtures/  go-app  node-app  procfile-app  python-app   ← 应迁往通用项目
├── fixtures-src/procfile-app/        ← 源码；迁移后与产物同目录，此层取消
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
├── tests/
│   ├── quick.sh export-modes.sh managed.sh variants.sh images/
│   └── python/
│       └── python-matrix.sh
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
test/                                   公共：流程 + cnb 工具调用（不含夹具）
├── contract/  e2e/  lib/  external/
└── justfile                            ← e2e/contract 入口，夹具目录指向项目

project/offline-paketo/                 通用 CNB 项目
├── fixtures/                           通用最小应用（无 app_desc）
│   ├── go-app/  node-app/  python-app/
│   ├── procfile-app/                   源码+Procfile+产物 同目录
│   │   ├── server.go  Procfile  README.md  .gitignore
│   │   └── app                         ← 编译产物，不入库
├── fixtures/justfile
├── pipeline.toml
└── tests/{quick.sh, images/}

project/offline-paketo-bk/              BK 项目
├── fixtures/                           仅产品夹具
│   ├── justfile  single/  multi/
├── tests/
│   ├── quick.sh  export-modes.sh  managed.sh  variants.sh  images/
│   └── python/                         Python 矩阵（脚本与哈希，不含夹具）
│       └── python-matrix.sh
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

**结论：Python 夹具留在 `project/offline-paketo-bk/fixtures/`（与 single/multi 同一个夹具根）。**

```bash
# 不移动：fixtures/py-* 保持在项目夹具根
```

`python-matrix.sh`：

```bash
FX="$PB/fixtures"   # 夹具与其它模块夹具同根
```

要点：

- 一个项目只有一个夹具根（R5），避免 `fixtures/` 与 `tests/*/fixtures/` 并存
- `tests/` 只放脚本，不放夹具
- 原先的 `wheel-hashes/`（下载后算出的 sha256 清单）已删除：它是解析结果的副产物，
  传递依赖版本漂移就会失效；artifact 完整性由 uv 自带的索引哈希校验与
  `requirements.txt` 的 `--hash=sha256:` 负责

### M4 通用夹具归入通用项目（P1、P3）

通用最小应用只被通用 CNB 项目消费，按 1.1b 归入该项目目录：

```bash
git mv test/fixtures/go-app       project/offline-paketo/fixtures/go-app       # 与现有同名项合并，保留 go 1.27.4 版本
git mv test/fixtures/node-app     project/offline-paketo/fixtures/node-app
git mv test/fixtures/procfile-app project/offline-paketo/fixtures/procfile-app
git mv test/fixtures/python-app   project/offline-paketo/fixtures/python-app
git mv test/fixtures-src/procfile-app/server.go project/offline-paketo/fixtures/procfile-app/server.go
rmdir test/fixtures-src/procfile-app test/fixtures-src        # 源码与产物同目录，与 BK single 形态一致
```

配套改动：

| 位置 | 改动 |
|---|---|
| `test/justfile` `_fixtures` | 默认值改为 `project/offline-paketo/fixtures` |
| `test/justfile` `fixtures` recipe | 迁到 `project/offline-paketo/justfile`（编译 procfile-app 产物） |
| `test/fixtures/procfile-app/README.md` | 改写源码路径说明（原指向 `test/fixtures-src/`） |
| `project/offline-paketo/fixtures/justfile` | `test-all` 的 `E2E_FIXTURES` 指向自身目录（已是） |
| `project/offline-paketo/justfile` `_fx` | 保持 `fixtures/go-app`（合并后只有一份） |

结果：`test/` 不再持有任何夹具，只剩流程与工具调用。

### M5 通用项目去掉 BK 变量名（P5）

`BKS_APP` → `TEST_APP`，同时改 `project/offline-paketo/justfile` 传参。

理由：通用项目不该出现 `BKS_` 前缀，那属于 BK 私有命名空间。

**不动的部分**：`BKS_RUNTIME_*`（`BKS_RUNTIME_MODE` / `BKS_RUNTIME_IMAGE` / `BKS_RUNTIME_SOCKET` …）
是 **bksmartpacker 与 managed runtime sidecar 之间的私有契约**（定义在
`script/tools/bksmartpacker_v3/pkg/env/keys.go`），生产者与消费者都在 BK 侧，
不属于通用项目的语义，保留前缀。

### M6 增加协议泄漏校验（P6）

在 `script/justfile` 的 `check` 中增加（已实施）：

```bash
bad=$(grep -rnE 'app_desc|procCommand|cnb-image-layers|artifact\.json|s-mart' \
  --include='*.sh' --include='*.go' --include='*.toml' --include='*.yaml' --include='*.yml' \
  test/ 2>/dev/null || true)
```

命中即失败，输出命中文件与行。

注意：`test/` 内允许出现 `Procfile`（CNB 标准），只禁 `procCommand`（BK 私有字段名）；
`BKS_` 未纳入禁词——`BKS_RUNTIME_*` 是 bksmartpacker 与 sidecar 的私有契约，
其生产/消费都在 BK 侧，不属于 `test/` 的语义。

## 6. 放置规则（新增文件时用）

| 新增内容 | 放哪 |
|---|---|
| 只用 pack/lifecycle 的最小应用 | `project/offline-paketo/fixtures/<lang>-app/` |
| BK app_desc 应用夹具 | `project/offline-paketo-bk/fixtures/<case>/` |
| BK 专用测试脚本 | `project/offline-paketo-bk/tests/` |
| BK 测试夹具 | `project/offline-paketo-bk/fixtures/`（唯一夹具根） |
| cnb 工具契约测试 | `test/contract/` |
| 跨语言 e2e 驱动 | `test/e2e/` |
| 断言与公共函数 | `test/lib/` |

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
7. `test/` 下无 `fixtures/`、无 `fixtures-src/`（只剩 contract、e2e、lib、external、justfile）
8. `project/offline-paketo/fixtures/procfile-app/` 同时含 `server.go` 与 `Procfile`，产物 `app` 被忽略
9. `project/offline-paketo/fixtures/` 含 go-app、node-app、procfile-app、python-app
10. `project/offline-paketo-bk/fixtures/` 含 single、multi 与 py-* 六项
11. `project/*/tests/` 下无 `fixtures/` 目录

## 9. 与已归档方案的关系

| 归档文档 | 关系 |
|---|---|
| `docs/archive/ARC-016-package-size-optimization.md` | 无关（包体积） |
| `docs/archive/ARC-013-offline-paketo-bk-history.md` | 记录了 `config/projects` → `project/<name>/pipeline.toml` 的迁移，本次 M1 是它的收尾 |

## 10. e2e 中间目录归属（已决定：方案 A）

`test/.work/<case>/` 是 e2e 的中间产物目录（`layers` 每次重建、`cache` 跨构建保留、
`platform` 每次重建），属公共 e2e harness 的 scratch，**不迁入项目目录**。

跨目录引用处理：路径知识留在 `test/` 内。

| 位置 | 处理 |
|---|---|
| `test/justfile` | 新增 `test-e2e-layers <case>` recipe，封装 `.work` 路径 |
| `project/offline-paketo/fixtures/justfile` | `layers` recipe 转发到 `just test-e2e-layers`，不再直接写 `test/.work` |

约定：子项目需要查看 e2e 中间产物时调用公共 recipe，不自行拼接路径。

## 11. 待定

- M4 合并后 `project/offline-paketo/fixtures/justfile` 是否保留（它还承担 build/test/test-all/layers 入口）
- M5 通用项目的应用覆盖变量最终命名（`PKG_APP` / `TEST_APP`）
- 是否把 `test/external/` 也纳入协议校验范围（当前是空占位）
