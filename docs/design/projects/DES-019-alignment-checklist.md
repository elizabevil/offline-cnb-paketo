# offline-paketo 与 offline-paketo-bk 对齐清单

> 状态：**当前实现**。
> 定位：
>
> - `offline-paketo`：上游、通用、runtime 生产者、契约定义者
> - `offline-paketo-bk`：下游、BK 定制、runtime 消费者、契约验证者
>
> 原则：**生产者先通过，消费者后开始**。禁止用未确认的产物测试下游。

## 1. 构建顺序

```text
assets / versions
  ↓
offline-paketo base
  ↓
offline-paketo builder
  ↓
offline-paketo runtime
  ↓
bundle 产物 + 校验和
  ↓
offline-paketo 测试通过
  ↓
offline-paketo-bk builder
  ↓
offline-paketo-bk runtime load
  ↓
offline-paketo-bk 测试
  ↓
s-mart 打包
```

任何一步失败，不进入下一步。

## 2. 契约清单

| # | 检查项 | 负责方 | 当前 | 目标 |
|---|---|---|---|---|
| 1 | 生产者 `pipeline.toml` 的 `[[images.contracts]]` 即 runtime 契约（id + artifact） | offline-paketo | 已有 | 复用 |
| 2 | runtime 产物名由 `[[images.contracts]].artifact` 派生，两侧同名 | offline-paketo | 已有 | 派生规则保证 |
| 3 | runtime 产物带 sha256 | offline-paketo | 已有 | 强制 |
| 4 | BK 按 `[[images.contracts]].artifact` 加载 runtime（`${artifact.<id>}` 传给 `load.sh`） | offline-paketo-bk | 已有 | 保持 |
| 5 | BK 不生产 runtime | offline-paketo-bk | 委托 | 保持 |
| 6 | registry 参数一致 | 双方 | 已有 | 强制 |
| 7 | prep / distroless base 参数一致 | 双方 | 已有 | 强制 |
| 8 | images 组件/变体共享面一致 | 双方 | 不做（DES-005 裁决） | 移除检查 |
| 9 | stage/asset 不要求完全对称 | 双方 | 未明确 | 写入检查规则 |
| 10 | BK 版本参数来自 assets | offline-paketo-bk | 已用 assets | 保持 |

## 3. 生产者门禁

在 `offline-paketo` 完成并通过之前，不测试 BK。

| # | 检查 | 命令/证据 |
|---|---|---|
| P1 | base debian/distroless | `just variant=distroless builder` |
| P2 | builder debian/distroless | `just variant=distroless builder` |
| P3 | runtime pind/dind × debian/distroless | `just component=<pind\|dind> runtime_variant=<debian\|distroless> runtime` |
| P4 | 产物 hash | `sha256sum` 与 bundle 一致 |
| P5 | 生产者镜像测试 | `just images-test` |
| P6 | runtime artifact 校验 | `cnb project runtime check`（待实现） |

生产者门禁全绿后，才允许进入 BK。

## 4. 消费者门禁

| # | 检查 | 命令/证据 |
|---|---|---|
| C1 | 读取生产者契约 | `load.sh` / `cnb image load` 使用 `${artifact.<id>}` 传入的归档路径 |
| C2 | artifact 存在且 hash 匹配 | load.sh 校验 sha256 |
| C3 | BK builder debian/distroless | `just variant=distroless builder` |
| C4 | runtime load | `just test-export-modes`（layout 与 daemon 各跑一次） |
| C5 | 消费者镜像测试 | `just images-test` |
| C6 | SOPS 四模块 | `just src=<app> package` |
| C7 | 包结构 | `--inspect` + `artifact.json` |

## 5. 禁止事项

- 禁止先跑 BK 测试，再回头补 offline 产物
- 禁止 BK 使用上一次留下的 runtime 产物
- 禁止在 BK 中写死 runtime 版本
- 禁止要求两个项目的 stage/asset 完全一致
- 禁止把 BK 专属内容反推到 offline-paketo
- 禁止把 runtime 生产责任放到 BK

## 6. 检查规则调整

`cnb check --scope images` 只检查共享面：

```text
组件集合
变体集合
images schema
default 唯一
registry / prep
runtime artifact 引用
```

不检查：

```text
stage 数量
asset 子集
BK 专属工具
```

新增：

```text
cnb project runtime check
```

校验：

```text
生产者 [[images.contracts]].artifact 指向的归档存在
sha256 匹配
消费者的 artifact 名与生产者一致（靠协议派生命名保证，不做跨项目比较）
```

## 7. 对齐完成标准

- [ ] offline-paketo 全部门禁通过
- [ ] 生产者 `pipeline.toml` 的 `[[images.contracts]]` 被作为唯一 runtime 契约
- [ ] BK 不再硬编码 runtime 版本
- [ ] BK 加载前校验 artifact hash
- [ ] `cnb check --scope images` 只检查共享面
- [ ] 生产者测试先于消费者测试
- [ ] SOPS 包由通过门禁的产物生成

## 8. 当前差距

| 差距 | 影响 | 优先级 |
|---|---|---|
| 跨项目 artifact 不做校验（协议裁决） | 靠 `${artifact.<id>}` 派生命名 + 缺文件暴露 | 低 |
| offline runtime 未进 pipeline | 生产顺序不可保证 | 高 |
| BK 写死 docker/podman 版本 | 与 assets 漂移 | 高 |
| cnb check 过度对称 | 误报/阻碍 BK 差异 | 中 |
| BK 加载前无 hash 校验 | 可能消费损坏产物 | 中 |
