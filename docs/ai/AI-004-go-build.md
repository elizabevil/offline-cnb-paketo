# Go 开发规范

> 版本：v1.4
> 适用 Go 版本：1.27.x
> 适用范围：团队所有 Go 项目
> 强制工具：gofmt、go vet、golangci-lint

> 协议解析见 [PRT-002-protocol-spec.md](../design/base/protocol/PRT-002-protocol-spec.md)，包分层见 [AI-006-package-layout.md](AI-006-package-layout.md)。

## 一、常量与字面量
### 1.1 禁止魔法字面量
代码中不得直接出现含义不明的数字或字符串字面量。以下类型必须定义为常量：

类别	示例	必须提取
超时时间	30 * time.Second	✅
重试次数	3	✅
端口号	8080	✅
文件权限	0644	✅
错误消息	"user not found"	✅
缓冲区大小	4096	✅
```go
// 禁止
http.Client{Timeout: 30 * time.Second}
for i := 0; i < 3; i++ { ... }

// 正确
const (
DefaultHTTPTimeout = 30 * time.Second
MaxRetries         = 3
)
http.Client{Timeout: DefaultHTTPTimeout}
for i := 0; i < MaxRetries; i++ { ... }
```
例外：0、1、""、nil 等自解释字面量，以及 iota 序列中首行的 iota + 1 模式。

### 1.2 常量组织
同一领域常量放在独立文件或 const 块中，按用途分组并加注释：

```go
// internal/constants/timeout.go
const (
// DefaultHTTPTimeout 是外部 HTTP 调用的默认超时时间。
DefaultHTTPTimeout = 30 * time.Second
// DBQueryTimeout 是单次数据库查询的超时时间。
DBQueryTimeout = 5 * time.Second
)
```
命名遵循 Go 混合大小写规则：未导出用 maxLength，导出用 MaxLength，禁止 MAX_LENGTH 或 max_length。


### 1.3 环境变量、协议与格式字面量

环境变量名、协议 scheme、外部工具名、包格式必须走常量，禁止散落字符串。

| 类别 | 唯一来源 | 禁止写法 |
|---|---|---|
| 环境变量名 | `internal/spec/protocol/env.go`（cnb）<br>`pkg/env/keys.go`（bksmartpacker） | `os.Getenv("CNB_XXX")`、`os.Getenv("BKS_XXX")` |
| 协议 scheme / transport | `internal/spec/protocol`（如 `FileURLScheme`）或专用常量 | `strings.TrimPrefix(raw, "docker://")` |
| 外部工具名 | 组件常量（如 `OCIToolSkopeo`） | `case "skopeo"` |
| 包格式 | `archive.FormatDeb` 等 | `case "deb"` |
| 归档文件名 | manifest 的 `file` 或 `archivePath` 规则 | `filepath.Base(url)` 直接当文件名 |

规则：

- 新增环境变量先登记 `internal/spec/protocol` 或 `pkg/env/keys.go`，再在业务代码用常量。
- 环境变量名类型使用别名 `type Key = string`，禁止在各功能包重复定义。
- 协议里的**枚举字符串**（`kind`、`apiVersion`、`mode`、`libc`）用**定义类型** +
  常量（`type StageKind string`，`const KindImage StageKind = "image"`）：
  字段只能赋常量，拼错在编译期暴露，`switch` 也按类型分派。
  别名（`type X = string`）只作文档、不提供约束，只用于纯标识符（环境变量名）。
- 环境变量常量按功能分组，不集中成单个大 const 块。
- `CNB_` 只用于 CNB / lifecycle 协议；bksmartpacker 自有变量使用 `BKS_`。
- 协议解析用 `net/url`，不用字符串截断。
- 外部命令名、包格式、镜像 transport 都必须是常量。
- 归档名必须稳定：显式 `file` 优先，其次 URL path，最后确定性回退。
- 类型/格式比较前必须 `Kind.Normalize()`，扩展名由 `Kind.Extension()` 统一维护；
  禁止在调用点写 `case "deb"` 或扩展名映射。

