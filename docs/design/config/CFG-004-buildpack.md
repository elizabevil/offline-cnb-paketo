# buildpack.toml

> 状态：**当前实现**。
> 文件：`buildpacks/paketo/<id>/buildpack.toml`。

## 是什么

单个 buildpack 的元数据：api、id、version、name、licenses、metadata.dependencies。

## 作用

让 `cnb buildpack layout` / `cnb check` 识别组件与依赖。

## 功能范围

- 只描述组件本身
- 不描述构建顺序

组件契约见 [`components/DES-018-buildpack-components.md`](../components/DES-018-buildpack-components.md)。
目录结构与打包流程见 [CFG-003-buildpack-package.md](CFG-003-buildpack-package.md)。
