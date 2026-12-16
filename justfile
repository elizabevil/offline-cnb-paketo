# ─── justfile — 仓库根入口 ──────────────────────────────────────────────────
# 目标：在仓库任意位置 `just` 都能拿到同一套基座能力（修复"必须 cd scripts"的问题）。
#
# 常用：
#   just              列出全部 recipe
#   just doctor       环境自检
#   just list         物料状态
#   just fetch        下载 + 解压全部物料
#   just verify       校验
#   just platform=linux-arm64 fetch   切换目标平台

set dotenv-load := true

import 'script/justfile'
import 'test/justfile'

_default:
    @just --list


# ── offline-paketo-bk 转发 ─────────────────────────────────────────────────
# 参数约定：BK 项目的 recipe 不接位置参数，只用「具名参数 + 环境变量」。
# 具名参数必须写在 `just` 的 recipe 名之前，因此这里把 {{args}} 放在 recipe 名前面转发：
#   just test-bk-runtime component=dind runtime_variant=distroless   ✅
#   BKS_COMPONENT=dind just test-bk-runtime                          ✅
# 注意：*args 转发不保留引号，值里不要带空格。

# 开发期快速打包验证（具名参数与 BK 入口同名）
#   just test-bk-quick app=<应用目录>
[group('测试')]
test-bk-quick *args:
    @just --justfile project/offline-paketo-bk/justfile {{args}} test-quick

# layout / daemon 两种导出模式对比
#   just test-bk-export-modes app=<应用目录> export_mode=<layout|daemon>
[group('测试')]
test-bk-export-modes *args:
    @just --justfile project/offline-paketo-bk/justfile {{args}} test-export-modes

# Python 离线/在线构建矩阵（args 是矩阵脚本自己的夹具名，转发到 recipe 之后）
#   just test-bk-python-matrix [夹具名...]
[group('测试')]
test-bk-python-matrix *args:
    @just --justfile project/offline-paketo-bk/justfile test-python-matrix {{args}}

# 单个 runtime/builder 组合测试
#   具名参数：component runtime_variant variant export_mode app
#   just test-bk-runtime component=<pind|dind> runtime_variant=<debian|distroless>
[group('测试')]
test-bk-runtime *args:
    @just --justfile project/offline-paketo-bk/justfile {{args}} test-runtime