## 二、函数封装与复用
### 2.1 重复逻辑必须封装
同一逻辑在 2 处及以上出现时，必须提取为公共函数或方法。判断标准不是代码行数，而是语义是否相同。

```go
// 封装前：两处都在做相同的参数校验
if name == "" { return errors.New("name required") }
if email == "" { return errors.New("email required") }

// 封装后
func requireNonEmpty(field, value string) error {
if value == "" {
return fmt.Errorf("%s required", field)
}
return nil
}
```
### 2.2 函数边界原则
函数的长度没有硬性上限，但出现以下信号时必须拆分：

函数内出现两个以上逻辑层级（如“校验 + 转换 + 持久化 + 通知”）

函数需要超过 5 个参数（考虑用配置结构体替代）

函数内重复出现相同的错误处理或上下文传递模式

解决方案是调整函数边界，而不是数行数。

反向的要求：**不做无意义的封装**。函数体只有一条 `return 别的函数(...)`、参数原样
转发、名字也没有新增含义时，直接调用被转发的函数。

```go
// ✗ 纯转发：调用方还得跳过来看它到底做什么
func markerPath(bundleDir string, platform manifest.Platform, r manifest.AssetRef) string {
	return protocol.SyncPath(bundleDir, string(platform), r.String())
}

// ✓ 直接调
jsonx.Read(protocol.SyncPath(bundleDir, string(platform), r.String()), &m)

// ✗ 纯转发
func (f *Manifest) FindByID(id string) (*Asset, error) { return f.Find(id) }
```

区分：

| 该封装 | 不该封装 |
|---|---|
| 攒了默认值、参数、错误包装（`errs.Wrap`）| 只是 `return x.Y(...)` |
| 被多处调用且名字表达意图（`r.Unpinned()`）| 只有 1–2 处调用、名字和被调的几乎一样 |
| 领域对象的访问器（`m.ArchivePath()` 适配 `protocol.ArchivePath` 的多个参数）| 组装参数也只是一一对应转发 |

### 2.3 错误处理封装
错误处理不允许散落重复的 if err != nil { log; return } 模式。统一使用封装：

```go
// 禁止在各处重复
if err != nil {
log.Printf("failed to fetch user: %v", err)
return nil, err
}

// 封装为内部工具
func wrapErr(op string, err error) error {
if err == nil { return nil }
return fmt.Errorf("%s: %w", op, err)
}
```
错误字符串规范：小写开头、无结尾标点。专名或缩写遵循其本身写法。

```go
errors.New("user not found")   // 正确
errors.New("User not found.")  // 错误
```
### 2.4 结构体校验

校验逻辑定义在类型上，不把结构体字段拆成参数列表：

```go
func (p BuildPlan) Validate() error
func (s *ModuleBuildStep) Validate() error
func (g *ModuleBuildGroup) Validate() error
```

禁止：

```go
func validateModule(label, src, module, appCode string) error
```

不同传输结构体各自维护 `Validate` 是允许的，因为字段集合不同。

### 2.5 路径拼接一律用 `filepath.Join`

禁止手拼分隔符：`dir + "/" + name`、`fmt.Sprintf("%s/%s", dir, name)` 都不允许。

```go
// ✗ 手拼：漏掉清理（重复斜杠、末尾斜杠），也绕开了 OS 分隔符
out = append(out, a.Dir()+"/"+a.expand(e, arch))

// ✓ 标准库
out = append(out, filepath.Join(a.Dir(), a.expand(e, arch)))
```

适用范围：

