# order.toml

> 状态：**当前实现**。
> 文件：`project/<name>/docker/common/order.toml`。

## 是什么

buildpack 的**检测顺序**声明。

## 字段

```toml
[[order]]
group = [{ id = "paketo-buildpacks/go", version = "2.11.2" }]
```

- `group`：一组 buildpack（组内顺序执行）
- `id`：buildpack id
- `version`：buildpack 版本

## 功能范围

- 决定 detect 时语言 / Procfile 的先后顺序
- procfile 的版本随 `assets.toml` 由 `cnb generate buildpack-order` 同步

不负责：

- 组件实现
- 构建命令
