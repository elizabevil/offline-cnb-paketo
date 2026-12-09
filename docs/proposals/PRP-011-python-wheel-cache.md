# Python wheel 与 uv 缓存方案

> 状态：**基础路径已实施**；§17 目标形态已实施主体（扁平布局、单一入口、清单校验）；§16 为外部对照记录。
> 目标：把 Python 依赖缓存纳入 `BKS_CACHE_HOST_DIR`，用 uv 统一安装与缓存，不再维护第二套 pip 缓存。
> target 键的职责边界见 [PRP-005-cache-target-contract.md](PRP-005-cache-target-contract.md)。

## 1. 结论

```text
Python SDK         uv python install
Python 依赖        uv pip install
uv 缓存            targets/<target>/python/uv，由 uv 自己管理
本地 wheel         只读挂载到 /cnb/share/wheels（不进缓存）
pip               只保留 ensurepip，作为运行期兼容
```

不引入：

```text
python/http-v2/
python/wheels/
pymirror/shared/
```

## 2. 缓存归属

```text
包缓存   targets/<target>/python/uv（uv 自管，跨项目共享，负责去重）
解释器   targets/<target>/python/install/<version>
wheel 目录 BKS_WHEELS_DIR 只读挂载到 /cnb/share/wheels，不进缓存
```

早期设计里的 `pymirror/local-<hash>`（整组内容 hash + 清单 + 原子发布）已废弃：
它既不去重也不下载，只是把目录复制一份，跨项目反而重复存储。

## 3. 命中与去重

```text
同一包被多个项目安装 → uv 缓存命中，只下载一次
不同 Python 版本       → wheel 文件名自带 cp311/cp313，uv 按 tag 选
私有索引               → 按索引地址区分，互不干扰
私有包（索引里没有）    → BKS_WHEELS_DIR 提供文件，作为额外 find-links
```

## 4. BKS_WHEELS_DIR

输入只要求「目录里有一堆分发文件」，不要求任何结构：

```bash
BKS_WHEELS_DIR=/path/to/wheels just src=/path/to/app package
```

```text
wheels/
├── flask-3.0.3-py3-none-any.whl
├── numpy-2.1.3-cp311-cp311-manylinux_2_17_x86_64.whl
└── docopt-0.6.2.tar.gz
```

规则：

```text
只收 .whl / .tar.gz / .zip
允许子目录，但子目录结构不参与 hash
同名文件只能出现一份，重复即报错
```

## 5. find-links 来源

用户侧与平台侧分开，都不再拼接分类子目录：

```text
用户     BP_PIP_FIND_LINKS（空格分隔多目录；PIP_FIND_LINKS 为废弃别名，命中会告警）
平台     BKS_PY_WHEELS_ROOT → 只读挂载的 /cnb/share/wheels（扁平目录）
构建后端 解释器 ensurepip/_bundled（setuptools），固定追加在最后
```

平台注入的 wheel 目录是**只读挂载**（`BKS_WHEELS_DIR` → `/cnb/share/wheels`），
不复制、不进缓存；目录里既有 wheel 也有 sdist，uv 按 tag 自行筛选。

不再按 `common/pure`、`common/abi3`、`cpXXX` 拼多条路径：uv 自己按 wheel tag
筛选候选。也不需要把多目录聚合成一个目录。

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

## 9.1 依赖供给的边界（应用依赖不由本项目提供）

本项目的离线范围是**工具链与构建环境**，不含应用依赖：

| 类别 | 谁提供 | 是否进 `bundle/` |
|---|---|---|
| 工具链（go/python/node SDK、buildpack、lifecycle） | 本项目 | ✅ |
| 构建后端（setuptools、poetry-core） | 本项目 | ✅ setuptools 跟随解释器；poetry-core 物料化 |
| 应用依赖（flask、requests…） | **应用方** | ❌ |

见 [DES-007-constraints.md 第零节](../design/base/DES-007-constraints.md#零离线的边界)。

推论：测试夹具的依赖**预置入库**（`project/offline-paketo-bk/fixtures/py-wheels/`，各夹具共用一份），
离线用例只读挂载、全程断网；真实项目则由应用方自备 wheel 目录或在线获取。

## 9.2 实施状态

已完成：

```text
BKS_WHEELS_DIR 输入
内容 hash + local-<hash>（hash 只依赖文件名与内容，内部排序）
扁平布局 + .layout / .manifest
临时目录 + 原子 rename 发布，陈旧临时目录回收
BKS_PY_WHEELS_ROOT 注入为单一目录
源码包（.tar.gz / .zip）纳入 hash 与 staging
构建后端跟随解释器：ensurepip/_bundled 提供 setuptools，bootstrap 目录已删除
兄弟变量：BP_PIP_FIND_LINKS 为正式名，PIP_FIND_LINKS 仅告警兼容
```

## 10. 实施顺序

```text
1. BKS_WHEELS_DIR 输入与内容 hash
2. staging 扁平布局与清单校验
3. 原子 rename 发布
4. buildpack 侧收敛为单一 find-links 入口
5. 源码包支持与构建后端（跟随解释器）
6. 文档同步（cache-layout / 排查指南）
```

已完成；后续改动按第 17 节的取舍判断。

## 11. 验收

```text
SOPS:
  BKS_WHEELS_DIR 指向本地 wheel 目录
  just package 成功
  日志 find-links 指向 /cnb/share/wheels 与解释器 ensurepip/_bundled
  最终镜像不包含未使用 wheel

CMDB:
  无 BKS_WHEELS_DIR
  不注入 find-links

重复构建:
  相同文件集合命中同一 local-<hash>
  目录 mtime 不变（未重写）
  命中 uv cache

版本隔离:
  cp311 与 cp312 的 wheel 不混用（uv 按 tag 拒绝）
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
> 扁平布局、单一入口、清单校验均已落地；缓存清理由使用方负责，见 [DES-004-cache-layout.md](../design/base/DES-004-cache-layout.md) 第 5 节。

### 17.1 判据

```text
单一入口：一种输入、一种布局、一处定义
内容寻址：hash 只依赖内容，不依赖目录结构
零隐式回退：没有「A 没设就看 B」的分支
原子写入：并发与中断不留半成品
职责单一：布局归平台，buildpack 只负责安装
可验证：manifest 可校验，日志可核对
```

### 17.2 改造前的问题（已解决）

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

### 17.5 删除清单（已删除）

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
| `docs/design/base/DES-009-env-vars.md` | 变量表同步 |
| `docs/design/components/DES-018-buildpack-components.md` | 变量表同步 |
| `docs/guides/troubleshooting/GUD-010-private-python-deps.md` | 用法改为 `BKS_WHEELS_DIR` / `BP_PIP_FIND_LINKS` |
| `docs/proposals/PRP-005-cache-target-contract.md` | `pymirror` 布局描述同步 |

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
3 --no-build：已否决。源码包按 sdist 支持；缺 setuptools 时由 pip-install 提示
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
