# pip-install 层缓存：依赖清单指纹

> 状态：**前置方案（未实施）**。目标是把 `pip-install` 的层从 `cache=false`
> 改回官方语义的 `cache=true`，同时避免"跨应用/跨依赖复用"导致的错装。

## 1. 背景

当前实现（`buildpacks/paketo/pip-install/bin/build`）：

```
site-packages 层：launch=true、build=true、cache=false
```

`cache=false` 是**有意偏离官方**（官方为 `cache=true`）：livecycle 的 cache 层会跨构建
复用，如果直接复用，第二个应用的 venv 会带着上一个应用的 site-packages，
在依赖不同时表现为"错装/漏装"。

代价：每次构建都重新 `uv pip install`（bk_sops 这类 152 包的应用约 20–40 s）。

## 2. 目标

| 目标 | 说明 |
|---|---|
| 依赖未变时复用 venv | 同一应用反复构建（CI 重跑）不再重装 |
| 依赖变化时重建 | 清单变化必须重装 |
| 跨应用安全 | 不同应用即使依赖相同，也不能把"应用自身代码"带错 |
| 可观测 | 命中/重建原因写进日志 |

## 3. 方案：依赖清单指纹

### 3.1 指纹内容

```
sha256(
  "requirements:"  + Σ sha256(每个依赖清单文件的内容)      # BP_PIP_REQUIREMENT，按名字排序
  "python:"        + <解释器完整版本，如 3.11.18>          # 影响 wheel 选择
  "target:"        + <os-arch-libc>
  "pip:"           + <pip wheel 版本>
  "find-links:"    + <排序后的 find-links 目录列表>
  "app-manifest:"  + Σ sha256(pyproject.toml / setup.py / setup.cfg)   # 存在才计入
)
```

`app-manifest` 是**关键项**：requirements 里出现 `.`（本地项目安装）时，venv 里
包含应用自身代码；只比对依赖清单会把旧代码留在 venv 里。计入 `pyproject.toml`/
`setup.py` 后，应用代码变更会改变指纹（若应用以包形式安装）。

### 3.2 落盘位置

```
<layer>/.dep-fingerprint      # 单行 sha256，几十字节
```

- 层改为 `cache=true`（`launch=true` 不变）
- 指纹文件会随 launch 层进产物镜像（几十字节，可接受）；若不想进镜像，
  可放 `<layer>/env/` 之外的隐藏文件并接受其存在

### 3.3 复用逻辑

```text
计算当前指纹 F_now
若 <layer>/.dep-fingerprint 存在 且 内容 == F_now 且 <layer>/venv/bin/python 可执行:
    → 复用 venv，日志：`· 依赖未变，复用层缓存（fingerprint=<前 8 位>）`
否则:
    → 删除 venv、重建并安装，写入新指纹
    → 日志：`· 依赖变化，重建（旧=<前 8 位>/无 → 新=<前 8 位>）`
```

## 4. 风险与对策

| 风险 | 对策 |
|---|---|
| 应用代码变更但依赖清单不变（本地包安装场景） | 指纹含 `app-manifest` |
| 跨应用复用（同依赖、不同 app） | 依赖清单 + app manifest 相同 → venv 内容等价，可复用；否则重建 |
| 解释器 patch 升级（3.11.18 → 3.11.19） | 指纹含完整解释器版本 |
| find-links 变化（新增/移除 wheel 源） | 指纹含排序后的 find-links 列表 |
| 指纹文件被 restore 误用（层被删一半） | 校验 `venv/bin/python` 可执行，否则重建 |
| 缓存目录按 target 共享、不同 app 并发构建 | 同一 app 串行；不同 app 若并发需由平台保证 cache 互斥（当前 bksmartpacker 串行） |

## 5. 实施步骤（3 步）

1. **计算与落盘**：`python-sources.sh` 增加 `dep_fingerprint()`（纯函数，输出 sha256）；
   `pip-install` 在 venv 前计算、命中则跳过安装
2. **层类型切换**：`--types launch,build,cache`；矩阵增加用例：
   - 同应用二次构建 → 日志出现"复用层缓存"
   - 修改 requirements → 日志出现"依赖变化，重建"，且新依赖生效
   - 修改 app 的 `pyproject.toml`（本地包）→ 重建
3. **文档与基线**：`buildpack-components` 的层缓存表、`cache-layout` 的宿主机/容器缓存章节同步

## 6. 验收标准

```
PASS  py-pure 二次构建复用层缓存（fingerprint 命中）
PASS  py-pure 修改 requirements 后重建且新依赖安装成功
PASS  py-poetry 修改 pyproject.toml 后重建
PASS  跨夹具（依赖不同）不误用对方 venv
```

## 7. 相关

- 层缓存语义：[DES-004-cache-layout.md](../design/base/DES-004-cache-layout.md)
- 官方对比：官方 `pip-install` 层为 `cache=true`，它用 `--target` 装到层里；
  我们改用 venv 是为了运行期可执行入口（`pip` / 控制台脚本）