| 场景 | 用什么 |
|---|---|
| 文件系统路径（读文件、拼落盘位置、错误信息里的相对路径） | `filepath.Join` |
| 面向用户展示的"路径感"文本 | 先 `filepath.Join` 再拼进句子 |
| URL / 包名（purl、`linux/amd64`） | 本来就固定 `/`，不用 `filepath` |
| 提取扩展名、取目录名 | `filepath.Ext` / `filepath.Dir` / `filepath.Base` |

同理：不要手写标准库已有的能力（`filepath.Clean`、`strings.Cut`、`slices.*`），
先在标准库里找。

### 2.6 先找仓库里已封装的助手

写新代码前先看这几个包，别重复造：

| 需求 | 用 | 别写 |
|---|---|---|
| 文件大小 / 是否存在 | `fsutil.Size` / `fsutil.Exists` / `fsutil.DirExists` | `os.Stat` + 判空 |
| 删除（忽略不存在） | `fsutil.RemoveIfExists` | `os.Remove` + `errors.Is(err, os.ErrNotExist)` |
| sha256（含大小） | `fsutil.SHA256Size` / `fsutil.SHA256` | `sha256` + `io.Copy` |
| 复制（保留可执行位） | `fsutil.Copy` / `fsutil.CopyExec` | 手写 `io.Copy` + `Chmod` |
| 读写 JSON 文件 | `jsonx.Read` / `jsonx.Write` / `jsonx.WriteIndent` | `os.ReadFile` + `json.Unmarshal` |
| 错误类型 | `errs.Invalid` / `errs.Missing` / `errs.NotFound` / `errs.Wrap` | `fmt.Errorf` 拼句子 |
| 首个非空字符串 | `strutil.FirstNonEmpty` | `if a != "" { … }` 链 |
| 通配匹配 | `strutil.Match` | 手写 rune 比较 |
| 时间戳 | `timefmt.Now` / `timefmt.String` | `time.Now().UTC().Truncate(...)` |

判断标准：**同一段"显而易见"的代码出现第二遍**，就该它进助手包；只出现一次时
就地写，不为了对称提前抽象。

## 三、接口与外部调用封装
### 3.1 接口定义位置
接口定义在使用方（consumer），而非实现方（producer）。实现方通常返回具体类型。

```go
// 错误：在实现包中定义接口
package userstore
type UserStore interface { Get(id string) (User, error) }

// 正确：在使用方定义所需的最小接口
package service
type userGetter interface { Get(id string) (User, error) }

type UserService struct {
store userGetter
}
```
禁止为了 mock 而在实现方定义接口。测试应使用真实实现的公开 API，或在使用方定义 fake。

### 3.2 外部调用必须封装
所有对外部服务（HTTP API、数据库、消息队列、缓存）的调用，必须封装在独立的 client 层，业务逻辑不得直接发起外部调用。

```go
// internal/client/payment.go
type PaymentClient struct {
httpClient *http.Client
baseURL    string
}

func (c *PaymentClient) Charge(ctx context.Context, req ChargeRequest) (*ChargeResponse, error) {
// 构造请求、设置超时、解析响应、错误映射全部在此处理
}
```
业务层只依赖 PaymentClient 的接口（在使用方定义），不感知 HTTP 细节。

### 3.3 接口合理性编译期检查
对导出类型实现的接口，加编译期断言：

```go
var _ io.Reader = (*MyReader)(nil)
var _ http.Handler = (*MyHandler)(nil)
```
### 3.4 日志器

日志器是进程级依赖，不进入配置结构或业务参数：

```text
入口初始化 slog.Default
业务代码使用 log.Info / log.Warn / log.Error
测试替换默认 logger
```

禁止：

```go
type Config struct { Log *slog.Logger }
func Run(..., logger *slog.Logger)
```

日志构造函数（如 `NewLogger`）只保留在日志包，用于入口初始化或测试替换。

## 四、命名规范
### 4.1 缩写词保持大小写一致
缩写	正确	错误
URL	BaseURL / urlPath	BaseUrl
ID	userID / appID	userId
HTTP	ServeHTTP	ServeHttp
API	APIClient	ApiClient
此规则适用于人工编写的代码，protobuf 生成代码除外。

