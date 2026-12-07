# procfile fixture

被测应用是一个**已编译的静态二进制** `app`（不入库，由 `just fixtures prebuild` 生成），
`Procfile` 只声明进程：`web: ./app`。

本目录内容：

| 文件 | 说明 |
|---|---|
| `server.go` | 源码（最小静态服务，不依赖任何语言 buildpack） |
| `Procfile` | 进程声明 `web: ./app` |
| `app` | 编译产物，被 `.gitignore` 排除 |

生成产物：

```bash
just --justfile project/offline-paketo/fixtures/justfile prebuild
```
