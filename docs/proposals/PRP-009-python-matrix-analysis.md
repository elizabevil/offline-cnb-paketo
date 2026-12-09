# Python 离线构建矩阵：现状与漂移分析

> 状态：**提案**。分析记录 + 调整建议，建议部分未执行。
> 分析对象：[project/offline-paketo-bk/tests/python/python-matrix.sh](../../project/offline-paketo-bk/tests/python/python-matrix.sh)
> 入口：`just test-python-matrix`（项目 justfile）或 `just test-bk-python-matrix`（仓库根 justfile）
> 基线：`5bb404b`（2026-12-07），工作树干净
> 范围：只做静态分析，不改脚本；文中“待实测”项尚未执行完整矩阵
> 文档性质：测试脚本的现状分析与调整建议，不是测试结果矩阵；执行结果以运行日志
> 与 [`docs/guides/`](../guides/) 为准

## 1. 结论

脚本**没有完全失去目的**：它仍然是 L6 构建级验收，验的是“应用能否真的被
`bksmartpacker` + builder 构建出来”，而不是单个 buildpack 的单元行为。这部分职责
仍然有效，且 `case_ok` 对 `no-index` / `find-links` 的断言与当前实现是一致的。

但脚本的**原始目的已经发生漂移**，现在至少有三层“旧语义”残留：

1. **原始的核心是内容寻址缓存 staging 与缓存复用。** 初始版本断言
   `pymirror/local-<hash>` 命中、缓存内分发文件齐全、二次构建复用同一目录。
   `98ef64d` 移除 `pymirror` 后，这些断言被替换成对 `find-links` 字符串的比较；
   `case_reuse` 仍叫“缓存复用”，实际不再验证缓存。
2. **依赖供给方式已经改变。** `d1089c3` 把各夹具 wheel 预置入库，`32b5be0` 又合并为
   共享的 `fixtures/py-wheels/`。非 `py-real` 夹具的 `prepare_wheels → wheelhouse.sh`
   分支实际上不再触发；`wheelhouse.sh` 只服务 `py-real`。
3. **“离线矩阵”的默认入口不再纯离线。** 默认目标包含 `py-real`，且每个非私库夹具
   都会先跑 `case_online`。冷缓存下整个默认流程必须联网；`GUD-011-verify.md` 所说的
   “全程断网”只对已经预热的缓存成立。同时，`ensure_interpreter` 声称“联网预热”，
   实际调用的却是 `build-offline`（网络 `none` + `UV_NO_INDEX=1`），在全新缓存上
   必然失败，只是被后续 `case_online` 偶然掩盖。
4. **用例顺序与输出都不可审计。** 当前是“按夹具交错”的 online → offline →
   reuse，缺少“先完成全部在线下载，再统一离线”的阶段边界；同时 `just package`
   的构建信息被重定向进日志，终端只剩统一的 `PASS` / `FAIL` 标签，无法从输出
   判断实际测了什么（Python 版本、包集合、产物大小/哈希、是否真的读到了 wheel）。

另外，`1c24550` 刚让脚本的 builder 镜像名支持 `BKS_BUILDER_VARIANT` /
`BKS_BUILDER_LIBC`，但缓存路径、wheel 资产和 `wheelhouse.sh` 仍是 `linux-amd64-gnu`
专用；变体/架构支持只完成了一半。

### 过时内容速查

| 脚本内容 | 状态 | 原因 |
|---|---|---|
| `ensure_interpreter` 的“联网预热” | **失效** | 调用的是 `build-offline`（网络 none） |
| 非 `py-real` 的 `prepare_wheels → wheelhouse.sh` | **死路径** | `fixtures/py-wheels/` 已入库且永远非空 |
| `case_reuse` | **名存实亡** | 只比较 `find-links` 字符串，不再验证缓存 |
| 默认全量 `test-python-matrix` | **非纯离线** | 默认含 `py-real`，且先跑 `case_online` |
| 按夹具交错的 online → offline | **顺序不清晰** | 缺少全局在线阶段与“下载完成”边界 |
| 统一的 `PASS` / `FAIL` 标签 | **不可审计** | 构建输出被重定向，无版本/包/产物信息 |
| `targets/linux-amd64-gnu` 硬编码 | **过时** | builder 已支持 variant/libc/arm64 |
| `GUD-011-verify.md` / `wheelhouse.sh` 中的旧 wheel 路径 | **过时** | 已迁移到 `fixtures/py-wheels/` |

## 2. 原始目的（`2b5d121`）

初始矩阵的目标写得很明确：