### 4.2 包名
包名应简短、小写、无下划线。禁止使用 util、common、misc、types、api 等无意义名称。包名应能与其导出标识符组合出有意义的表达：chubby.State 优于 chubby.ChubbyState。

解析结果的类型名必须表达**领域**，不要叫 `File`——`Parse(data []byte) (*File, error)` 里返回的是解析后的配置，不是文件，容易歧义。用领域名：`pipeline.Config`、`manifest.Manifest`、`manifest.Lock`、`buildconfig.Config`、`buildvars.Config`。

`File` 只留给真正的文件句柄（`*os.File`）或明确的文件名词段（如 `Source.ArchiveFile`）；同理避免 `LockFile`/`XxxFile` 这种把"文档类型"和"文件名"混在一起的命名。

### 4.3 注释只写事实

注释描述**代码做什么**；"为什么没做别的"属于提交信息或设计文档。

```go
// ✗ 把设计取舍、自我辩解写进注释
// cacheDir 返回层缓存目录。
// 缓存挂在哪（/cache、/layers/cache……）是**平台**决定的事，
// cnb 不在这里替它约定。

// ✓ 只写行为
// cacheDir 返回平台注入的缓存目录（CNB_CACHE_DIR）；未注入时为空，
// 此时 lifecycle 不复用 cache = true 的层。
```

判断标准：**删掉这句话，读者看代码会不会误解？** 不会就删。

不要写进注释的几类：

| 类型 | 去处 |
|---|---|
| "我们选择 X 而不是 Y，因为……" | 提交信息 / 设计文档 |
| "这里不处理 Z" | 代码本身已能看出；真要强调就写清"Z 由谁负责" |
| "历史上曾经……" | `docs/archive/` 或提交信息 |
| 复述函数名与签名 | 直接删 |

注释里的"约定 / 边界 / 为什么这么定"只在该事实**无法从代码读出**时保留
（例如 `DefaultMaxBytes` 为什么需要上限），且一句话说完就停。

## 五、错误处理规范
### 5.1 错误流程缩进
正常路径保持最小缩进，错误处理优先返回：

```go
// 禁止
if err == nil {
// 大量正常逻辑
} else {
return err
}

// 正确
if err != nil {
return err
}
// 正常逻辑
```
### 5.2 禁止丢弃错误
_ = someFunc() 仅在明确安全时允许，且必须加注释说明原因：

```go
// 正确：Close 的错误在此场景下无关紧要
_ = resp.Body.Close()
```
## 六、并发与 Context
### 6.1 清理必须继承 task context

容器、临时目录等清理动作要接收调用方 `ctx`：

```go
func (e *Executor) remove(ctx context.Context, name string) {
    cleanupCtx, cancel := context.WithTimeout(
        context.WithoutCancel(ctx),
        cleanupTimeout,
    )
    defer cancel()
    _ = e.cli.Remove(cleanupCtx, name)
}
```

`WithoutCancel` 保留上下文值、去掉取消信号，再加独立超时；
清理不会因父 context 已取消而跳过。

### 6.2 Context 必须传递
所有可能阻塞的调用（外部 API、数据库、time.Sleep 替代品）必须接受 context.Context 作为第一个参数，并在调用链中透传。

### 6.3 Goroutine 必须可终止
禁止启动无法取消的 goroutine。启动 goroutine 时必须明确其退出条件，通常通过 ctx.Done() 监听：

```go
go func() {
for {
select {
case <-ctx.Done():
return
case msg := <-ch:
handle(msg)
}
}
}()
```
## 七、Go 1.27 专项规范
### 7.1 废弃 API 与已移除的 GODEBUG
禁止使用 io/ioutil 包。该包自 Go 1.16 起整体废弃，所有功能已迁移至 io 和 os。代码评审时见到 ioutil. 前缀直接打回。常见替换：

