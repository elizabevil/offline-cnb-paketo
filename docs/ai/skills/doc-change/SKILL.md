---
name: doc-change
description: 修改/新增/移动文档时的强制流程。触发：任何对 docs/ 或项目使用文档的改动。
---

# doc-change

改动文档前必须遵守本流程。

## 分级确认

```text
A 级（结构/命令/分类/移动文件）→ 先列影响清单，等确认
B 级（死链、状态一致、typo、命名对齐）→ 直接做，提交说明写清
```

## 顺序

```text
列影响清单（对话，不落盘）
  → 确认
  → 落盘到最终目录（design 或 proposals）
  → 实施
```

## 引用前核验

引用某个「权威来源」前，先回源码/事实核验该来源内容正确。

## 执行

1. 遵循 [doc-standard.md](../../doc-standard.md)
2. 一个信息一个权威来源，其余只链接
3. 方案过时即归档（design 或 archive），不长期挂「部分实施」

## 校验

```bash
just check
just doc-check
```

并检查：

```text
相对链接无损坏
状态标记与目录身份一致
无重复维护的内容