- 5 个 BK 夹具：`py-pure`、`py-native`、`py-sdist`、`py-real`、`py-multi`
- 真断网（`--network none`）+ 离线安装（`UV_NO_INDEX=1`）
- 依赖由 `wheelhouse` 取到 `.cache/deps/wheels/<case>`
- 构建时由工具把 wheel 目录暂存为 `pymirror/local-<hash>`，再挂载给 buildpack
- 断言包括：
  1. 构建成功；
  2. `find-links` 指向 `local-<hash>`；
  3. `no-index: true`；
  4. 源 wheel 与缓存目录中的分发文件数量一致；
  5. 二次构建复用同一个 `local-*` 目录。
- 当时 `py-sdist` / `py-real` 还是 `XFAIL`（sdist 依赖尚未支持），矩阵输出
  `16 PASS / 2 XFAIL`。

也就是说，原始脚本同时承担了**构建验收**和**依赖暂存/缓存回归**两个职责。

## 3. 演进时间线

| 提交 | 变更 | 对脚本的影响 |
|---|---|---|
| `2b5d121` | 新增矩阵 | 5 夹具、真断网、`pymirror` staging、缓存复用断言 |
| `709cbb0` | 私库包夹具 | 增加 `case_private_missing` |
| `83418c5` | 在线构建用例 | 增加 `case_online`，矩阵开始同时覆盖在线路径 |
| `98ef64d` | 移除 `local-<hash>` 缓存目录 | **关键转折**：断言改为 `/cnb/share/wheels` + `find-links`；删除 `case_complete`；`case_reuse` 退化为字符串比较 |
| `be656bd` | 缓存隔离、py-real 现场拉取、哈希清单 | 引入 `.cache/test-*`、`ensure_interpreter`、依赖哈希校验 |
| `c578005` | 简化矩阵、生成物入库 | `prepare-py-real.sh` / `prepare-wheels.sh` 固化，脚本精简 |
| `a7e2a6f` | 输入准备各归其位 | `fixtures/` 与 `scripts/wheelhouse.sh` 分工 |
| `d1089c3` | 各夹具 wheel 预置入库 | 离线用例不再取依赖；`wheelhouse` 只服务 `py-real` |
| `32b5be0` | 共享 `py-wheels/` | 非 `py-real` 的 `prepare_wheels` 下载分支成为死路径 |
| `1b50719` | 修正路径与 builder 检查 | 脚本从硬编码镜像名改为按 justfile 规则推导 |
| `1c24550` | builder 变体统一 | 镜像名支持 variant/libc，但缓存路径未同步 |

`98ef64d` 的提交说明已经点明：“不再有 local-<hash> 缓存目录，断言改为构建成功、
离线生效、find-links 指向 /cnb/share/wheels、二次构建 find-links 保持一致。删除
「分发文件全部入库」用例（已无缓存副本可查）。” 这正是“原始目的消失”的节点。

## 4. 当前实际行为

入口与默认目标：

```text
just test-python-matrix                 # 默认：py-pure py-native py-multi py-sdist py-real py-private
just test-python-matrix py-sdist        # 指定夹具
```

主循环（`python-matrix.sh:161-168`）对每个夹具依次执行：

```text
case_online（py-private 除外） → case_ok（离线） → case_reuse（再离线一次）
py-private 额外执行 case_private_missing
```

| 用例 | 实际动作 | 断言 | 冷缓存需要网络？ |
|---|---|---|---|
| `case_online` | `just build-online`，不提供 wheel 目录 | 构建成功；`$CACHE/targets/linux-amd64-gnu/python/uv` 非空；日志含 `Download`（否则 SKIP） | 是（解释器 + 依赖） |
| `case_ok` | `just build-offline`，`UV_NO_INDEX=1` + `network none` | 构建成功；`no-index: true`；`find-links: /cnb/share/wheels` | 否（依赖已入库），但解释器必须在缓存 |
| `case_reuse` | 再执行一次 `build` | 两次日志中的 `find-links` 字符串相同 | 否 |
| `case_private_missing` | 只给公网 wheel 的离线构建 | 构建失败，且日志含 `cw-cornerstone was not found` | 否 |
| `ensure_interpreter` | 缓存无 `install` 时执行 `just build-offline` | 无显式断言，失败被忽略 | **是，但网络被设为 none** |

### 4.1 当前顺序

主循环按夹具交错（`python-matrix.sh:161-167`）：

```text
py-pure:   online → offline → reuse
py-native: online → offline → reuse
...
py-real:   online → offline → reuse
py-private: offline → private_missing
```

也就是说，`py-pure` 的离线构建会发生在 `py-native` 的在线构建之前。如果目标是
“先完成所有在线下载，再统一离线”，现在没有这个阶段边界；结果会受目标参数顺序
影响（例如 `py-pure py-real` 与 `py-real py-pure` 的缓存状态不同）。

