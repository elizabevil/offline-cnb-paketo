# assets.toml / assets.lock.toml

> 状态：**当前实现**。
> 文件：`project/assets.toml`、`project/assets.lock.toml`。

## assets.toml

- **是什么**：物料声明，回答「要哪些二进制、什么版本、从哪下载、如何解包」。
- **作用**：物料唯一事实来源，版本与 URL 只写在这里。
- **功能范围**：管物料，不管构建流程、不管环境变量。

## assets.lock.toml

- **是什么**：`assets.toml` 的锁定结果，记录每个物料每平台的 `url / size / sha256`。
- **作用**：供应链锚点，可复现、可校验。
- **功能范围**：不手写，由 `cnb materials lock` 生成；入库。

## 生命周期

```text
assets.toml（人写声明）
  → cnb materials lock（下载并回填 url/size/sha256）
  → assets.lock.toml（入库）
  → cnb materials fetch（下载/解包/写 marker）
  → bundle/
```

字段与新增流程见 [`base/materials/`](../base/materials/)。
