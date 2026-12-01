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
  └ v2: 对每个 group：buildGroup → exportGroupImage
  └ v1: 对每个 step：buildStep → exportImageLayer
buildSMartPackage / buildSMartPackageV2
```

用例：

| 用例 | 断言 |
|---|---|
| host + layout + v1 | 序列 = `prepareRunImage → (buildStep → exportImageLayer)×N → buildSMartPackage` |
| host + layout + v2 | 序列 = `prepareRunImage → (buildGroup → exportGroupImage)×N → buildSMartPackageV2` |
| managed + pind | `ensureRuntime` 先于 `prepareRunImage`；启动 sidecar 后注入 inner socket |
| run image 只准备一次 | 多个 step/group 时 `prepareRunImage` 只出现一次 |

#### 1.2 分支差异

| 用例 | 断言 |
|---|---|
| layout 导出 | `exportImageLayer/exportGroupImage` 写 `CNB_LAYER_ARCHIVE`，不调 daemon `image save` |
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

### 3. 宿主端到端 smoke（慢，进 CI --full）

```bash
just test-bk-quick        # fixtures/single 打包
bksmartpacker --inspect ...  # 断言结构
```

断言：

```text
s-mart 结构合法（.Version / app_desc / artifact / 层）
--inspect 输出正确
```

挂 `CNB_SKIP_E2E` 或只在 `script/ci.sh --full` 执行。

## 实施顺序

```text
1. 抽象 container 后端 + fake
2. argv golden
3. e2e smoke 进 CI
```

## 待确认

- 是否接受「抽象 container 后端」这个改动（会动 executor 结构）？
- e2e smoke 放 `script/ci.sh --full` 还是单独 `just test-bk-e2e`？