### 4.2 当前输出

- 共享脚手架 `ok/no/sk` 只打印固定标签；`has` / `find_links` 只返回布尔值，
  不打印命中的实际行。
- `python-matrix.sh:71`、`:82`、`:90`、`:120` 把 `just package` 的 stdout/stderr
  整体重定向到 `.cache/test-logs/*.log`。
- `just package` 本身会打印产物路径、缓存大小、`--inspect` 包结构和 sha256
  （`project/offline-paketo-bk/justfile:146-152`），但这些信息都被重定向吞掉。
- 终端只能看到 `== py-pure ==` 和 `PASS 构建成功` 之类的行；失败时也不会自动
  输出日志尾部或关键错误行，更不会显示 Python 版本、安装包数量、产物哈希。

因此，“构建成功”只说明命令退出码为 0，不能说明实际构建内容是否与用例意图一致。

仍然有效的部分：

- L6 定位：真实走 `bksmartpacker → builder → lifecycle → buildpack`，不是 mock。
- 夹具覆盖：纯 wheel、平台相关 wheel、多模块、sdist、私库包、真实上游项目。
- 离线断言与当前实现匹配：`pip-install/bin/build` 会打印
  `find-links: ...` 与 `no-index: true`，`BKS_WHEELS_DIR` 由 bksmartpacker
  只读挂载到 `/cnb/share/wheels` 并注入 `BKS_PY_WHEELS_ROOT`。
- 私库缺包用例仍然能验证“错误信息点名缺失包”这一可读性要求。
- 测试缓存/产物/日志/源码都隔离在 `.cache/test-*`，不碰生产缓存。

## 5. 漂移与问题清单

### P1：默认全量不是“离线矩阵”

证据：

- `python-matrix.sh:159` 默认目标包含 `py-real`。
- `python-matrix.sh:164` 对每个非私库夹具先跑 `case_online`。
- `tests/python/README.md:59` 写“联网：仅 `py-real` 需要”。
- `docs/guides/GUD-011-verify.md:136-138` 写“跑离线用例（依赖已预置，全程断网）”，
  但命令包含 `py-pure ... py-private`，脚本仍会为每个夹具执行在线用例。

影响：

- 冷缓存下，默认流程必须联网安装 CPython 和在线依赖；“全程断网”不成立。
- 想用该入口做离线回归时，网络失败会先让 `case_online` 失败，随后离线用例
  可能因缓存已被预热而通过，结果语义混杂。
- `py-real` 既需要拉源码又需要下载 54 个依赖，不应混在默认离线集里。

建议：至少把在线/离线拆成阶段；如果 CI 需要独立入口，再按 §7 拆分。

### P1：用例顺序应按“在线下载 → 离线验收”分阶段

证据：

- `python-matrix.sh:161-167`：按夹具循环，每个夹具内部执行
  `case_online → case_ok → case_reuse`。
- `python-matrix.sh:164-165`：在线用例确实排在离线用例之前，但这是**夹具内部**
  的顺序，不是矩阵级阶段。
- `python-matrix.sh:156`：`ensure_interpreter` 在循环前执行，本应承担“先联网
  准备好解释器”的职责，但它实际不可用（见下一节）。

影响：

- 没有“所有在线下载已完成”的明确边界；`py-pure` 的离线构建可能早于
  `py-native` / `py-real` 的在线下载，离线结果依赖传入的目标顺序。
- 在线与离线的 PASS 混在同一个计数里，无法回答“在线阶段是否全部通过”
  “离线阶段是否在下载完成后执行”。
- `ensure_interpreter` 失败后，实际是第一个 `case_online` 在充当预热；顺序一旦
  调整（例如只跑 `py-private`），行为就变。

建议：把矩阵改成显式三阶段，并打印阶段头：

```text
phase online   所有非私库夹具：构建 + 下载依赖 + 预热解释器
phase offline  所有目标夹具：断网 + UV_NO_INDEX + wheel 挂载验收
phase private  py-private：缺私库包的失败路径
```

阶段内再按夹具循环。phase online 的下载结果应作为 phase offline 的前置条件：
phase online 失败的夹具，phase offline 明确 SKIP 并打印原因，而不是让离线用例在
缓存不完整时给出模糊失败。对于依赖已入库的夹具，phase online 失败不一定阻断
phase offline，但结果中必须标注“在线未验证”，不能把离线 PASS 当成在线也 PASS。
如果离线阶段希望验证“热缓存离线”，应在文档中写明；如果要验证“冷缓存离线”，
应在 phase offline 前清理对应 uv 缓存，两者不要混为一谈。

