# 构建期 uv 统一重构 Review（已归档）

> 状态：**已处理完毕，归档**。逐条处理结果见文末「处理结果」。

- 日期：2026-12-07
- 范围：`a2c1ae3`（uv 单一真源 `common/uv.sh`，buildpack 脚本收敛）、`9f38dab`（文档改为跟随解释器 `ensurepip/_bundled`）
- 结论：方向正确，`_uv.sh`/`_lib.sh` 的拆分和 layout 复制能工作；但当前 HEAD 有 2 个必须先处理的问题，另有 2 个逻辑/元数据问题和 1 个文档标准冲突。
- 本次 review 未修改任何代码。

## P0：当前 HEAD 的 `just check` 会失败

新增的 shellcheck 门禁在 `script/justfile:143`，由 `script/ci.sh:73` 的 `just check` 调用。

实测（shellcheck 0.10.0，仓库根目录）：

```sh
shellcheck -S warning -s sh buildpacks/paketo/*/bin/* buildpacks/paketo/common/*.sh
# exit=1
```

主要告警：

```text
buildpacks/paketo/cpython/bin/build:19: SC3040 In POSIX sh, set option pipefail is undefined. (x2)
buildpacks/paketo/pip-install/bin/build:20: SC3040 In POSIX sh, set option pipefail is undefined. (x2)
buildpacks/paketo/cpython/bin/build:104: SC2034 root appears unused.
buildpacks/paketo/go-build/bin/build:15: SC3040 ...
buildpacks/paketo/go-dist/bin/build:15: SC3040 ...
buildpacks/paketo/node-engine/bin/build:16: SC3040 ...
buildpacks/paketo/npm-install/bin/build:15: SC3040 ...
buildpacks/paketo/npm-start/bin/build:15: SC3040 ...
buildpacks/paketo/go-build/bin/build:47: SC2155 ...
```

原因：

1. 两个新 POSIX 脚本用 `if ( set -o pipefail ) ...; then set -o pipefail; fi` 兼容 pipefail，但 `-s sh` 下 ShellCheck 仍按 POSIX 报 SC3040。
2. 新 glob 把既有的 go/node buildpack 一并纳入 `-s sh`，这些脚本本身使用 `set -euo pipefail`，同样报 SC3040。
3. `cpython/bin/build:104` 的 `root` 变量确实未使用；go/node 还有既有的 SC2034/SC2155。

建议（二选一）：

- 按文件声明方言：新 POSIX 脚本加 `# shellcheck shell=sh`，go/node 脚本加 `# shellcheck shell=bash`，去掉命令行统一的 `-s sh`；并对两个新脚本的 pipefail 行加带理由的 `# shellcheck disable=SC3040`，或直接去掉 pipefail。
- 先修掉所有 warning（删除未使用变量、拆分 export 赋值），再恢复门禁。

## P0：默认 Python 3.12 没有 setuptools，离线 sdist 回归

`cpython/bin/build:103` 的默认版本是 3.12：

```sh
version="${BP_CPYTHON_VERSION:-3.12}"
```

但 CPython 3.12 的 `ensurepip` 已不再包含 setuptools。3.12 源码中：

```python
_PACKAGE_NAMES = ('pip',)
_PROJECTS = [
    ("pip", _PIP_VERSION, "py3"),
]
```

来源：<https://raw.githubusercontent.com/python/cpython/3.12/Lib/ensurepip/__init__.py>

因此：

- 3.11 的 `_bundled` 有 `pip` + `setuptools`（本机缓存 3.11.18 实测为 `pip-26.3`、`setuptools-79.0.1`）。
- 3.12 的 `_bundled` 只有 `pip`。
- 代码仍把 `_bundled` 当作 sdist 构建后端的来源：`pip-install/bin/_lib.sh:62-63`、`pip-install/bin/build:80-103`，preflight 提示还写着“确保解释器自带 pip、setuptools”。
- 文档已同步成同一结论：`docs/design/base/DES-004-cache-layout.md:146`、`docs/design/base/DES-007-constraints.md:47`、`docs/design/components/DES-018-buildpack-components.md:84`、`docs/guides/troubleshooting/GUD-010-private-python-deps.md:98`。
- 所有 Python 夹具都 pin 了 3.11（例如 `project/offline-paketo-bk/fixtures/py-sdist/app_desc.yaml:20`），所以矩阵测试不会覆盖默认 3.12 路径。

