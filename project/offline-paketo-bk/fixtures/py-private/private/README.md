# 私库包固化产物

`cw_cornerstone-0.6.39-py3-none-any.whl` 是**本地造的假私库包**：
PyPI 上不存在同名包，用它验证「私库依赖只能通过本地 wheel 目录提供」这条路径。

| 项 | 值 |
|---|---|
| 包名 | `cw-cornerstone` |
| 版本 | `0.6.39` |
| 内容 | 仅 `__version__` 常量，无实际功能 |
| 用途 | `fixtures/py-private/app/requirements.txt` 声明了它；构建时只能从本地 wheel 目录解析 |

生成内容固定（时间戳、文件顺序均固定），可直接入库复用，无需每次测试重新生成。