### P1：统一 `PASS` 标签无法证明真实测试内容

证据：

- 共享脚手架 `ok/no/sk` 只打印固定标签；`has` / `find_links` 只返回布尔值，
  不输出实际匹配行。
- `python-matrix.sh:71`、`:82`、`:90`、`:120`：`just package` 的完整输出被重定向
  到 `.cache/test-logs/*.log`。
- `project/offline-paketo-bk/justfile:146-152`：`just package` 本来会打印产物路径、
  缓存目录大小、`--inspect` 包结构和 sha256，但这些都被重定向隐藏。
- `python-matrix.sh:94-100`：`case_ok` 只报告“构建成功 / 离线模式生效 /
  find-links 指向”，没有 Python 版本、包数量、wheel 文件数或产物信息。
- `python-matrix.sh:109`：`Download` 未命中时只记 SKIP，没有说明是“缓存已热”
  还是“在线路径未走通”。
- `python-matrix.sh:122-123`：私库缺包失败时只 grep 关键句，不打印错误上下文。

影响：

- `PASS 构建成功` 只证明命令退出码为 0，不能证明实际测的是哪个 Python 版本、
  装了哪些包、依赖是否来自 `/cnb/share/wheels`、产物是否完整。
- 在线 / 离线 / 私库用例的输出格式完全一致，终端无法区分“测了什么”和
  “为什么通过”；排查时必须自己找到 `.cache/test-logs`。
- `just package` 已有的构建信息（包结构、产物大小、sha256）被浪费，测试结果
  无法作为可审计记录。

建议：为每个用例输出“上下文 + 证据 + 产物”三类信息，例如：

```text
[online ][py-pure] builder=... platform=linux-amd64 target=linux-amd64-gnu
                   log=.cache/test-logs/py-pure-online.log
                   PASS build artifact=s-mart.tar.gz size=... python=3.11.18 packages=...
[offline][py-pure] wheels=fixtures/py-wheels files=16 find-links=/cnb/share/wheels no-index=true
                   log=.cache/test-logs/py-pure.log
                   PASS build artifact=s-mart.tar.gz sha256=... packages=...
```

落地方式：

- 构建时用 `tee "$LOG/$f.log"`，或成功时不刷全量、失败时自动
  `tail -n 50` / `grep` 关键行，并始终打印日志路径。
- 从日志/产物提取并打印：Python 版本、安装包数量、`find-links` 实际行、
  `no-index` 实际行、`s-mart.tar.gz` 大小/哈希、`--inspect` 的模块/进程摘要；
  包数量也可以从构建产物的 layer SBOM（`*.sbom.cdx.json`）统计。
- 失败时打印期望值与实际值（例如期望 `find-links: /cnb/share/wheels`，实际取到的行）。
- 结果为机器可读行（TSV/JSON），至少包含
  `phase,fixture,case,status,log,artifact,sha256,packages`，便于 CI 汇总。

### P1：`ensure_interpreter` 的预热路径自相矛盾

证据：

- `python-matrix.sh:65-72`：注释说“联网预热一次”，调用 `just build-offline`。
- `project/offline-paketo-bk/justfile:38-42`：`build-offline` 固定
  `BKS_CONTAINER_NETWORK=none` 与 `BKS_BUILD_ENV=UV_NO_INDEX=1`。
- `buildpacks/paketo/cpython/bin/build:93-113`：缓存未命中时执行
  `uv python install`，需要网络；失败后直接 `exit 1`。

影响：

- 全新缓存上，预热构建必然失败；函数没有检查返回值，失败只留在
  `.cache/test-logs/warmup.log`。
- 如果目标列表包含任一非私库夹具，后续 `case_online` 会联网安装 CPython，
  预热失败被偶然掩盖；如果只跑 `py-private`，则离线用例会因解释器缺失而失败。
- 这也解释了为什么“仅 py-real 需要联网”的文档描述在实际运行中不成立。

建议：预热改用 `build-online`（或不带 `UV_NO_INDEX`/`network none` 的专门
recipe），并在预热后校验请求版本是否真的存在；失败要显式报错或 SKIP。

### P1：缓存 target 仍硬编码 `linux-amd64-gnu`

证据：

- `python-matrix.sh:67`（预热）与 `:106`（在线 uv 缓存）都写死
  `$CACHE/targets/linux-amd64-gnu/python/...`。
- `python-matrix.sh:141-150` 已经按 `CNB_PLATFORM` / `BKS_BUILDER_VARIANT` /
  `BKS_BUILDER_LIBC` 推导 builder 镜像名。
- buildpack 实际按 `targets/<os>-<arch>-<libc>/` 分目录
  （`cpython/bin/build:22-39`，`pip-install/bin/build:22-39`）。