影响：

默认 3.12 + 离线 sdist 时，构建隔离阶段找不到 setuptools，`uv pip install` 失败；文档却告诉用户“通常无需处理”。旧的 `pip-install/bootstrap/` 至少能兜住这一点。

另外，旧 bootstrap 同时提供 `wheel`，新方案只依赖解释器自带的 setuptools；如果 sdist 的 `build-system.requires` 显式包含 `wheel`，离线仍会失败，而 preflight 只检查 `setuptools-*.whl`，不会提示。

建议：

- 如果必须支持 3.12+：在 builder/find-links 中保留一份 `setuptools`（必要时还有 `wheel`）wheel，或把 `poetry-core` 等一起物料化。
- 如果只支持 3.11：把 `BP_CPYTHON_VERSION` 默认值改成 3.11，并在文档中明确 3.12 的离线 sdist 不在支持范围。
- 增加一个 3.12 sdist 夹具，避免 3.11-only 的矩阵继续掩盖问题。
- 修正 preflight 提示和四份文档的“ensurepip/_bundled 提供 setuptools”表述。

## P1：逻辑与元数据问题

### 1. `mismatch` 是死变量，版本不匹配告警永远不会打印

`cpython/bin/build:128` 在 `pick_cached` 内给 `mismatch` 赋值，但函数在 `cpython/bin/build:140` 通过 `$(pick_cached)` 的子 shell 调用，赋值不会传回父 shell。因此 `cpython/bin/build:145` 的“缓存只有 X，请求 Y”永远不会输出。

这是旧代码遗留的问题，但本次重构保留了它。建议让 `pick_cached` 同时输出路径和实际版本，或改成在当前 shell 调用并通过全局结果返回。

### 2. `variables.toml` 的 `defined_in` 已过期

- `UV_INDEX_URL`/`PIP_INDEX_URL` 现在由 `pip-install/bin/_lib.sh` 的 `resolve_index` 读取，但 `buildpacks/paketo/variables.toml:47` 仍写 `pip-install/bin/build`。
- `BP_PIP_FIND_LINKS`/`PIP_FIND_LINKS` 现在由 `_lib.sh` 的 `resolve_find_links` 读取，但 `variables.toml:60` 仍写 `pip-install/bin/build`。

`cnb` 的 `buildvars.Check` 只校验 `defined_in` 文件存在，不校验变量文本，所以 CI 不会报错，但登记表已经不准确。`UV_EXTRA_INDEX_URL`、`UV_NO_INDEX` 仍在 `build` 中读取，可以保持不动。

### 3. `cnb buildpack layout` 单独执行时产物不完整

`common/uv.sh` 的复制只存在于 `project/common.just:36-48` 的 `layout` 配方里，而且只在 `bin/build` 中出现 `_uv.sh` 时才复制。因此：

- 项目自己的 `just builder`（依赖 `layout`）可以工作；
- 直接执行 `cnb buildpack layout` 得到的 buildpack 缺少 `bin/_uv.sh`，构建时 source 失败；
- 文档仍在展示直接执行 CLI 的方式（`docs/design/base/DES-006-cnb-binaries.md:68`、`docs/guides/binaries/GUD-003-cnb.md:85`）。

另外 `cp` 保留了源文件权限：实测 layout 中 `_uv.sh` 为 `0600`，而 `cnb buildpack layout` 其他文件为 `0644`。builder Dockerfile 的 `chown` 能兜住当前流程，但建议用 `install -m 0644` 或复制后 `chmod 0644`，保证产物可读性稳定。

如果后续有 helper 被 `bin/detect` 或 `_lib.sh` 引用，当前“只 grep bin/build”的复制条件也会漏掉它。

## P2：文档标准冲突

`docs/ai/AI-007-shell-build.md` 要求所有 `bin/detect`、`bin/build` 以 `#!/usr/bin/env bash` + `set -Eeuo pipefail` 开头（`docs/ai/AI-007-shell-build.md:5`），但所有 buildpack 实际都是 `#!/bin/sh`，因为 distroless builder 只有 busybox ash。两个新脚本的头部注释也明确说明不能使用 bash 专属能力。

同时：

