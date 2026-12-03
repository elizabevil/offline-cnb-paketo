# Python wheel 与 uv 缓存方案

> 状态：**基础路径已实施**；§17 目标形态已实施主体（扁平布局、单一入口、清单校验）；§16 为外部对照记录。
> 目标：把 Python 依赖缓存纳入 `BKS_CACHE_HOST_DIR`，用 uv 统一安装与缓存，不再维护第二套 pip 缓存。
> target 键的职责边界见 [cache-target-contract.md](cache-target-contract.md)。

## 1. 结论

```text
Python SDK         uv python install
Python 依赖        uv pip install
uv 缓存            targets/<target>/python/uv，由 uv 自己管理
本地 wheel         targets/<target>/pymirror/local-<hash>/
pip               只保留 ensurepip，作为运行期兼容
```

不引入：

```text
python/http-v2/
python/wheels/
pymirror/shared/
```

## 2. 目录

```text
$BKS_CACHE_HOST_DIR/
└── targets/
    └── linux-amd64-gnu/
        ├── python/
        │   ├── install/
        │   │   └── 3.11.10/
        │   └── uv/                         # uv 自己管理
        └── pymirror/
            └── local-<hash>/
                ├── <wheel>.whl           # 平铺，不按 tag 分类
                ├── <sdist>.tar.gz
                ├── .layout               # 布局标识
                └── .manifest             # 文件名:大小
```

说明：

```text
target       = linux-<arch>-<libc>
local-<hash> = 一组本地分发文件的内容 hash
```

`local-<hash>` 自包含，删除即删除整组依赖：

- 平铺存放：wheel 与源码包同层，uv 按 wheel tag 自行筛选候选
- 同名文件按文件名去重，不同路径的同名文件直接报错

## 3. local hash

按内容寻址：

```text
hash = sha256(
  sorted(
    file_name + ":" + sha256(file)
  )
)[:12]
```

示例：

```text
local-8c1d2e3f4a5b/
```

特点：

```text
同一组 wheel → 同一个 hash
换目录 → 仍复用
内容变化 → 新 hash
不同项目 → 不混淆
```

不使用绝对路径或目录结构参与 hash：同一批文件换个摆放方式仍命中同一条目，
CI 工作目录变化也不会导致永远不命中。

## 4. BKS_WHEELS_DIR

显式输入，不强制项目目录结构：

```bash
BKS_WHEELS_DIR=/path/to/wheels just package /path/to/app
```

支持结构化：

```text
wheels/
├── common/
│   ├── pure/
│   └── abi3/
├── cp311/
└── cp312/
```

也支持扁平：

```text
wheels/
├── foo-1.0-py3-none-any.whl
├── bar-1.0-cp311-cp311-manylinux_x86_64.whl
└── baz-1.0-cp311-abi3-manylinux_x86_64.whl
```

扁平模式按文件名分类：

```text
py3-none-any / py2.py3-none-any → common/pure
*-abi3-*                        → common/abi3
cp311-cp311                     → cp311
cp312-cp312                     → cp312
```

分类失败时保留在 `local-<hash>/flat/`，由 uv 按 tag 过滤，并输出 warning。

## 5. PIP_FIND_LINKS

当前构建只选一个 Python ABI，因此固定三条：

```text
<root>/common/pure
<root>/common/abi3
<root>/cp311
```

其中 `root`：

```text
/layers/cache/targets/<target>/pymirror/local-<hash>
```

不遍历所有 cpXXX：

```text
不会随支持的 Python 版本数量线性增长
```

如果某个工具只接受单路径，在 workspace 做文件级聚合：

```text
/cnb/work/wheels/
├── foo.whl -> .../common/pure/foo.whl
├── bar.whl -> .../cp311/bar.whl
```

不把聚合目录写入 cache，也不使用目录级 symlink。

## 6. uv 缓存

```text
UV_CACHE_DIR=/layers/cache/targets/<target>/python/uv
```

由 uv 管理：

```text
HTTP 下载缓存
索引元数据
sdist 构建产物
wheel 缓存
解析结果
```

本项目：

```text
只创建目录并挂载
不解析内部结构
不复制 pip 的 http-v2 / wheels
```