废弃	替换
ioutil.ReadAll	io.ReadAll
ioutil.ReadFile	os.ReadFile
ioutil.WriteFile	os.WriteFile
ioutil.TempFile	os.CreateTemp
ioutil.NopCloser	io.NopCloser
禁止设置以下已移除的 GODEBUG 开关：tlsunsafeekm、tlsrsakex、tls3des、tls10server、x509keypairleaf、gotypesalias。这些开关在 Go 1.27 中已被永久移除，设置它们不会生效，且使用旧值（如 gotypesalias=0）会导致构建失败。

crypto/tls.Config.Rand 字段已废弃，确定性测试应改用 testing/cryptotest.SetGlobalRandom。

### 7.2 encoding/json 行为变更（高风险）
Go 1.27 的 encoding/json v1 API 底层已由 v2 实现支撑。虽然接口兼容，但行为并非完全一致，且编译和 go vet 都不会报错。

v2 默认行为差异（当直接使用 encoding/json/v2 时）：

拒绝非法 UTF-8

拒绝 JSON 对象中的重复键

nil 切片序列化为 []，nil map 序列化为 {}

字段名匹配大小写敏感

omitempty 重新定义为省略“空 JSON 值”（null、""、[]、{}）

序列化 time.Duration 时报错（需显式配置选项）

如果团队代码使用 encoding/json/v2 的 json:",inline" 结构体标签，在 Go 1.27 下会被静默忽略，字段将作为嵌套对象输出。规范要求：使用 v2 API 时，inline 标签必须改为 embed。

如果仅使用 v1 API，需在测试中覆盖 JSON 输出的序列化结构，防止底层实现变更导致合同破坏。GOEXPERIMENT=nojsonv2 可临时回退，但官方已声明该开关预计在后续版本移除，不得作为长期依赖。

encoding/json/jsontext 中 Token 的 Float()、Int()、Uint() 方法在 v2 中返回值增加了 error，调用方必须处理。

### 7.3 Go 1.27 新特性利用
go fix 新增 modernizer：atomictypes、embedlit、slicesbackward、unsafefuncs。规范要求：升级 Go 版本后，对改动模块执行 go fix ./...，自动清理可被现代 API 替代的旧写法。

