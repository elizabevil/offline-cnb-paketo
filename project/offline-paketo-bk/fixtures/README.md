# BK 夹具

被测应用（BK 结构：`app_desc.yaml` + `modules`）。

| 夹具 | 覆盖 |
|---|---|
| `single/` | 单模块 Go 应用 |
| `multi/` | 多模块 Go 应用（web + worker） |
| `py-pure/` | 纯 wheel 依赖 |
| `py-native/` | 平台相关标签的编译型 wheel（cp311 + manylinux） |
| `py-multi/` | 多模块 Python 应用 |
| `py-sdist/` | 源码包依赖 |
| `py-private/` | 私库包（公网没有，随夹具提供） |
| `py-real/` | 上游真实项目（microblog，按钉住的提交现场拉取） |

## 依赖预置

各 Python 夹具的依赖**预置在 `fixtures/<case>/wheels/`**（入库），构建时只读挂载为
`BKS_WHEELS_DIR`，因此离线用例不需要联网取依赖。

例外：`py-real` 是上游真实项目，依赖（54 个）随上游 requirements 变动且体积大，
仍在测试时由 `scripts/wheelhouse.sh` 现场下载到 `.cache/test-wheels/py-real`。

私库包（`py-private`）不在公网索引，同样随夹具提供：
`fixtures/py-private/wheels/cw_cornerstone-0.6.39-py3-none-any.whl`。

## 增删夹具依赖

```bash
# 为某夹具取依赖（会写入夹具的 wheels/ 目录）
bash project/offline-paketo-bk/scripts/wheelhouse.sh \
  project/offline-paketo-bk/fixtures/<case> \
  project/offline-paketo-bk/fixtures/<case>/wheels
```

注意保持依赖精简：预置的是二进制，会直接进仓库体积。