uv 自身有锁和原子写，不需要外层文件锁。

## 7. 与 pip 的关系

安装阶段：

```text
uv venv
uv pip install
```

不再使用 pip 安装依赖。

运行期：

```text
python -m ensurepip
```

保留原因：

```text
部分应用运行期 import pip
旧脚本直接调用 pip
```

如果确认目标应用不需要，可在后续版本移除。

## 8. 与私有索引的关系

```text
UV_INDEX_URL       私有索引，生产推荐
PIP_FIND_LINKS     本地 wheel / 离线
UV_CACHE_DIR       已解析包缓存
```

三者不互相替代：

```text
索引 / wheel 提供候选
uv 负责解析和安装
uv cache 负责复用
```

## 9. 缓存边界

```text
pymirror/local-<hash>   输入候选，可删除
python/install          解释器，按版本
python/uv               uv 缓存，由 uv 管理
```

不进入：

```text
最终 layer
最终镜像
```

最终镜像只包含：

```text
Python 解释器
venv 中实际安装的依赖闭包
ensurepip 带来的 pip / setuptools
```

不会包含 `pymirror` 中未被 requirements 选中的 wheel。

## 9.1 实施状态

已完成：

```text
BKS_WHEELS_DIR 输入
内容 hash + local-<hash>
common/pure、common/abi3、cp311 分类
BKS_PY_WHEELS_ROOT 注入
pip-install 计算 python tag 并组装 find-links
源码包（.tar.gz / .zip）纳入 hash 与 staging，统一落 flat/
pip-install 在缺 setuptools/wheel 时提示源码包无法离线构建
```

## 10. 实施顺序

```text
1. 增加 BKS_WHEELS_DIR 输入和 hash 计算
2. 同步 wheel 到 pymirror/local-<hash>/{common,cpXXX}
3. buildpack 计算 python tag，组装 PIP_FIND_LINKS
4. 更新 cache-layout / private-python-deps 文档
5. SOPS 私有 wheel 回归
6. CMDB Go 回归，确认无额外 PIP_FIND_LINKS
7. 评估是否移除 ensurepip
```

## 11. 验收

```text
SOPS:
  BKS_WHEELS_DIR 指向 pkgs
  just package 成功
  日志 find-links 指向 local-<hash>/cp311
  最终镜像不包含未使用 wheel

CMDB:
  无 BKS_WHEELS_DIR
  不注入 PIP_FIND_LINKS

重复构建:
  相同 wheel 集合命中同一 local-<hash>
  uv cache 命中

版本隔离:
  cp311 二进制不进入 cp312 目录
  amd64 / arm64 目录不混用
```

## 12. 非目标

- 不维护 pip 的 `http-v2` / `wheels`
- 不把 uv cache 解析成自定义结构
- 不做跨项目 wheel 去重
- 不自动扫描应用目录

## 13. 外部实践对照

### uv 官方 storage

uv cache 是**可丢弃缓存**，由 `UV_CACHE_DIR` 指定，内部结构不承诺稳定：

```text
https://docs.astral.sh/uv/reference/storage/
```

官方明确：

```text
cache 目录最好与 venv 在同一文件系统
cache 由 uv 自己管理，可用 uv cache prune / clean
```

当前 `BKS_CACHE_HOST_DIR` 是独立 bind mount，`/layers` 与
`/layers/cache` 可能位于不同文件系统，实测 uv 会退化为 copy：

```text
Failed to hardlink files; falling back to full copy
```

因此需要显式选择：

```text
UV_LINK_MODE=copy
```

或调整挂载，让 cache 与 venv 同文件系统。第一版建议显式 copy，
避免依赖运行时自动回退。

### Paketo pip-install

官方 buildpack 使用：

```text
BP_PIP_FIND_LINKS
BP_PIP_DEST_PATH
BP_PIP_REQUIREMENT
```

其中 `BP_PIP_FIND_LINKS` 是标准的本地 wheel 目录入口，支持多个路径。
我们的 `pip-install` 目前只读 `PIP_FIND_LINKS`，可增加：