- 该文件没有任何 Markdown 代码围栏（全文没有 ```），代码块不会正常渲染；
- `docs/ai/AI-007-shell-build.md:188` 建议 `shellcheck -o all -s bash`，与 `script/justfile:143` 的 `-S warning -s sh` 不一致；
- `docs/ai/AI-007-shell-build.md:200` 说“至少保证没有 error 级发现，warning 逐条确认”，但门禁 `-S warning` 实际上把 warning 当失败。

建议把文档改成“默认 POSIX sh（distroless），bash 仅用于保证有 bash 的脚本”，补上 EXIT trap、pipefail 兼容写法和按文件选择 shellcheck 方言的规则，并修复代码围栏。

## 已验证通过的部分

- `_uv.sh` 单一真源和 layout 复制能工作：`.build/buildpacks/paketo-buildpacks_cpython/*/bin/_uv.sh`、`.build/buildpacks/paketo-buildpacks_pip-install/*/bin/_uv.sh`、`_lib.sh` 均已落位。
- `common/uv.sh`、`pip-install/bin/_lib.sh` 本身通过 shellcheck（无告警）。
- `resolve_find_links` 改为 `return 1`，`find_python_bin` 不再依赖 `ls | head`，比拆分前的错误传播更好。
- `ensurepip` 不带 `--default-pip` 时确实只生成 `pip3`/`pip3.11`，当前补裸 `pip` 软链的逻辑在 3.11.18 上实测有效。
- `uv_run`/`uv_run_timeout` 统一了 uv 定位、缓存目录和超时，缓存路径与文档中的 `<cache>/targets/<t>/python/uv` 一致。

## 既有风险（非本次引入，供后续处理）

- `cpython/bin/build:183` 只在 `layer/bin/python3` 不存在时复制解释器。若 CNB 恢复了 `cache=true` 的 layer，版本切换（例如 3.11 -> 3.12）仍会继续使用旧解释器；需要记录版本并在不匹配时删除/重建 layer。
- `cpython/bin/build:184-185` 的 `cp -a` 失败只打印告警；随后 `cpython/bin/build:196` 可能把缓存路径或 `/cnb/runtimes` 挂载路径软链进 launch 层。若运行时不挂载这些路径，运行期解释器会悬空。建议复制失败直接失败构建，或至少不要生成指向 build-only 路径的 launch 软链。

## 处理结果（2026-12-08）

| review 条目 | 处理 | 提交/位置 |
|---|---|---|
| P0-1 shellcheck 门禁 | 15 条告警清零（SC3040×9 加豁免说明、SC2034×5 删未用变量、SC2155 拆赋值）；顺带补 `script/check-updates.sh` 的 SC2164 | `14c8030` |
| P0-1b 共享脚本 `0600` | 源码 `chmod 0644`，复制改 `install -m 0644`（`0600` 经镜像 `chmod +x`→`0711 root:root` 会让非 root 读不到） | `14c8030` |
| P0-2 3.12 无 setuptools | **未解决**，转入独立决策：解释器 `ensurepip/_bundled` 自 3.12 起只有 pip，离线 sdist 需另一来源（物料 setuptools 或默认降到 3.11） | 见 py-wheels/README 与后续讨论 |
| P1-1 `mismatch` 死变量 | `pick_cached` 改为当前 shell 调用（`_pick_path` 回传），实测能打印「缓存只有 3.11.18，请求 3.12」 | `14c8030` |
| P1-2 `defined_in` 过期 | `UV_INDEX_URL`/`BP_PIP_FIND_LINKS` 指向 `common/python-sources.sh` | `14c8030` / `dfb559a` |
| P1-3a CLI 单独 layout 不完整 | 共享脚本注入 + vendor 合并**移入 Go `buildpack.Layout()`**（新增 `--vendor`，默认 `<dir>/../vendor`），justfile 收敛为单条命令；补 `layout_test.go` | 本轮 |
| P1-3b 复制权限 | 同上（`install -m 0644`） | `14c8030` |
| P2 `shell-build.md` 冲突 | 重写为「默认 POSIX sh + 按文件选方言 + 对齐门禁」 | 本轮 |
| 既有风险 1：层复用不刷版本 | 层内 `.python-version` 版本戳，不匹配即重建解释器树 | `f2a8122` |
| 既有风险 2：`cp -a` 失败仍继续 | 改为硬失败；并要求解释器必须落到层内，不再生成指向缓存/`/cnb/runtimes` 的 launch 软链 | 本轮 |
