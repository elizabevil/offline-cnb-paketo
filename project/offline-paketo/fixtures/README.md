# 通用 CNB 项目夹具

被 e2e（`test/e2e/`）与 `just test-case` 消费；每个夹具都要能构建出镜像、
启动并在 8080 提供 HTTP 200。

| 夹具 | 依赖声明 | 覆盖点 |
|---|---|---|
| `go-app/` | go.mod | Go 构建与启动 |
| `node-app/` | package.json | Node 构建与启动 |
| `procfile-app/` | Procfile（指向预编译二进制） | 只用 procfile buildpack，无语言 buildpack |
| `python-app/` | requirements.txt（idna、six） | pip 路径：声明文件 + 简单纯 Python 依赖 |
| `python-no-deps/` | requirements.txt（空，仅注释） | 零依赖：建 venv 但不装任何包 |
| `python-pyproject/` | pyproject.toml（setuptools 后端） | pyproject 路径：PEP 621 + 项目自身构建 |
| `python-poetry/` | pyproject.toml（poetry-core 后端） | 构建隔离 + 非 setuptools 构建后端 |

约定：

- Python 夹具都要有 `Procfile`（`web: python app.py`），否则没有启动进程
- 依赖必须被应用真实 import：装不上则进程起不来，HTTP 断言即失败
- `procfile-app/app` 是编译产物，被该目录 `.gitignore` 排除，
  先跑 `just --justfile project/offline-paketo/fixtures/justfile prebuild`
