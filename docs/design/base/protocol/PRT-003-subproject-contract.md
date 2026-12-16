# 子项目 justfile 契约

> 状态：**当前实现**。pipeline 协议 v2 见
> [PRT-004-pipeline-protocol.md](PRT-004-pipeline-protocol.md)。

`project/<name>/justfile` 只做**入口转发**，流程与版本全部来自
`project/<name>/pipeline.toml`。三个项目遵循同一套 recipe。

## 一、统一变量

```make
_dir      := justfile_directory()
_root     := _dir / ".." / ".."
_cnb      := env_var_or_default("CNBX_BIN", _root / "script" / "bin" / "cnb-linux-amd64")
_manifest := env_var_or_default("CNBX_ASSETS", _dir / ".." / "assets.toml")
_order    := _dir / "docker" / "common" / "order.toml"
_bundle   := _root / "bundle"
_profile_env := env_var_or_default("CNBX_PROFILE", "")
_profile  := if _profile_env == "" {
              _root / "project" / "<name>" / "pipeline.toml"
            } else if _profile_env =~ '^/' {
              _profile_env
            } else {
              _root / _profile_env
            }
```

禁止在 recipe 里写 `{{_dir}}/../../script/bin/cnb-linux-amd64` 这类重复的相对路径。

## 一·五、参数约定（具名参数 + 环境变量兜底）

`just` **没有**「recipe 后接具名参数」。`just builder platform=linux-arm64` 不会设置
`platform`，而是把 `platform=linux-arm64` 当成 `builder` 的第一个位置参数——
recipe 一旦声明了位置参数就会静默错绑（真实事故：`error: unsupported builder
variant: platform=linux-arm64`，根因是 `variant` 被绑成了那个字符串）。

因此子项目入口遵守三条：

1. **recipe 不声明位置参数。** 变参透传（`*args` / `*asset-ids`）除外，它只用于把
   子命令原样交给脚本（如 `just test-python-matrix py-sdist`）。
2. **可调项 = 顶层变量覆盖（具名参数）**，必须写在 recipe 名之前：
   `just variant=distroless builder`。
3. **同名环境变量兜底。** 变量一律写成
   `<变量> := env_var_or_default("<环境变量>", <默认值>)`：
   人用具名参数，脚本/CI 用环境变量，两者共享同一个默认值。

阶段名带 target 后缀（`builder@amd64-debian-gnu`），所以入口 recipe 必须先把
具名参数折算成 target id 再传给 `--target`；target id 的形状是 `<arch>-<variant>-<libc>`，
与 `pipeline.toml` 的 `[[images.targets]].id` 一一对应。

常用具名参数（`offline-paketo-bk` 与 `offline-paketo` 同名同义）：

| 具名参数 | 环境变量 | 默认 | 作用 |
|---|---|---|---|
| `platform` | `CNBX_PLATFORM`（其次 `PLATFORM`） | 宿主架构 | `linux-amd64` / `linux-arm64`，也接受 `linux/arm64` |
| `registry` | `REGISTRY` | `localhost` | 镜像仓库前缀 |
| `variant` | `BKS_BUILDER_VARIANT` | `debian` | builder 变体 `debian` / `distroless` |
| `libc` | `BKS_BUILDER_LIBC` | `gnu` | builder libc |
| `component` | `BKS_COMPONENT` | `pind` | runtime sidecar `pind` / `dind` |
| `runtime_variant` | `BKS_RUNTIME_VARIANT` | `debian` | runtime 变体 |
| `export_mode` | `BKS_TEST_EXPORT` | `layout` | `layout` / `daemon` |
| `src` | `S_MART_SRC` | 项目夹具目录 | 打包源目录 |
| `out` | `S_MART_OUT` | `dist/<platform>` | 产物目录 |
| `wheels` | `BKS_WHEELS_DIR` | 空 | 离线构建的本地 wheel 目录 |
| `app` | `BKS_APP` | 项目夹具 | 测试用应用目录 |

写法对照：

```bash
just builder platform=linux-arm64          # ❌ 具名参数不能写在 recipe 后面
just platform=linux-arm64 builder          # ✅ 具名参数（优先）
CNBX_PLATFORM=linux-arm64 just builder      # ✅ 环境变量（兜底）
```

操作侧速查（入口、参数表、自查命令）见
[GUD-012-just-invocation.md](../../../guides/GUD-012-just-invocation.md)。

**报错可读性**：既然 recipe 不声明位置参数，`just builder platform=…` 会被 just
当成「第二个 recipe 名」，报出与真实原因无关的
`justfile does not contain recipe 'platform=linux-arm64'`。因此零参 recipe 统一声明
`*args` 并把参数转给私有兜底 `_noargs`，由它给出可读提示：

```text
✗ 具名参数要写在 recipe 名之前：just <name>=<value> builder
  写在后面的 platform=linux-arm64 会被 just 当成第二个 recipe 名。
  可用的 <name> 见 just --list 中 builder 的注释；也可用环境变量兜底。
```

`_noargs` 定义在 `project/common.just`，零参 recipe 的第一个依赖写成
`(_noargs "<recipe>" args)`（放第一位，保证在 `generate-order`/`layout`
等有副作用的依赖之前失败）。

门禁：`just check` 调用 `script/check-just-params.sh`，对每个
`project/*/justfile` 跑 `just --dump --dump-format json`，出现
`kind == "singular"` 的参数即失败；`_` 开头的私有 helper 不受此限。