影响：

- `BKS_BUILDER_LIBC=musl` 时，真实缓存在 `linux-amd64-musl`，脚本仍检查
  `linux-amd64-gnu`，预热和 uv 缓存断言都会误判。
- `CNB_PLATFORM=linux/arm64` 时，脚本仍检查 `linux-amd64-gnu`；虽然 builder
  镜像名会变成 arm64，但缓存检查不可能通过。
- 目录“非空”不等于版本匹配：缓存里只有 CPython 3.12 时，
  `ensure_interpreter` 会误以为 3.11 已就绪，离线构建随后在 cpython
  buildpack 内失败。

建议：抽出与 buildpack 一致的 `target_of`，用 `CNB_TARGET_OS/ARCH/LIBC`
（或从 `CNB_PLATFORM` + `BKS_BUILDER_LIBC` 推导）生成缓存路径；预热检查
按请求版本 `python3 -c 'import sys; ...'` 校验，而不是只看目录非空。

### P1：`case_reuse` 已不是缓存复用用例

证据：

- `python-matrix.sh:126-134`：比较两次构建日志中的 `find-links` 字符串。
- `98ef64d`：原 `case_reuse` 比较 `pymirror/local-*` 目录数量，现已无
  `pymirror`；`case_complete` 也被删除。
- `tests/python/README.md:31` 仍写“二次构建解析到同一个 find-links（缓存复用）”。

影响：

- `find-links` 来自 buildpack 的固定输出，只要 `BKS_WHEELS_DIR` 挂载成功，
  两次构建必然相同；该断言不能发现 uv 缓存失效、重复下载、缓存目录被清空等
  原始用例要覆盖的问题。
- 用例名称与断言不一致，容易让后续维护者误以为缓存回归仍被覆盖。

建议：要么改名为 `case_find_links_stable`（明确它只验证挂载参数稳定），
要么设计真正的缓存断言，例如冷/热两次构建对比下载行为、包集合或构建耗时。
如果当前实现已不维护 `pymirror`，原缓存语义应删除而不是保留空壳。

### P2：离线用例可能被在线用例的 uv 缓存掩盖

证据：

- `python-matrix.sh:164-165`：先 `case_online`，再 `case_ok`；两者共用
  `$CACHE`。
- `case_online` 会向 `$CACHE/targets/.../python/uv` 写入依赖缓存。
- `case_ok` 的断言只有日志字符串 `find-links: /cnb/share/wheels` 与
  `no-index: true`，没有验证分发内容确实来自挂载目录。

影响（待实测确认）：

- `uv --no-index --find-links /cnb/share/wheels` 仍可能从 uv 缓存复用已下载的
  wheel；即使 `/cnb/share/wheels` 中的 wheel 内容有问题，只要缓存里有可用副本，
  构建仍可能通过。此时“离线构建证明 wheel 供给正确”的力度被削弱。
- 该问题不会让用例必然失败，但会让失败定位变难。

建议：先明确离线阶段的语义。若定义为“热缓存离线”，保留 uv 缓存即可，但输出中要
说明“依赖可能来自 uv 缓存”，不要把 PASS 解释成“wheel 内容已验证”；若要验证
wheel 供给，使用冷 uv 缓存或独立缓存目录，并在日志/产物层面校验包来源。至少应在
文档中说明当前断言只覆盖“挂载与开关”，不覆盖“分发内容来源”。

### P2：`prepare_wheels` / `wheelhouse.sh` 对非 `py-real` 已成死路径

证据：

- `python-matrix.sh:46-62`：非 `py-real` 返回 `fixtures/py-wheels/`；
  `prepare_wheels` 只在目录为空时调用 `wheelhouse.sh`。
- `fixtures/py-wheels/` 已入库（16 个文件，约 2.0 MB），目录永远非空。
- `scripts/wheelhouse.sh:8-9` 仍写“多数夹具的依赖已预置在
  `fixtures/<case>/wheels/`”，与实际共享目录不一致。
- `docs/guides/GUD-011-verify.md:148` 仍引用旧的 `fixtures/<case>/wheels/`。

影响：

- 非 `py-real` 的 `prepare_wheels` 实际只做一次 `ls -A`，不会下载，也不会
  校验共享目录是否覆盖该夹具的 requirements。
- 文档中的旧路径会误导排障（尤其是“缺包”场景）。
- 共享目录的 16 个文件/2.0 MB 是当前快照，后续增删依赖时文档数字容易过期。

建议：简化非 `py-real` 分支为“直接使用共享目录”；明确共享目录由
`fixtures/README.md` 的 `wheelhouse.sh` 命令维护；同步修正
`wheelhouse.sh` 头部与 `GUD-011-verify.md` 的旧路径。