```text
BP_PIP_FIND_LINKS 优先
PIP_FIND_LINKS 兼容
```

这样和 Paketo 生态保持一致。

参考：

```text
https://pkg.go.dev/github.com/paketo-buildpacks/pip-install@v0.7.38
```

### pip 的 http-v2 / wheels

pip cache 目录包含：

```text
http-v2    HTTP 响应缓存
wheels     从 sdist 构建的 wheel
```

这属于 pip 实现细节；当前安装器是 uv，不复制、不解析，避免两套缓存。

## 14. 可纳入当前方案的优化

```text
1. UV_LINK_MODE=copy
   解决 cache 与 venv 跨文件系统时 hardlink 失败告警

2. BP_PIP_FIND_LINKS 兼容
   与 Paketo pip-install 配置习惯保持一致

3. uv cache 维护文档
   uv cache dir / uv cache prune / uv cache clean

4. 不解析 uv cache 内部
   只提供 UV_CACHE_DIR
```

不纳入：

```text
pip http-v2 复制
pip wheels 复制
自定义 uv cache 结构
```

## 15. 结论补充

```text
uv 缓存目录：保留 targets/<target>/python/uv
uv 链接模式：显式 copy，避免 hardlink 告警
find-links：BP_PIP_FIND_LINKS + PIP_FIND_LINKS
维护：uv cache prune 由使用方执行
```

## 16. 二轮外部对照（待评审）

> 二轮检索覆盖 uv 官方缓存语义、CNB 官方缓存策略、Paketo `pip-install`。
> 结论：**结构不变**；补三处细节，另有三条决策需要写下来。

### 16.1 对照

| 来源 | 关键事实 | 与本方案的关系 |
|---|---|---|
| CNB 缓存策略 | cache-only 层（`cache=true, build=false, launch=false`）专门用于存放下载物，官方举例即 pip wheels | 宿主 cache 与之等价，但不随 cache image 迁移；属刻意取舍，需记录 |
| CNB cache image | `--cache-image` 让缓存层跨机器复用 | 不采用：cache 是宿主态，跨机器由物料 + 镜像承担 |
| Paketo `pip-install` | `BP_PIP_FIND_LINKS` 支持多目录与 `file://`；`BP_PIP_DEST_PATH` 默认 `./vendor` 走离线；`PIP_*` 前缀透传 pip 配置 | 我们只读 `PIP_FIND_LINKS` 单值，多目录与 `file://` 未验证 |
| uv 缓存文档 | find-links 被视为**不可变索引**：按文件名缓存，同名文件换内容不刷新 | `pymirror/local-<hash>` 内容寻址，安全；`app/pkgs` 扁平兜底有陈旧风险 |
| uv 缓存文档 | cache 与 venv 同文件系统才能 hardlink，否则退化 copy | `UV_LINK_MODE=copy` 是兜底；根因是 `/layers` 与 `/layers/cache` 跨挂载 |
| uv 缓存文档 | 禁止直接修改 cache 目录；`uv cache` 命令有 5 分钟锁超时 | 仓库无代码触碰 `targets/*/python/uv`，符合要求 |
| uv 缓存文档 | CI 建议 `uv cache prune --ci`，只保留源码构建的 wheel | 我们的 cache 是长期宿主态，prune 由使用方执行 |

### 16.2 已确认的三处缺口

```text
1 正确性  app/pkgs 扁平目录与「find-links 不可变」假设冲突
          原地替换同名 wheel 不生效，排查成本高

2 兼容性  find-links 只支持单值，file:// 未验证，多目录靠空格拼接
          与 Paketo 的 BP_PIP_FIND_LINKS 用法不一致

3 定位    copy 是跨文件系统下的兜底，不是默认值
          需要写清「cache 与 /layers 同盘时可回 hardlink」
```

### 16.3 候选（待评审，未实施）

> 若允许放弃历史兼容，直接看 §17「目标形态」；本节 A–D 是保留兼容时的保守路径。

