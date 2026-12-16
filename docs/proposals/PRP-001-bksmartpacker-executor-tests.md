# bksmartpacker executor 级测试

> 状态：**提案**，未实施。

## 背景

`bksmartpacker_v3` 目前只有单元测试（plan / artifact / source / env / executor 参数拼接），
上游没有 executor 级测试。我们已 fork 并长期维护，需要补上编排流程的测试。

## 目标

补三层测试，覆盖 executor 的真实编排，而不只测参数拼接。

## 方案

### 1. 编排逻辑测试（无真实容器，优先）

把 `ContainerExecutor` 里的 `exec.CommandContext` 抽成可注入的 `runner`（默认仍走
`exec.CommandContext`），测试注入 fake 记录调用序列。

#### 1.1 执行序列（fake runner 记录 name + args）

核心顺序（来自 `execute()`）：

```text
ensureRuntime
prepareRunImage（fake runner import + export archive）
  └ v2: 对每个 group：buildGroupV2 → exportGroupImageV2
  └ v1: 对每个 step：buildStepV1 → exportImageLayerV1
buildSMartPackage / buildSMartPackageV2
```

用例：

| 用例 | 断言 |
|---|---|
| host + layout + v1 | 序列 = `prepareRunImage → (buildStepV1 → exportImageLayerV1)×N → buildSMartPackage` |
| host + layout + v2 | 序列 = `prepareRunImage → (buildGroupV2 → exportGroupImageV2)×N → buildSMartPackageV2` |
| managed + pind | `ensureRuntime` 先于 `prepareRunImage`；启动 sidecar 后注入 inner socket |
| run image 只准备一次 | 多个 step/group 时 `prepareRunImage` 只出现一次 |

#### 1.2 分支差异

| 用例 | 断言 |
|---|---|
| layout 导出 | `exportImageLayerV1/exportGroupImageV2` 写 `CNBX_LAYER_ARCHIVE`，不调 daemon `image save` |
| daemon 导出 | 调 inner `image save`，不写 layer archive |
| managed 有 BuilderUser | socket 被 `chmod 0666`；`loadRunImageIntoInner` 被调用 |

#### 1.3 生命周期

| 用例 | 断言 |
|---|---|
| 失败退出 | `defer stopSidecar` 仍执行，sidecar 被清理 |
| managed 缓存观测 | 进入 managed 前 `snapshotRuntimeCache`，退出时 `reportRuntimeCache` 恰好各一次 |

#### 1.4 抽象接口

```go
type runner interface {
    Run(ctx context.Context, binary string, args ...string) error
}
```

`ContainerExecutor` 持有 `runner` 字段；默认用 `exec.CommandContext`，测试替换为 fake。

收益：不依赖 podman/docker，快速，可进 `just test`。

### 2. argv 契约测试（golden）

对 `podman/docker run` 的最终 argv 做 golden 断言：

```text
--mount 挂载表
-e 环境变量
--network / --user / --userns
--platform
```

补全 layout / daemon / managed 三种形态。

### 3. 子工具级 e2e smoke（慢，可选）

放在工具自己的 justfile：

```text
script/tools/bksmartpacker_v3/justfile

test         # 纯单测，无容器
test-e2e     # 子工具级 smoke
```

fixture 由工具自带：

```text
script/tools/bksmartpacker_v3/tests/fixtures/single/
```

`test-e2e`：

```bash
just --justfile script/tools/bksmartpacker_v3/justfile test-e2e \
  builder=localhost/offline-paketo-bk/builder:amd64-debian
```

- builder 用**参数**指定，优先于环境变量
- 兼容 `BKS_TEST_BUILDER`（参数未给时读取）
- 流程：打包 fixture → `--inspect` → 断言 `.Version` / `app_desc` / `artifact` / 层包

CI：

```text
默认 CI        → 只跑 test（单测）
--full / 本地  → 可选调用 test-e2e
```

## 实施顺序

```text
1. 抽象 container 后端 + fake
2. argv golden
3. 子工具级 test-e2e
```

## 已确认

- 接受「抽象 container 后端」改动
- e2e smoke 放工具自带 `test-e2e`，fixture 工具自带
- builder 用参数指定，兼容 `BKS_TEST_BUILDER`