### P2：`case_online` 的断言弱且可能受环境影响

证据：

- `python-matrix.sh:102-110`：
  - uv 缓存路径硬编码 `linux-amd64-gnu`；
  - `has "$f-online" "Download"` 失败时记 SKIP，不区分“缓存已热”与“在线路径没走通”；
  - `build_online` 只设置 `BKS_CACHE_HOST_DIR`，没有清除父环境可能存在的
    `BKS_WHEELS_DIR` / `UV_NO_INDEX`。
- `project/offline-paketo-bk/justfile:46-49`：`build-online` 没有显式
  `BKS_WHEELS_DIR=` 或 `UV_NO_INDEX=`。

影响：

- 如果调用者 shell 里残留 `BKS_WHEELS_DIR` 或 `UV_NO_INDEX=1`，所谓“在线”
  构建可能仍挂载 wheel 目录或走离线模式，用例失去意义。
- `Download` 断言在缓存热时必然 SKIP，无法区分“首次在线成功”与“根本没联网”。
- uv 缓存路径硬编码导致非 amd64/gnu 组合误报“缓存为空”。

建议：`build-online` 显式清空 `BKS_WHEELS_DIR`、`UV_NO_INDEX` 等变量；
uv 缓存路径使用统一的 target 推导；`Download` 改为显式的“联网/离线”前置
条件，或在 SKIP 时打印原因。

### P2：`py-real` 的 wheel 目录只在为空时刷新

证据：

- `python-matrix.sh:46-52`：`py-real` 使用 `$WHEELS/py-real`。
- `python-matrix.sh:56-61`：目录非空直接返回，不比较 requirements 或上游提交。
- `fixtures/py-real/prepare.sh`：源码按 `microblog.sha` 钉住；依赖版本由上游
  requirements + `requirements.sed` 决定。
- `fixtures/README.md:24-25`：`py-real` 由 `wheelhouse.sh` 现场下载。

影响：

- 上游提交或 `requirements.sed` 变化后，旧的 `$WHEELS/py-real` 仍会被复用，
  离线构建可能装到旧版本，或因为缺少新包而失败。
- `case_online` 已经为 `py-real` 下载过依赖并写入 uv 缓存，随后
  `case_ok` 又通过 `wheelhouse.sh` 下载一遍 wheel，存在重复网络开销。

建议：把 `py-real` 标记为显式在线用例；在准备 wheel 时记录上游提交/依赖
清单指纹，指纹变化才刷新；或复用在线构建的 uv 缓存生成 find-links 目录。

### P2：平台/变体支持只完成了一半

证据：

- `fixtures/py-wheels/` 中的二进制 wheel 是 `cp311` + `manylinux x86_64`
  （如 `charset_normalizer`、`greenlet`、`MarkupSafe`）。
- `scripts/wheelhouse.sh:18-21` 固定
  `--platform manylinux_2_28_x86_64 --platform manylinux2014_x86_64`、
  `--python-version 3.11 --abi cp311`。
- `python-matrix.sh:141-150` 支持 arm64 镜像名；`case_private_missing`
  复制的也是 x86_64 wheel。

影响：

- `CNB_PLATFORM=linux/arm64` 时，离线用例和 `py-real` 的依赖资产不匹配；
- `BKS_BUILDER_LIBC=musl` 时，manylinux wheel 不能用于 musl 运行时；
- 脚本表面支持这些变量，实际只有 `linux-amd64-gnu` 组合可用。

建议：在 README/脚本入口明确“当前仅支持 linux-amd64-gnu”，或为 arm64/musl
准备对应 wheel 资产并参数化 `wheelhouse.sh`。在支持前，不要把变量支持宣传为
完整矩阵支持。

### P3：`case_private_missing` 的局部目录与包清单是硬编码

证据：

- `python-matrix.sh:113-124`：`$WHEELS/py-private-public` 只 `mkdir -p`，
  不清理旧内容；公网包名写死为 `requests certifi charset_normalizer idna urllib3`。
- 断言依赖 uv 的错误文本 `cw-cornerstone was not found`。

影响：

- 上一次运行残留的 wheel 可能让“缺包”用例提前满足依赖，或引入无关文件；
- 公网依赖变化时需要手工同步包名；
- uv 错误文案变化会让断言失效。

建议：每次 `rm -rf "$partial"` 后重建；从 `py-private` 的 requirements 中
减去私库包清单来生成公网包集合；断言同时检查非零退出码与关键包名，不依赖
完整句式。

### P3：builder 名字推导的边界

证据：