| 候选 | 动作 | 风险 | 影响面 |
|---|---|---|---|
| A | `BP_PIP_FIND_LINKS` 优先，`PIP_FIND_LINKS` 兼容，支持多目录与 `file://` | 低 | buildpack 脚本、变量登记、2 篇文档 |
| B | `UV_LINK_MODE` 默认 `copy` 且允许覆盖 | 低 | buildpack 脚本、变量登记、1 篇文档 |
| C | `app/pkgs` 去扁平化（hash 目录或强制 `--refresh`） | 中 | 需先定语义，单独提案 |
| D | 决策记录：不用 cache image、不引入索引服务、不碰 uv cache 内部 | 无 | 本文与 design 补充 |

### 16.4 不吸收

```text
本地索引服务（devpi / proxpi / bandersnatch）：离线环境不应再依赖常驻服务
pip http-v2 / wheels 复制：安装器是 uv，复用不了
uv cache 内部布局（cp311 目录）：官方不承诺稳定
cache image：缓存按宿主态设计，跨机器由物料 + 镜像承担
```

### 16.5 来源

```text
https://docs.astral.sh/uv/concepts/cache/
https://buildpacks.io/docs/for-buildpack-authors/concepts/caching-strategies/
https://buildpacks.io/docs/for-app-developers/how-to/build-inputs/use-cache-image/
https://github.com/paketo-buildpacks/pip-install
```

## 17. 目标形态（已实施）

> 前提：允许放弃历史兼容，按最优收敛。
> 本节取代 §16.3 的候选；§16 仍作为外部依据保留。
> 扁平布局、单一入口、清单校验均已落地；缓存清理由使用方负责，见 [cache-layout.md](../design/base/cache-layout.md) 第 9 节。

### 17.1 判据

```text
单一入口：一种输入、一种布局、一处定义
内容寻址：hash 只依赖内容，不依赖目录结构
零隐式回退：没有「A 没设就看 B」的分支
原子写入：并发与中断不留半成品
职责单一：布局归平台，buildpack 只负责安装
可验证：manifest 可校验，日志可核对
```

### 17.2 现状问题（依据）

| 位置 | 事实 | 问题 |
|---|---|---|
| `wheels/contentHash` | hash 输入为 `相对路径:sha256(文件)` | 同一批 wheel 换布局即换 hash，缓存不命中 |
| `wheels/classify` | 按 tag 分到 `common/pure`、`common/abi3`、`cpXXX`、`flat` | 布局知识在 Go 与 shell 两处各写一遍 |
| `wheels/copyWheels` | 逐文件 `os.Create` 写入 | 非原子，中断或并发留下「看起来有效」的半成品目录 |
| 全局 | 输入有 4 个：`PIP_FIND_LINKS`、`app/pkgs`、`BKS_PY_WHEELS_ROOT`、`BKS_WHEELS_DIR` | 四个入口、两种 hash 语义、隐式回退，排查要先猜走了哪条 |

分类在安装期没有收益：uv 本身按 wheel tag 过滤候选，`cp311` 的 wheel 放进同一目录也不会被 `cp312` 选中。

### 17.3 目标形态

```text
宿主输入   BKS_WHEELS_DIR                       唯一入口
            ↓  Go：内容 hash → 原子写入
缓存布局   targets/<target>/pymirror/local-<hash>/
             ├── <wheel>.whl                    扁平，不分类
             └── manifest.toml                  name + sha256 + size
            ↓  注入
构建变量   BP_PIP_FIND_LINKS=<该目录容器路径>     唯一变量
            ↓
pip-install 只做安装，不再感知 pymirror 布局
```

### 17.4 五项改动

```text
1 hash 只算内容
  sha256(sorted(文件名:sha256(内容)))，去掉相对路径
  同一批 wheel 换源目录布局仍命中同一 local-<hash>

2 布局扁平化
  删除 classify()；wheel 平铺在 local-<hash>/ 下
  uv 按 tag 选轮子，不需要目录分类

3 manifest 与原子写入
  先写 pymirror/.tmp-<hash>-<pid>，再 rename 到最终目录
  目录已存在且 manifest 校验通过则跳过
  并发、中断都不产生半成品

4 buildpack 只读一个变量
  删除 PIP_FIND_LINKS、app/pkgs 自动探测、BKS_PY_WHEELS_ROOT 三段回退
  只保留 BP_PIP_FIND_LINKS（空格分隔多目录）

5 link-mode 按设备判定
  同一设备号 → hardlink，跨设备 → copy
  UV_LINK_MODE 仅作显式覆盖，不再是必需配置
```

