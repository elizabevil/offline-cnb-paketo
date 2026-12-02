# 参数与环境变量管理

> 状态：**当前实现**。

## 问题

```text
BKS_NETWORK 看不出属于谁、作用于哪个容器、在哪个阶段生效
不同工具的参数混用同一前缀
环境变量与 CLI 优先级不统一
```

## 规则

```text
1. CLI 是唯一事实来源；环境变量只作为默认值
2. 优先级：CLI > 环境变量 > 配置文件 > 内置默认
3. 命名：<OWNER>_<SCOPE>_<ATTR>
4. 每个变量在常量定义处注明：作用对象、生效阶段、默认值
5. 文档维护一张全局表，变量不得跨工具复用
```

## 命名

```text
OWNER   BKS = bksmartpacker
        CNB = cnb 工具
SCOPE   CONTAINER = 构建容器 / sidecar
        BUILD     = 镜像构建
        RUNTIME   = pind / dind 运行时
        CACHE     = 缓存
        EXPORT    = 导出方式
```

示例：

```text
BKS_CONTAINER_NETWORK     bksmartpacker 启动的容器网络
BKS_RUNTIME_DRIVER        运行时驱动
BKS_EXPORT_MODE           导出方式
CNB_BUILD_NETWORK         cnb 镜像构建网络
CNB_BUILD_PLATFORM        cnb 构建镜像的目标平台
```

## 网络参数补齐

### bksmartpacker

```text
CLI   --network host|bridge|none
ENV   BKS_CONTAINER_NETWORK
作用  构建容器与 sidecar
默认  不传，使用运行时默认
```

### 范围说明

```text
本期只处理“打包产物”的网络：bksmartpacker 启动的容器
不处理 cnb 构建工具镜像本身的网络
```

## 网络取值

```text
host     容器共享宿主网络，适合直连内网镜像源
bridge   容器走运行时桥接网络（Docker 默认）
none     容器无外部网络，仅 loopback
（不传）  不添加 --network，由运行时决定
```

`default` 不作为字面值，避免与 docker run 的实际取值混淆；
“默认”用“不传参数”表达。

## 变量登记表

| 变量 | 归属 | 作用对象 | 阶段 |
|---|---|---|---|
| `BKS_CONTAINER_NETWORK` | bksmartpacker | 构建容器 / sidecar | 打包 |
| `BKS_RUNTIME_DRIVER` | bksmartpacker | 运行时 | 打包 |
| `BKS_EXPORT_MODE` | bksmartpacker | 镜像导出 | 打包 |
| `CNB_BUILD_PLATFORM` | cnb | 镜像构建 | 建镜像 |

## 影响范围

```text
pkg/container/env.go       BKS_NETWORK → BKS_CONTAINER_NETWORK
pkg/cli/options.go         新增 --network
tests / docs               同步
```

## 遗留歧义

目前 bksmartpacker 还用了 `CNB_RUNTIME_DRIVER`、`CNB_CACHE_DIR`、`CNB_RUNTIME_IMAGE`、
`CNB_SIDECAR_TIMEOUT` 等 `CNB_` 前缀变量，但它们属于 bksmartpacker，不是 CNB 协议。

```text
CNB_ 前缀只保留给 CNB 协议规定变量（CNB_APP_DIR / CNB_LAYERS_DIR / CNB_PLATFORM_API 等）
bksmartpacker 自有变量统一改为 BKS_<SCOPE>_<ATTR>
```

## 兼容

```text
不保留旧变量（BKS_NETWORK、CNB_RUNTIME_DRIVER 等）
出现旧变量不会生效，按新变量配置
```
