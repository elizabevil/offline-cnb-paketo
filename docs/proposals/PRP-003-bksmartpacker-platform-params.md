# bksmartpacker 平台参数拆分

> 状态：**提案**，未实施。不保留旧 `BKS_PLATFORM` 兼容。

## 三个架构概念

先区分清楚，否则参数一定打架：

```text
镜像架构    image 的 os/arch，构建时由 buildx --platform 决定，运行时按它选层
应用架构    编译产物的目标架构（Go 的 GOARCH；Python/Node 的 wheel/二进制架构）
运行架构    实际执行容器的 CPU，由宿主机 + qemu + --platform 决定
```

## cnb 与架构的关系

```text
cnb 不判断架构，只把 --platform 透传给 podman/docker
选哪个架构的镜像由运行时决定
构建镜像时用 --platform 指定目标（buildx 需要）
```

所以 cnb 侧不再引入 `BKS_BUILD_PLATFORM`。

## 参数

### cnb（建镜像）

```bash
cnb pipeline run project/<p>/pipeline.toml --platform linux/arm64
```

```text
作用：构建哪个架构的镜像
生命周期：一次性，产物进 registry
```

### bksmartpacker（打包）

```text
--platform <os/arch>        可选；手动指定镜像架构
                            单架构镜像也允许传
                            与镜像架构不一致时由运行时层报错
--saas-artifact-field k=v   v2 可选；覆盖 artifact.json 字段
```

```text
v1：--platform 生效；--saas-artifact-field 忽略并输出 warning
    不修改 artifact.json
v2：--saas-artifact-field 生效，未提供的字段自动生成
```

## 关于架构校验

```text
--inspect 只解析 s-mart 结构（.Version / app_desc / artifact / 层）
应用层本身不携带可靠的架构信息
因此不在 inspect 中做架构判断
```

## artifact-field 白名单

```text
允许覆盖的 artifact.json 字段固定为若干已知键
不在白名单里的键直接报错，避免拼写错误悄悄写进产物
```

## 应用架构与镜像架构

```text
Go：可以交叉编译。amd64 镜像里 GOARCH=arm64 产出 arm64 二进制，
    此时“镜像架构 != 应用架构”，artifact.json 记录应用架构

Python/Node：依赖架构相关的 wheel / 原生模块，
    应用架构必须与运行/构建架构一致，不能交叉编译
```

因此“应用架构”参数只对 Go 这类可交叉编译的语言有意义；Phase 1 不引入单独的应用架构参数。

## 生命周期

```text
建镜像   cnb pipeline --platform → 镜像
打包     bksmartpacker [--platform] [--saas-artifact-field ...]
校验     bksmartpacker --inspect（只看 s-mart 应用层，不区分架构）
```

## 影响范围

```text
pkg/container/env.go     删除 EnvPlatform
pkg/cli/options.go       --platform 保留为可选；新增 --saas-artifact-field
pkg/plan/artifact.go     v2 字段覆盖；v1 忽略
pkg/smartpkg/inspect.go  不变：只检查包结构，不看架构
justfile / scripts       BKS_PLATFORM → 建镜像用 CNBX_PLATFORM；打包不传
docs                     参数说明与 v1/v2 差异
```

## 非目标

```text
Go 交叉编译（GOARCH）后续单独立项讨论
Python/Node 架构约束不在本期
```