```bash
# 判定逻辑（buildpack 内）
[ "$(stat -c %d "${cache}")" = "$(stat -c %d "${layer}")" ] \
  && export UV_LINK_MODE=hardlink || export UV_LINK_MODE=copy
```

不兼容以**显式报错**呈现，不做静默忽略：

```text
检测到 PIP_FIND_LINKS 非空，或应用根目录存在 pkgs/
  → 报错退出，提示改用 BP_PIP_FIND_LINKS 或 BKS_WHEELS_DIR
```

### 17.5 删除清单

```text
变量       PIP_FIND_LINKS（含 alias）、BKS_PY_WHEELS_ROOT
行为       app/pkgs 自动探测
布局       local-<hash>/{common,cpXXX,flat}
代码       classify()、FlatDir、分类相关单测
```

### 17.6 取舍

```text
扁平化     换命中率与单一定义；代价是人肉浏览不如分类直观
不做索引   静态 simple/ 索引要维护 HTML 与 hash，find-links 已够用
不做 vendor 不把 wheel 放进应用源码（Paketo 的 ./vendor 风格），仓库会膨胀
不做 cache image  缓存按宿主态设计，跨项目共享是主要价值
不打包 wheel   产物是 builder 镜像与 s-mart；wheel 是构建输入，
              装进 s-mart 后不再需要单独交付
```

### 17.7 影响面

| 文件 | 改动 |
|---|---|
| `script/tools/bksmartpacker_v3/pkg/wheels/stage.go` | hash 去路径、扁平、manifest、原子写入 |
| `script/tools/bksmartpacker_v3/pkg/wheels/stage_test.go` | 布局与 hash 断言 |
| `script/tools/bksmartpacker_v3/pkg/builder/executors/executor.go` | 注入 `BP_PIP_FIND_LINKS` |
| `script/tools/bksmartpacker_v3/pkg/env/keys.go` | 去掉 `PyWheelsRoot`，新增 `PipFindLinks` |
| `buildpacks/paketo/pip-install/bin/build` | 单变量、link-mode 判定、显式报错 |
| `buildpacks/paketo/variables.toml` | 登记 `BP_PIP_FIND_LINKS`、`UV_LINK_MODE`；移除 `PIP_FIND_LINKS` |
| `project/build-vars.toml` | 同步变量表 |
| `docs/design/base/env-vars.md` | 变量表同步 |
| `docs/design/components/buildpack-components.md` | 变量表同步 |
| `docs/guides/troubleshooting/private-python-deps.md` | 用法改为 `BKS_WHEELS_DIR` / `BP_PIP_FIND_LINKS` |
| `docs/proposals/cache-target-contract.md` | `pymirror` 布局描述同步 |

### 17.8 实施顺序

```text
1 feat(python): wheel 缓存收敛为单一内容寻址入口
  平台侧与 buildpack 必须同批切换，中间态不可用
2 docs: 变量表与迁移说明
```

### 17.9 迁移

```text
手工设 PIP_FIND_LINKS     → 改用 BP_PIP_FIND_LINKS 或 BKS_WHEELS_DIR
依赖 app/pkgs             → 改用 BKS_WHEELS_DIR
旧缓存目录                 → 一次性清理 targets/*/pymirror/local-*
```

### 17.10 待确认

```text
1 扁平化是否接受
2 link-mode 自动判定是否采用（替代永远 copy）
3 --no-build：已否决。源码包按 sdist 支持；缺 setuptools/wheel 时由 pip-install 提示
4 wheel 是否纳入 assets.toml（建议留后续提案）
```

### 17.11 验收

```text
同内容不同源目录布局 → 同一 local-<hash>
并发两次 stage → 无半成品目录，manifest 校验通过
UV_NO_INDEX=1 且缺轮子 → 明确报错，不退化在线构建
日志 find-links 指向扁平 local-<hash>
just check、script/ci.sh --offline、e2e 通过
```
