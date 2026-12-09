# 上游取证（离线快照）

> 用途：结论所依赖的上游材料在此留底，避免每次重新联网取证。
> 规则：**先下载存档，再据此分析**；引用结论时给出本目录内的文件与行号。

## 目录结构

```
docs/reference/upstream/
├── paketo-buildpacks/       Paketo 官方 buildpack 的 README 与 buildpack.toml
│   ├── cpython/
│   ├── pip-install/
│   ├── go-dist/
│   ├── go-mod/
│   └── node-engine/
├── buildpacks.io/           CNB 官方文档（buildpacks.io/docs）
│   ├── for-buildpack-authors/
│   └── reference/
└── lifecycle/               buildpacks/lifecycle 源码片段（v0.21.29）
```

## 取证来源与时间

| 来源 | 地址 | 取证日期 |
|---|---|---|
| Paketo buildpack | `https://raw.githubusercontent.com/paketo-buildpacks/<bp>/main/<file>` | 2026-12-08 |
| CNB 文档 | `https://buildpacks.io/docs/<path>` | 2026-12-08 |
| lifecycle 源码 | `https://raw.githubusercontent.com/buildpacks/lifecycle/v0.21.29/<file>` | 2026-12-08 |

## 结论速查（证据在本地）

### 一、官方 Paketo 的 buildpack 变量全集

来源：`paketo-buildpacks/*/README.md` 的 Configuration 段。

| 变量 | buildpack | 本地证据 |
|---|---|---|
| `BP_CPYTHON_VERSION` | cpython | `paketo-buildpacks/cpython/README.md` |
| `BP_CPYTHON_RM_SETUPTOOLS` | cpython | 同上 |
| `BP_PIP_REQUIREMENT` | pip-install | `paketo-buildpacks/pip-install/README.md` |
| `BP_PIP_DEST_PATH` | pip-install | 同上 |
| `BP_PIP_FIND_LINKS` | pip-install | 同上 |
| `BP_GO_VERSION` | go-dist | `paketo-buildpacks/go-dist/README.md` |
| `BP_NODE_VERSION` | node-engine | `paketo-buildpacks/node-engine/README.md` |
| `BP_NODE_OPTIMIZE_MEMORY` | node-engine | 同上 |

**官方没有任何"镜像源"变量。** SDK 来源写在 `buildpack.toml` 的
`[[metadata.dependencies]]`（含 `uri` 与 `checksum`），见
`paketo-buildpacks/go-dist/buildpack.toml`。

### 二、lifecycle 只放行白名单环境变量

来源：`lifecycle/env-build-v0.21.29.go`。

```go
var BuildEnvIncludelist = []string{
	"CNB_STACK_ID", "HOSTNAME", "HOME",
	"HTTPS_PROXY", "https_proxy",
	"HTTP_PROXY", "http_proxy",
	"NO_PROXY", "no_proxy",
}
```

`NewBuildEnv` 用它过滤传给 buildpack 的环境变量——这是本项目改用
`/platform/env` 目录传递业务变量的直接原因。

### 三、launcher 的 profile 来源

来源：`lifecycle/launch-shell-v0.21.29.go`、`lifecycle/launch-launcher-unix-v0.21.29.go`。

- layer 的 `profile.d/*.sh` 会被 source
- 应用目录下的 `.profile` 会被 source（`appProfile = ".profile"`）
- **不会** source `/app/.profile.d`（那是 BK 运行时的做法，不是 CNB 标准）

### 四、buildpack.toml 规范

来源：`buildpacks.io/reference/config/buildpack-config.md`。

- `api`（Buildpack API 版本）、`buildpack.id/version/name`
- `order`（composite/meta buildpack）与 `targets`/`stacks` 互斥
- `metadata.dependencies` 声明 SDK 依赖（uri + checksum）

## 复核方法

```bash
# 例如：确认白名单
grep -n -A12 'BuildEnvIncludelist' docs/reference/upstream/lifecycle/env-build-v0.21.29.go

# 例如：确认官方无镜像源变量
grep -rn 'MIRROR\|mirror\|proxy' docs/reference/upstream/paketo-buildpacks/*/README.md
```

## 维护

- 上游更新时**重新下载覆盖**对应文件，并在本文件更新取证日期
- 新增结论必须在此登记证据位置