- `python-matrix.sh:146`：`[ "$arch" = "amd64" ] || arch="arm64"`，任何非
  `amd64` 的 arch 都会被折叠成 `arm64`。
- `python-matrix.sh:152`：固定调用 `script/bin/cnb-linux-amd64`。
- `python-matrix.sh:143`：`CNB_PLATFORM` 默认 `linux-amd64`，而项目 justfile
  默认按宿主架构（`arch()`）推导。

影响：

- arm64 宿主上，脚本默认检查 amd64 builder，且 amd64 cnb 二进制可能无法执行；
- `linux-riscv64` 等不支持的值会被静默映射成 arm64，报错信息不准确。

建议：只接受 `linux-amd64` / `linux-arm64`，其余直接报错；默认值改为与
justfile 一致的宿主架构；cnb 二进制按宿主/平台选择。

### P3：文档口径与代码不同步

| 位置 | 当前写法 | 实际 |
|---|---|---|
| `tests/python/README.md:59` | 联网仅 `py-real` 需要 | 在线用例对每个非私库夹具都跑；冷缓存还需要联网装解释器 |
| `tests/python/README.md:31` | `case_reuse` 验证“缓存复用” | 只比较 `find-links` 字符串 |
| `tests/python/README.md:7` | 覆盖“在线 / 离线 / ... / 缓存复用” | 缓存复用的断言已名存实亡 |
| `docs/guides/GUD-011-verify.md:136` | 离线用例“全程断网” | 脚本先跑在线用例；冷缓存必须联网 |
| `docs/guides/GUD-011-verify.md:148` | 缺包查 `fixtures/<case>/wheels/` | 已改为共享 `fixtures/py-wheels/` |
| `scripts/wheelhouse.sh:8` | 多数夹具预置在 `fixtures/<case>/wheels/` | 已改为 `fixtures/py-wheels/` |
| `fixtures/README.md:18` | 16 个文件、约 2.0 MB | 当前准确，但增删依赖后容易过期 |

这些不是脚本逻辑错误，但会让接手者按旧模型理解测试，进一步放大“失去目的”的
感觉。建议与脚本调整同批修正，至少先修正 `GUD-011-verify.md` 的旧路径与“全程断网”表述。

## 6. 保留 / 调整 / 删除

### 保留

- **L6 构建级验收**：真实构建应用，不走 mock。
- **夹具设计**：纯 wheel、平台相关 wheel、多模块、sdist、私库、真实项目。
- **`case_ok` 的核心断言**：构建成功、`no-index: true`、`find-links` 指向
  `/cnb/share/wheels`。这三条与当前 `BKS_WHEELS_DIR` 实现直接对应。
- **`case_private_missing`**：验证私库缺包时报错可读，是差异化价值。
- **测试隔离**：`.cache/test-*`、独立缓存与产物目录。
- **`py-real` 的现场组装**：保持上游源码不入库，只钉提交号。

### 调整

- 用例顺序改为“在线阶段 → 离线阶段”，先完成下载/预热，再统一离线验收。
- 拆分“离线默认入口”和“在线/真实项目入口”（如果 CI 需要独立入口）。
- 预热改用联网 recipe，并校验解释器版本。
- 缓存 target 统一推导，覆盖 arch/libc。
- `case_reuse` 改名或重写为真正的缓存/幂等断言。
- `build-online` 清理可能泄漏的 `BKS_WHEELS_DIR` / `UV_NO_INDEX`。
- 离线用例考虑冷 uv 缓存，避免被在线用例预热掩盖。
- `py-real` 增加依赖指纹，避免旧 wheel 目录静默复用。
- 明确平台限制（当前 `linux-amd64-gnu`），或补齐 arm64/musl 资产。
- 输出增加阶段、夹具、模式、日志路径、Python 版本、包数量、产物大小/哈希；
  失败时自动打印日志尾部与期望值/实际值。

### 删除或简化

- 非 `py-real` 的 `prepare_wheels → wheelhouse.sh` 回退分支（已不会触发）；
- `wheelhouse.sh` 头部与 `GUD-011-verify.md` 中的旧 `fixtures/<case>/wheels/` 路径；
- “缓存复用”这一已无对应断言的文档表述；
- 按夹具交错的 online → offline 循环（改为阶段循环）；
- 若不再需要在线用例的 `Download` 弱断言，可将其改为显式前置条件或独立用例。

## 7. 建议的目标形态

建议保留单入口，但把顺序改成“先在线下载，再离线验收”，并打印阶段头：

```text
just test-python-matrix

phase online   所有非私库夹具：在线构建，下载依赖，预热解释器；
               py-real 在这一阶段拉源码并准备 wheel
phase offline  所有目标夹具：断网 + UV_NO_INDEX=1，验证 wheel 挂载、
               no-index、产物与重复构建
phase private  py-private：缺私库包的失败路径
```

