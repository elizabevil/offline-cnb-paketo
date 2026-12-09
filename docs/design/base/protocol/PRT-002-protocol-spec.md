# 协议包开发规范（spec/*）

> 状态：**当前实现**。

适用：`script/tools/cnb/internal/spec/**`。
配套：[协议分层设计](../DES-013-protocol-layers.md)、[包分层](../../../ai/AI-006-package-layout.md)、[Go 规范](../../../ai/AI-004-go-build.md)。

## 一、职责边界

spec 包**只做三件事**：解析、编码、校验。不做以下任何事：

| 禁止 | 原因 |
|---|---|
| 读文件 / 写文件 | I/O 由业务包负责，spec 只接受 `[]byte` |
| 读环境变量 | 环境属于 `spec/platform`，且必须 `getenv` 注入 |
| 打日志 / 打印 | 解析只返回结构体与错误，不打印 |
| 执行命令、访问网络 | 同上 |
| 依赖业务包（materials/lifecycle/pipeline…） | 依赖方向只能业务 → spec |

允许依赖：标准库、`internal/errs`、`internal/spec/protocol`（协议字面量）。

## 二、统一 API 形状

```go
// 解析：输入字节，输出结构体或错误
func Parse(data []byte) (*Thing, error)

// 编码：仅用于需要回写的协议（order、profile 模板）
func (t *Thing) Encode() ([]byte, error)

// 校验：返回全部问题，不短路
func (t *Thing) Validate() []error
```

规则：

- 解析函数统一命名 `Parse`，前缀区分协议：`ParseOrder`、`ParseBuildpack`
- **没有告警通道**：解析结果只有结构体与错误。未知字段怎么处理取决于
  struct 是否完整建模文件（§三）：完整建模的严格解码报错，部分建模的忽略
- 校验返回切片，一次报告所有问题；不要 `return errors.New(...)` 单条

## 三、未知字段怎么处理

**能完整建模的协议一律严格解码**（`pipeline.toml` 是范例）：未知字段（顶层或
嵌套）直接报错，错误里带键路径与行号：

```go
func Parse(data []byte) (*Thing, error) {
	var t Thing
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return nil, unknownKeyError(err) // 把 StrictMissingError 整理成一行一个键
	}
	return &t, nil
}
```

**只建模消费子集的协议保持宽松解码**（`assets.toml`、`assets.lock.toml`、
`build-vars.toml`、`variables.toml`、`buildpack.toml`、`order.toml`、lint 规则）：
struct 只包含 cnb 用到的字段，其余字段属于上游/扩展，忽略即可——上游新增合法
字段不应该让我们解析失败。

判断标准：**struct 是否完整描述文件**。完整 → 严格；部分 → 宽松。

**没有告警通道。** 历史上解析器返回 `[]Warning`，但所有调用方都丢弃它；
与其留一条没人消费的通道，不如让"配置键写错"在完整建模的协议上直接失败、
在部分建模的协议上明确不检查。

## 四、单一解析器

**同一协议只允许一处 `Parse`。** 其他包消费结构体，禁止再解析文本。

静态检查（`just check` 已包含两条）：

```bash
# 1) TOML 解析只允许出现在 spec 包（迁移期白名单：lock、profile）
grep -rn 'toml.Unmarshal' --include='*.go' script/tools/cnb/internal \
  | grep -v 'internal/spec/' | grep -v 'internal/profile/'
# 2) 通用包不得出现平台私有协议
grep -rn 'BKS_\|app_desc\|cnb-image-layers' --include='*.go' script/tools/cnb/internal
```

白名单是迁移期的临时状态：阶段 2（spec/manifest）完成后移除 `lock`，
阶段 4（spec/profile）完成后移除 `profile`，最终只保留 `internal/spec/`。

历史教训：`order.toml` 曾在 `lifecycle/order.go`（toml）与 `checks/buildpack.go`（正则）
各解析一次，改字段时两边不同步。

## 五、类型与命名

| 场景 | 约定 | 例子 |
|---|---|---|
| 文件根结构 | 协议名 | `Order`、`Buildpack`、`Config`、`Manifest` |
| 段落 | 段落名 | `Info`（`[buildpack]`）、`Metadata` |
| 枚举 | 自定义类型 + 常量 | `Mode`、`Kind`、`Layout` |
| 可选字段 | 零值即缺省，`omitempty` | `Version string` |

- 字段名与协议键名对应，**只导出需要消费的字段**
- 新增字段时同步更新注释与测试；若 struct 因此变为完整建模，把解析改成严格解码
- 不在 spec 里做“业务解释”（如“这个版本号是否支持当前平台”属于业务校验）

## 六、测试要求

每个 spec 包必须有：

| 用例 | 内容 |
|---|---|
| 正常解析 | 代表性的真实文件（可来自 `test/contract/spec/`） |
| 未知字段 | 完整建模的协议断言 `error` 含键路径（顶层 + 嵌套）；部分建模的协议不断言 |
| 结构非法 | 断言 `error` 非空 |
| 编码往返 | `Parse → Encode → Parse` 结构一致（仅对有 Encode 的协议） |
| 过滤/选择 | 若协议提供 `Filter` / `Select` 类方法，需覆盖命中与不命中 |

约定：

- 测试数据用内联常量（小文件）或 `testdata/`（>50 行）
- 表驱动优先，失败信息带上输入片段
- 不 mock 文件系统：spec 不接触 I/O，无需 mock

## 七、新增一个协议的步骤

1. 在 `docs/design/base/DES-013-protocol-layers.md` 登记：协议、来源规范、读方、写方
2. 新建 `internal/spec/<name>/`，写 `Parse` / `Encode` / `Validate`
3. 按 §三 决定严格/宽松解码，并补对应测试
4. 把业务包里的解析代码改为消费该包，删除旧实现
5. 跑 `just check`（含单一解析器静态检查）

## 八、检查清单

- [ ] spec 包没有 `os` / `net` / `os/exec` 导入
- [ ] 没有读环境变量
- [ ] `Parse` 返回 `([]byte) (T, error)`
- [ ] 未知字段（顶层与嵌套）直接报错
- [ ] 该协议没有第二处解析器
- [ ] 有未知字段、非法结构、往返三类测试