## 二、必备 recipe

两个项目都从 `project/common.just` 继承下表，行为必须一致：

| recipe | 行为 |
|---|---|
| `plan *args` | `cnb pipeline plan <profile> <args>`（默认展开全部 target，`--target <id>` 单看） |
| `fetch *asset-ids` | `cnb materials fetch <asset-ids>` |
| `verify` | `cnb materials verify` + `cnb check --scope pipeline` |
| `check` | `cnb check --scope pipeline --scope materials` |
| `lock *asset-ids` | `cnb materials lock <asset-ids>` |
| `vars` | `cnb pipeline variables <profile>` |
| `generate-order` | `cnb generate buildpack-order` |
| `layout` | `cnb buildpack layout` |
| `image-test` / `images-test` | 跑 `tests/images/` 下的 runtime 镜像测试 |

`builder` **不在** `common.just` 里：它按项目定义具体参数，但语义必须一致——
`cnb pipeline run <profile> --target <id> --until builder@<id>`（`<id>` =
`<arch>-<variant>-<libc>`，由 `platform`/`variant`/`libc` 派生）。

项目特有 recipe 允许追加，但不得覆盖上表语义：

| 项目 | 特有 recipe |
|---|---|
| offline-paketo | `builder`、`runtime`（`pipeline run --target <id> --until runtime-<component>.save@<id>`，产出镜像 + 归档）、`test-quick`、`test-case *args`、`test` |
| offline-paketo-bk | `builder`、`package`（bksmartpacker 打包）、`build-offline`、`build-online`、`package-offline`、`test-quick`、`test-export-modes`、`test-runtime`、`test-runtime-variants`、`test-{python,go,node}-matrix *args`、`deliver` |

## 三、禁止事项

- 不写业务逻辑（编排、下载、解包都在 cnb）
- 不写死镜像名（从 `pipeline plan` 推导）
- 不使用 `set dotenv-load`（配置项放 `.toml`，环境变量由调用方注入）
- 不引用已删除的旧入口（`fetch.sh`、`lib/common.sh` 等），统一走 `script/bin/cnb-linux-amd64`

## 四、自检

```bash
just --justfile project/<name>/justfile --list
just --justfile project/<name>/justfile --dry-run verify
```

两条都通过，且 recipe 与上表一致。

## 五、夹具与测试入口

每个子项目自带 `fixtures/`，并有 `just fixtures <recipe>` 转发：

| 项目类型 | 测试方式 | `just test` 行为 |
|---|---|---|
| paketo（lifecycle 直连） | `fixtures/justfile` 调根 `test-e2e-core*`，传 `E2E_PROFILE` + `E2E_FIXTURES` | 跑本目录全部夹具 |
| bk（bksmartpacker 契约） | `fixtures/justfile` 提供 `build/bps/pack/pack-all/inspect/layers` | 打包 s-mart 并校验 |

约定：
- `E2E_FIXTURES` 默认 `project/offline-paketo/fixtures`，子项目通过自己的 `fixtures/justfile` 覆盖为本目录
- 夹具目录不入库 CI 依赖，只用于本地/发布前验证

## 六、层级陷阱

`project/<name>/fixtures/justfile` 的 `_root` 是 fixtures 目录，
仓库根在**三层之上**：

```make
_root := source_directory()
_repo := _root / "../../.."     # fixtures → <name> → project → 仓库根
```

`project/<name>/justfile` 则是两层（`_dir / ".." / ".."`）。
两处写错都会出现 `failed to read justfile at .../project/justfile` 这类错误。

## 七·五、单个案例目录

| 项目 | 命令 | 说明 |
|---|---|---|
| offline-paketo | `just app=/path/to/app test-case` | lifecycle 直连跑一次（复用已建镜像） |
| offline-paketo-bk | `just src=/path/to/app package` | 建镜像 + 打包该目录 |
| offline-paketo-bk | `just fixtures inspect single` | 查看已有 s-mart 结构 |

BK 案例目录必须含 `app_desc.yaml`；其余按 detect 规则自动识别语言。

## 八、切换到其它项目 / 夹具

所有子项目共用同一套环境变量，不必改 justfile：

| 变量 | 默认 | 作用 |
|---|---|---|
| `CNBX_PROFILE` | 各项目自己的配置 | 被测流水线配置；相对路径相对仓库根，也可写绝对路径 |
| `S_MART_SRC` | `project/<name>/fixtures/single` | BK 打包的夹具目录（可指向 `fixtures/multi`） |
| `S_MART_OUT` | `project/<name>/dist` | s-mart 产物目录 |
| `BUILDER_IMAGE` | 各项目默认镜像 | 覆盖 builder 镜像 |
| `CNBX_RUNTIMES` / `BKS_CACHE_HOST_DIR` / `CNB_CACHE_DIR` / `CNBX_NETWORK` / `CNBX_DOCKER_SOCK` | 见 bk justfile | 运行时、缓存、网络与 socket |

示例：

```bash
# 用 bk 的入口跑 offline-paketo 的配置
CNBX_PROFILE=project/offline-paketo/pipeline.toml just package

# 用 multi 夹具打包
S_MART_SRC=project/offline-paketo-bk/fixtures/multi just package

# 产物另存
S_MART_OUT=/tmp/out just package
```