如果 CI 需要“纯离线回归”或“只跑在线”，再拆出两个入口：

```text
just test-python-online    # 仅 phase online
just test-python-offline   # 仅 phase offline；要求解释器/缓存已预热
```

具体改动建议（未执行）：

1. 抽 `target_of()`，与 buildpack 的 `cache_target()` 使用同一套
   `os-arch-libc` 规则；替换两处硬编码。
2. 用 phase online 替代 `ensure_interpreter`：在线构建完成后再检查请求版本
   （`python3 -c 'import sys; print(...)'`），失败时打印明确错误并退出，
   不再保留“用 build-offline 预热”的矛盾逻辑。
3. 主循环改为阶段循环：
   - phase online：所有非私库夹具；
   - phase offline：所有目标夹具，且只在前置在线阶段成功后执行；
   - phase private：最后执行。
   阶段 online 失败的夹具在阶段 offline 记为 SKIP 并打印原因，避免用不完整缓存
   得出模糊失败。
4. `case_reuse` 二选一：
   - 改名为 `case_repeat_build`，只验证重复构建在断网下仍成功；
   - 或增加真正的缓存断言（冷/热 uv 缓存对比、下载行为、包集合）。
5. 明确离线阶段的缓存语义：
   - “热缓存离线”：沿用 phase online 的 uv 缓存，验证下载后断网可构建；
   - “冷缓存离线”：清理对应 uv 缓存，验证依赖确实来自 `/cnb/share/wheels`。
   两者不要混在一个 PASS 里。
6. `build-online` 显式 `BKS_WHEELS_DIR= UV_NO_INDEX=`，避免环境泄漏。
7. 增加输出契约：每个用例打印上下文、实际断言行、日志路径、Python 版本、
   包数量、产物大小/哈希；失败时打印日志尾部与期望/实际差异。
8. 同步更新 `tests/python/README.md`、`docs/guides/GUD-011-verify.md` 与
   `scripts/wheelhouse.sh` 的路径/联网口径。

## 8. 验证边界

- 本文基于静态阅读与 git 历史，**没有执行完整矩阵**；涉及“冷缓存失败”
  “uv 缓存掩盖”的结论来自代码路径分析，标注为待实测。
- 顺序与输出建议尚未落地：当前脚本仍是按夹具交错，且终端只打印统一标签；
  构建信息仍在 `.cache/test-logs/*.log` 中。
- 如需确认输出问题：跑单个夹具，终端只会看到 `== <fixture> ==` 与固定 PASS 行；
  `== 产物路径 ==`、`== 包结构 ==`、`== 校验和 ==` 只存在于对应日志里。
- 当前机器 `.cache/test-cache/targets/linux-amd64-gnu/python/install` 已有
  CPython 3.11.18，且 uv 缓存存在，因此本地运行会跳过预热分支，无法直接
  复现全新缓存场景。
- 如需验证 P1 的预热问题：清理 `.cache/test-cache` 后只跑
  `test-python-matrix py-private`，观察 `warmup.log` 与离线用例失败原因。
- 如需验证 P2 的缓存掩盖：保留解释器缓存、清理 uv 缓存，再只跑
  `py-pure` 的离线构建，比较是否仍能从 `/cnb/share/wheels` 成功解析。

## 9. 相关文件

- 脚本：[python-matrix.sh](../../project/offline-paketo-bk/tests/python/python-matrix.sh)
- 断言：[tests/lib/matrix.sh](../../project/offline-paketo-bk/tests/lib/matrix.sh)（原 `tests/python/lib.sh` 已并入共享脚手架）
- 项目入口：[justfile](../../project/offline-paketo-bk/justfile)
- 依赖供给：[wheelhouse.sh](../../project/offline-paketo-bk/scripts/wheelhouse.sh)
- 夹具说明：[README.md](../../project/offline-paketo-bk/fixtures/README.md)
- 测试说明：[README.md](../../project/offline-paketo-bk/tests/python/README.md)
- 缓存布局：[DES-004-cache-layout.md](../design/base/DES-004-cache-layout.md)
- 验收分层：[DES-014-verification-levels.md](../design/base/DES-014-verification-levels.md)
- 离线断言来源：[pip-install/bin/build](../../buildpacks/paketo/pip-install/bin/build)
- 解释器供给：[cpython/bin/build](../../buildpacks/paketo/cpython/bin/build)
- wheel 挂载：[executor.go](../../script/tools/bksmartpacker_v3/pkg/builder/executors/executor.go)
