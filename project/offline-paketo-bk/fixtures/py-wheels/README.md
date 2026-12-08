# py-wheels：共享离线依赖池

所有 Python 夹具共用的 wheel/sdist 目录，构建时以只读方式挂载为 `/cnb/share/wheels`。

**增减依赖前请先读这份覆盖矩阵**——池子里每个包都对应一条测试覆盖点，
删包必须同时确认没有覆盖点随之消失。

## 覆盖矩阵

| 包 | 体积 | 被哪些夹具需要 | 支撑的覆盖点 | 删除影响 |
|---|---|---|---|---|
| `werkzeug` | 223K | py-pure / py-pkgs / py-vendor | 多包传递依赖解析 | 破坏 flask 链 |
| `urllib3` | 133K | 同上 + py-sdist / py-private | 同上 | 破坏 requests 链 |
| `jinja2` | 132K | flask 链 | 同上 | 同上 |
| `certifi` | 125K | requests 链 | 同上 | 同上 |
| `click` | 123K | flask 链 | 同上 | 同上 |
| `flask` | 99K | py-pure / py-pkgs / py-vendor | **多包 + 传递依赖解析（唯一覆盖）** | 该覆盖点消失 |
| `idna` | 68K | 全部 Python 夹具（含 py-poetry） | 纯 wheel；多解释器版本用例的唯一依赖 | 破坏多版本用例 |
| `requests` | 63K | 所有夹具 | requests 链根 | 破坏链 |
| `MarkupSafe-2.1.5`（cp311） | 28K | py-native（pin） | **native 标签 + 同包多版本按约束选版（唯一覆盖）** | 版本选择覆盖消失 |
| `docopt`（sdist） | 25K | py-sdist | **sdist 构建隔离（唯一覆盖）** | sdist 覆盖消失 |
| `markupsafe-3.0.4`（cp311） | 22K | flask 链 | native 标签（隐式）+ 与 2.1.5 构成多版本池 | 版本选择覆盖消失 |
| `itsdangerous` | 16K | flask 链 | 多包解析 | 破坏 flask 链 |
| `blinker` | 8K | flask 链 | flask 硬依赖 | 破坏 flask 链 |
| `charset_normalizer`（py3-none-any） | 67K | requests 链 | 纯 wheel（曾用 cp311 版，为瘦身换成纯轮） | 破坏 requests 链 |
| `cw_cornerstone` | 1K | py-private | **私库缺失点名报错（唯一覆盖）** | 私库用例失效 |

合计 **15 个文件 / 1.13 MB**。

## 已经做过的瘦身（保留覆盖为前提）

| 动作 | 省 | 覆盖是否受影响 |
|---|---|---|
| 删除 `greenlet`（624K） | -624K | 无。它没有任何应用 import，native 标签路径与 markupsafe 完全等价 |
| `charset_normalizer` cp311 → py3-none-any | -190K | 无。native 标签仍由 markupsafe 两个版本覆盖 |

同时把 `py-native` 从"greenlet + MarkupSafe"改成 **只 pin `MarkupSafe==2.1.5`**，
并让它真的 `import markupsafe` 且断言版本——这样"同包多版本按约束选版"这条
唯一覆盖点仍然存在（`py-pure` 那条链会选到 3.0.4，`py-native` 必须选到 2.1.5）。

## 规则

1. **不要**为了省体积删掉某条覆盖点的唯一提供者（上表最后两列标"唯一覆盖"的行）
2. 新增夹具时优先复用已有包；确实需要新包时，在这里补一行并写清覆盖点
3. 纯 wheel 优先：同一版本能选 `py3-none-any` 就不选 `cp3xx` 平台轮
   （除非该夹具的目的就是测平台标签选择，例如 `py-native`）
4. 平台相关轮子带 `cp311` 前缀：换 Python 版本时这些包需要同步替换