[//]: # ()
go mod tidy 行为变化：Go 1.27 起，go mod tidy 会自动将 go.mod 中多个 require 块合并为标准的两块结构（direct 与 indirect）。不得手动维护分散的 require 块，统一交由 go mod tidy 格式化。

泛型方法可用：Go 1.27 支持泛型方法（generic methods），可在类型上定义类型参数方法，减少为每种整数类型重复定义方法的需求。

函数类型推断扩展：泛型函数可在复合字面量、类型转换、channel 发送中省略显式类型参数。

## 八、提交前检查清单
每笔 MR 合并前必须通过：

□ gofmt -l . 无输出
□ go vet ./... 通过
□ golangci-lint run 通过
□ 新增字面量已提取为常量
□ 环境变量已登记 pkg/env 或 internal/spec/protocol，并使用 Key 别名
□ 结构体校验使用 Validate 方法
□ 日志器未放入配置结构或函数参数
□ 未解析 docker/podman 人类输出
□ 挂载参数已结构化，未做字符串 target 扫描
□ 重复逻辑已封装或说明无需封装的理由
□ 外部调用均在 client 层
□ 接口定义在使用方
□ 并发代码有明确退出机制
□ 无 io/ioutil 引用
□ 未设置已移除的 GODEBUG 开关
□ 若使用 jsontext，已处理新增的 error 返回值
□ 若使用 encoding/json/v2，结构体标签无 inline（应为 embed）
□ 升级 Go 版本后执行过 go fix ./...
□ go.mod 中 require 块由 go mod tidy 维护，无手动分散块
参考：Go Code Review Comments、Effective Go、Go 1.27 Release Notes、Go 1.27 Blog。本规范未覆盖的细节以上述来源为准。

## 九、约束的自动化验证

规范由门禁强制执行，不依赖人工记忆：linter 类规则走 `just lint`
（golangci-lint，CI 另有 action），grep/结构类规则走 `just check`，两者合起来是 `just ci`。

| 规则 | 工具 / 检查 | 阈值或范围 |
|---|---|---|
| 1.1 禁止魔法字面量 | `goconst`（min-occurrences=3，忽略测试） | 重复 3 次以上必须常量化 |
| 1.3 环境变量字面量 | `just check` grep `os.Getenv("` | 仅允许 `internal/spec/protocol`、`pkg/env` |
| 1.3 协议/格式字面量 | 人工评审 + `goconst` | scheme/tool/format 必须常量化 |
| 2.1 重复逻辑 | `dupl`（threshold=150） | 超过 150 token 的重复块 |
| 2.2 函数边界 | `funlen`（80 行 / 50 语句）、`gocognit`（45）、`cyclop`（22） | 超限需拆分或 `//nolint` 说明 |
| 2.4 结构体校验 | 人工评审 | 校验必须是类型方法 |
| 3.1 接口定义位置 | 人工评审 | — |
| 3.3 接口编译期断言 | 人工评审 | — |
| 3.4 日志器 | 人工评审 | Config/Options 不得携带 logger |
| 4.1 缩写词大小写 | `revive`（var-naming） | — |
| 4.2 包名 | `just check`：禁止 util/common/misc/types/api/utils 目录 | 硬失败 |
| 5.1 错误流程缩进 | `revive` / `gocritic` | — |
| 5.2 禁止丢弃错误 | `errcheck` | 仅排除 fmt 输出 |
| 7.1 禁止 io/ioutil | `just check` grep | 硬失败 |
| 7.1 已移除的 GODEBUG | `just check` grep（tlsunsafeekm 等 6 个） | 硬失败 |
| 团队约定：错误信息为英文 | `just check` grep 中文错误 | 硬失败 |
| 协议单一解析器 | `just check` grep `toml.Unmarshal` | 仅允许 `internal/spec/` |
| 平台私有协议不进通用包 | `just check` grep `BKS_` / `app_desc` / `cnb-image-layers` | 硬失败 |

复杂度阈值是当前基线，只降不升。超阈值函数必须用
`//nolint:<linter> // TODO(protocol-layers): 原因` 标注，
`nolintlint` 要求必须带原因，避免变成永久豁免。

当前待拆分清单：**无**（`just lint` 全绿，没有超阈值的 nolint 豁免）。
新增豁免时在这里登记，拆分完成后连同 `//nolint` 一起删除。

## 十、实战反模式（来自本仓库的真实返工）

以下每一条都是重构中真实出现、被 review 打回的问题。写代码时就按这里自查。

### 10.1 列举型判断写成 switch

```go
// ✗ 同一份知识可能出现在两处，且立刻漂移
switch argv[0] {
case "docker", "podman", "buildah":
    return argv[1] == "build" || argv[1] == "buildx"
}

// ✓ 数据表 + 一个判定函数
var containerBuildCommands = map[string][]string{
    "docker": {BuildScript, "buildx"},
    "podman": {BuildScript},
}
```

判断标准：**"哪些 X 会被当作 Y" 是数据，不是控制流**。加一个 X 应该是加一行表项，
而不是在 N 个 switch 里各加一个 case。

### 10.2 删除函数时留下孤立注释

删除函数体后，函数上方的文档注释仍留在原处，形成"注释指向空气"。

- 删除时用编辑器/gopls 的 remove-unused（连注释一起删）
- 或删完 grep 被删符号名——注释里通常还带着它
- `just check` 不覆盖此类问题，靠 review

### 10.3 同类检查各写一个函数

```go
// ✗ 7 个函数，形状完全相同，只是取的字段不同
func checkAPIDeclared(bp *buildpack, _ *Ruleset) []string { … }
func checkIDDeclared(…)      // 同样 5 行
…

// ✓ 组合子 + 规则表里声明
{"api-declared", scopeAll, LevelError, "missing api",
    requireField(func(b *Buildpack) string { return b.API })},
```

判断标准：**同形状 ≥2 次就必须抽组合子**（对应 2.1），但抽出来的是"参数化的检查"，
不是"把所有检查塞进一个 kind 字符串分派器"。

### 10.4 把"配置化"做成"逻辑进配置"

```go
// ✗ 规则写成 TOML 的 kind 字符串，代码里 map[string]func 分派
//   看代码看不出每条检查做什么，改一条检查要三步跳转
{"kind": "field", "param": "api"}

// ✓ 逻辑是显式函数（可 grep、可跳转），配置只承载会变的策略
//   配置文件里只有 level / enabled / message / providers
{"api-declared", …, checkAPIDeclared}
```

**边界**：逻辑的枚举属于代码，频繁变化的策略参数（级别、开关、文案、名单）属于配置。

### 10.5 基础能力在多个包里重复实现

```go
// ✗ 每个包各写一份
func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// ✓ 收敛到 fsutil.Exists / DirExists
```

同类需要收敛的：文件复制、哈希、大小、属主、路径存在性。
**但不要机械替换**：`os.Stat(...) != nil` 有的是"读失败要报错"，有的是"不存在则回退"，
语义不同，替换会丢错误上下文。

### 10.6 谓词命名不表达返回值语义

| ✗ | ✓ |
|---|---|
| `writesSBOM(paths ...string) bool` | `hasSBOMMarker(dir string) bool` |
| `checkField(c, rule)` 返回原因字符串 | `requireAPIDeclared(bp) []string` |

布尔返回值的函数用 `Is/Has/Can/Should` 开头；返回"未通过原因"的函数用 `check/require/validate` 开头。

### 10.7 命令参数散落为局部变量

```go
// ✗
var initDir, initPlatform, initDistro string
initCmd.Flags().StringVar(&initDir, "dir", "", …)
RunE: func(…) { dir := initDir; … }

// ✓
type profileInitOptions struct{ dir, platform, distro string }
var opts profileInitOptions
initCmd.Flags().StringVar(&opts.dir, "dir", "", …)
```

### 10.8 命令路径在文档里过期

CLI 分层调整后（`cnb profile validate` → `cnb pipeline profile validate`），
文档仍在写旧路径。**改命令层级时必须全局 grep 文档与脚本。**

自查方式：把文档里出现的每条命令跑一遍 `--help`，能执行才算通过。

### 10.9 为工具方便给统一结构加类型分派

```toml
# ✗ stage 出现两种形态：image 块 / run 数组 → 执行器要分派
[[spec.stages]]
[spec.stages.image]
dockerfile = "..."

# ✓ stage 永远只有一条命令；检查所需信息放在独立的 checks 段
[[spec.stages]]
run = ["podman", "build", ...]

[[spec.checks.dockerfiles]]
path = "docker/variants/debian/builder.dockerfile"
```

判断标准：**结构的分支数决定理解成本**。为 checker 便利新增一种 stage 形态，
会让"列表顺序即执行、每条一条命令"这条最简规则失效。

### 10.10 语言不一致

同一包内注释/帮助文本中英文混排，对外工具尤其突兀。

- 规则：`internal/cli` 与 `internal/dockerfile` 不得出现中文（`just check` 已加门禁）
- 错误信息必须英文（既有规则）
- 文档可以中文，代码不行

### 10.11 解析人类可读输出

```go
// ✗ 依赖 docker/podman 的 "Loaded image:" 文案
loadedImageName(output string)
```

调用方本来就知道目标引用：

```text
fake runner → 已知 tag
run image  → CNB_RUN_IMAGE
输出镜像   → step.OutputImage()
```

正确接口：

```go
LoadAs(ctx, archive, reference)
```

禁止解析 stdout、枚举全部镜像、加载前后做差。

### 10.12 字符串扫描协议参数

```go
// ✗ target=/cache-extra 会误命中 target=/cache
strings.Contains(mount, "target="+target)
```

挂载参数应在 config 边界解析为：

```go
[]container.Mount{Type, Source, Target, ReadOnly}
```

执行器只做结构化精确匹配。

### 10.13 多分支判定写成重复求值的 if

```go
// ✗ 同一表达式求值两次；分支一多就退化成 if 链
if Kind(src.Kind).Normalize() == KindLocal || Kind(src.Kind).Normalize() == KindOCI {
    continue
}
```

规则：

1. **多分支判定优先用 `switch`**——分支互斥时 switch 表达力更强，也便于穷尽检查；
2. **同一表达式只求值一次**：先取值到局部变量，再比较；
3. 归一化（`Normalize()` 这类）尤其要取值一次——它可能有开销，且重复求值让
   读者以为两边可能不同。

```go
// ✓ 取值一次 + switch
switch Kind(src.Kind).Normalize() {
case KindLocal, KindOCI:
    continue
}
```

```go
// ✓ 需要的是布尔语义时，取值一次再比较
kind := Kind(src.Kind).Normalize()
if kind == KindLocal || kind == KindOCI {
    continue
}
```

## 十一、代码检查清单（提交前）

```bash
just lint        # golangci-lint（含 funlen/cyclop/dupl/goconst/revive）
just check       # gofmt / vet / 协议边界 / 包名 / 中文 / 错误文案
go test ./...    # 单测
```

人工自查：

1. 新增的"列举"是否写成表？
2. 同形状的逻辑是否 ≥2 处？
3. 删除的函数是否留下注释或引用？
4. 新增配置项是"策略"还是"逻辑"？
5. 重复的基础能力是否已在 `fsutil` 等公共包？
6. 命令/参数变更是否同步了文档？
7. 多分支判定是否用了 `switch`？同一表达式是否只求值一次？
8. 注释是否只描述行为？设计取舍、自我辩解、历史沿革是否已挪到提交信息或设计文档？
9. 拼接路径是否用了 `filepath.Join`（没有手拼 `"/"`）？
10. 文件/JSON/错误的处理是否用了 `fsutil` / `jsonx` / `errs`（没有重复造）？
11. 新增的函数是不是纯转发（只有一条 `return 别的函数(...)`）？是就删掉。

## 十二、提交与变更边界

### 12.1 Refactor 必须按功能拆分

评审、review、重构产生的改动，禁止压成一个提交。

一个提交只覆盖一个功能域：

```text
refactor(container): ...
refactor(buildpack): ...
refactor(project): ...
refactor(config): ...
refactor(materials): ...
fix(lint): ...
```

规则：

- 不把“容器接口调整 + buildpack 常量 + config schema”混在一个提交
- 公共常量的去重跟随其所属功能域提交
- 跨功能域共享的调整单独提交
- 纯格式化、lint 修复单独提交
- 目的是出现脏态时能按功能回滚或 cherry-pick，降低合并冲突

### 12.2 常量去重

新增常量前先检查已有定义。

优先复用：

- `internal/fsutil`：文件/目录权限
- `internal/spec/protocol`：协议字面量（配置键名、占位符、镜像引用/归档路径、bundle 布局、环境变量名、URL scheme）
- `internal/plan`：通用超时
- `internal/materials`：bundle 目录名

禁止：

```go
const dirMode = 0o755
const fileMode = 0o644
const execMode = 0o755
```

而应：

```go
const (
    dirMode  = fsutil.DirMode
    fileMode = fsutil.FileMode
    execMode = fsutil.ExecMode
)
```

同一个语义的常量只允许一个来源。
