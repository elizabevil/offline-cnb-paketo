# pipeline.toml

> 状态：**当前实现（cnb/v1）**。v2 规范见
> [PRT-004-pipeline-protocol.md](../base/protocol/PRT-004-pipeline-protocol.md)（已定稿，待实施）。
> 文件：`project/<name>/pipeline.toml`。

## 是什么

一个子项目的流水线声明：`spec.project` + `spec.checks` + `spec.stages`。

## 作用

把「构建哪些镜像、按什么顺序、用什么参数」变成可执行计划。

## 功能范围

- 管镜像构建编排
- 应用打包（s-mart）由 bksmartpacker 负责，不在 stage 里

## 生命周期

```text
声明 → cnb pipeline plan（展开占位符 → argv）→ cnb pipeline run（顺序执行）
```

执行语义与占位符见 [`DES-012-pipeline.md`](../base/DES-012-pipeline.md)。
