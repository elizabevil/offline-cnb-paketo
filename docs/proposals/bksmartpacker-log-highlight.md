# bksmartpacker 日志关键字高亮

> 状态：**提案**，未实施。

## 背景

当前日志是 slog 文本输出，关键节点（阶段、成功/失败）混在普通行里，不方便扫读。

## 目标

- 默认开启
- 只做**关键字高亮**，不改日志结构
- 基本不影响性能

## 方案

### 1. 默认行为

```text
TTY        → 文本 + 关键字高亮（默认开启）
非 TTY     → 纯文本，无 ANSI
NO_COLOR=1 → 关闭高亮
```

不引入 `BKS_LOG_FORMAT`，保持现有 slog 文本格式。

### 2. 高亮关键字

| 关键字 | 颜色 |
|---|---|
| 阶段标记 `[1/6]` ~ `[6/6]` | cyan |
| 阶段名 `runtime` / `run-image` / `build` / `export` / `package` / `verify` | cyan |
| `✓` | green |
| `✗` / `level=ERROR` | red |
| `level=WARN` | yellow |

### 3. 实现

在 `pkg/log` 的 handler 外包一层 `ReplaceAttr`/行渲染：

```text
渲染完一行后，对固定关键字做一次前缀/替换着色
```

只处理固定集合，不做正则全文扫描。

### 4. 性能

```text
每行最多 O(关键字数) 次比较
不额外分配整行副本（可复用 buffer）
非 TTY 直接跳过
```

### 5. 阶段节点

补充阶段日志，统一前缀：

```text
[1/6] runtime
[2/6] run-image
[3/6] build
[4/6] export
[5/6] package
[6/6] verify
```

## 验收

```text
终端可见阶段前缀与 ✓/✗ 颜色
重定向到文件无 ANSI
NO_COLOR=1 无颜色
日志格式与字段不变
```
