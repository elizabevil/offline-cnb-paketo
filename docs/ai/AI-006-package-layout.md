# 包分层与合并原则

> TOML 字段命名约束见 [DES-013-protocol-layers.md](../design/base/DES-013-protocol-layers.md)。

适用于 `script/tools/cnb/internal`。目的是避免包越拆越碎、职责模糊。

## 一、三层结构

| 层 | 包 | 允许依赖 |
|---|---|---|
| 协议 | `spec/*`（protocol、manifest、pipeline、buildconfig、buildvars、buildpack、lifecycle、platform、imagefmt、checksrules） | 仅标准库、`errs`、`spec/protocol` |
| 基础设施 | `errs` `fsutil` `strutil` `timefmt` `tomledit` `user` `version` `workspace` `render` | 仅标准库与同层 |
| 领域模型 | `materials` `check`（含 `check/project`、`check/buildvars`）`dockerfile` | 基础设施 + 同层 |
| 执行 | `lifecycle` `plan`（含 `plan/exec`）`archive` `container` `sbom` | 以上全部 |
| 入口 | `cmd/cnb` | 任意 internal |

依赖方向只能自上而下：入口 → 执行 → 领域 → 基础设施 → 协议。
**协议包不得依赖任何业务包**；业务包只能消费协议包的结构体，禁止二次解析。
协议包开发规范见 [PRT-002-protocol-spec.md](../design/base/protocol/PRT-002-protocol-spec.md)。

## 二、什么时候该新建包

同时满足两条才建：

1. 有独立、能用一句话说清的职责（例如「物料清单的解析与校验」）；
2. 至少有两个以上消费方，或该职责本身有内部状态/多条流程。

只有单个消费方、又只是几行辅助函数 → 放回消费方所在包。

**目录嵌套**：子包只被父包使用、或语义上属于父包时，用嵌套目录
（`check/project`、`check/buildvars`、`plan/exec`）；被多个上层包消费的基础设施
（`container`、`archive`）或按角色分组的协议层（`spec/*`）保持扁平。判据是
import 关系，不是目录树美观。

## 三、什么时候该合并

| 信号 | 处理 |
|---|---|
| 包内只有一个文件且 < 100 行 | 并入职责相同的包 |
| 文件 < 80 行、内容只是辅助函数 | 并入同包主文件 |
| 两包共用同一批常量/路径规则 | 常量归到领域包，另一包 import |
| 两包读写同一份磁盘状态 | 合并（例：`bundle` + `materials`） |
| 两包都是"检查/校验" | 合并（例：`bpcheck`+`dockerfile`+`doctor`+`buildmeta` → `checks`） |
| 两包都是"归档读写" | 合并（例：`apparchive` + `archive`） |

合并时先处理重名符号（按域加前缀，如 `BuildpackReport` / `DockerfileReport`），再删旧目录。

## 四、拆分粒度

- 文件按**职责**拆，不按行数硬切。一个文件应能用一个短语概括（`validate.go`、`args.go`）。
- 一个包里同类文件控制在 5~8 个以内；超过说明可以再分层。
- 禁止出现 `util.go` / `common.go` / `misc.go` 这类无意义文件名；辅助函数放回它被使用的地方。

## 五、命名约定

| 场景 | 约定 | 例子 |
|---|---|---|
| 有副作用（写文件/写标准输出） | `Write*` | `(*Manifest).WriteList` |
| 纯计算返回数据 | 名词或 `Get*` | `plan.Summary` |
| 判断 | `Is*` / `Has*` | `Platform.IsLinux` |
| 构造 | `New*` | `log.NewLogger` |
| 协议枚举 | 自定义类型 + 常量 | `manifest.Kind`、`pipeline.StageKind`、`materials.Action` |

## 六、协议常量归属

协议的解析器归属见 [协议分层](../design/base/DES-013-protocol-layers.md)：每个协议只有一个解析器，统一放在 `internal/spec/*`。

- 清单相关（平台、解包方式、段落名、默认文件名）→ `lock`
- 计划相关（阶段类型、占位符）→ `pipeline`，协议字面量 → `protocol`
- 同步动作 → `materials`
- Dockerfile/元数据检查 → `checks`

同一概念只允许一处定义；外部格式（OCI、docker-archive、builder metadata）的 JSON 键名例外，见 `docs/design/protocol/PRT-001-lifecycle-contract.md` 与 `internal/repack` 注释。

## 七、提交前自检

- [ ] 新包满足「独立职责 + 至少两个消费方」
- [ ] 没有 < 80 行的纯辅助文件游离在外
- [ ] 没有反向依赖（领域包 import 执行包）
- [ ] 常量只有一个来源
- [ ] `just check`（fmt / vet / lint / test / tags）全绿

## 八、当前快照

```
archive buildconfig? buildpack? check/ (check.go, project/, buildvars/)
cli container dockerfile errs fsutil lifecycle log materials/ (materials.go-level
files, transport/, unpack/) plan/ (plan.go, exec/) sbom spec strutil timefmt user
version workspace
```

带 `?` 的 `buildconfig`/`buildpack` 是业务侧的校验入口，协议实现在
`spec/buildconfig`、`spec/buildpack`、`spec/buildvars`。包总数以 `ls internal` 为准
（不再在此维护数量，避免再出现"文档里的包早就没了"）。

历史合并记录见 git log；协议层的当前状态以
[DES-013-protocol-layers.md](../design/base/DES-013-protocol-layers.md) 为准。


## 九、bksmartpacker_v3 包布局

`script/tools/bksmartpacker_v3` 是独立 module，包名同样按职责命名：

```text
cmd/bksmartpacker   入口
pkg/cli             参数解析
pkg/cmd             构建/检查编排
pkg/appdesc         app_desc 读取、过滤、logo 探测
pkg/model           协议 schema 与构建参数
pkg/plan            构建计划、分组、校验
pkg/builder         计划准备
pkg/builder/executors  容器执行与打包
pkg/container       容器协议：平台、fake runner、mount、CLI
pkg/smartpkg        s-mart 包结构
pkg/source          源码归档
pkg/archive         tar/tar.gz 归档
pkg/fsutil          文件复制
pkg/env             环境变量名、dotenv 合并、platform env
pkg/log             进程级日志
```

约束：

- 禁止 `pkg/types`、`pkg/utils`：协议模型放 `pkg/model`，文件操作放 `pkg/fsutil`，归档放 `pkg/archive`。
- 环境变量常量统一 `pkg/env/keys.go`，按功能分组，类型为 `env.Key`。
- 日志使用 `pkg/log`，不把 `*slog.Logger` 放进 Config/Options。
- 校验逻辑定义在结构体上，如 `BuildPlan.Validate`、`ModuleBuildGroup.Validate`。
- 协议字段名、process 路径、fake runner 命名放 `pkg/model` / `pkg/container`，不散落在 `pkg/plan` / executor。
