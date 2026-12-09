# Shell 脚本规范（构建期脚本）

> 面向在此仓库工作的 AI 与协作者。**写/改 shell 脚本前必须先读本页。**
> 约束对象：`buildpacks/`、`script/`、`tests/`、`project/*/tests/` 下的脚本。

## 一、方言：默认 POSIX sh，按文件选方言

**这是本仓库与"一律 bash"的最大差异，原因是运行环境**：

- builder 的 **distroless 变体只有 busybox ash**（`/bin/sh` → busybox），没有 bash
- 因此 buildpack 的 `bin/detect`、`bin/build` **必须是 POSIX sh**

规则：

| 脚本位置 | 方言 | 首行 |
|---|---|---|
| `buildpacks/paketo/*/bin/*`、`buildpacks/paketo/common/*.sh` | **POSIX sh** | `#!/bin/sh` |
| `script/*.sh`、`tests/**/*.sh`、`project/*/tests/**/*.sh` | bash 可用 | `#!/usr/bin/env bash` |

用到的 bash 专属能力在 buildpack 里**禁止**：数组、`[[ ]]`、`local` 以外的高级内建、
`$'...'`、`mapfile`、`{{ }}`。需要多参数时用位置参数 `set -- ... "$@"`。

## 二、骨架：严格模式 + 退出码声明

```sh
#!/bin/sh
# 退出码：0 成功；100 不匹配（仅 bin/detect）；其它非零为失败
set -eu
IFS="$(printf '\n\t')"
# dash 与 busybox ash 均支持 pipefail；探测后再开启（POSIX 方言需豁免 SC3040）
# shellcheck disable=SC3040
if ( set -o pipefail ) 2>/dev/null; then set -o pipefail; fi
```

- `-e`：未处理失败即退出
- `-u`：未定义变量报错
- `IFS="$(printf '\n\t')"`：去掉空格分隔，降低路径含空格被拆分的风险；
  **确实需要按空格拆分时局部改回**（见第六节）
- `pipefail`：POSIX 未定义，先探测再开；buildpack 里要配 `# shellcheck disable=SC3040`
- `bin/detect` 的退出码语义（0 匹配 / 100 不匹配 / 其它失败）必须写在文件头

## 三、引用：变量一律加双引号

```sh
# BAD
cp $file $target
[ -n $foo ]

# GOOD
cp -- "$file" "$target"
[ -n "$foo" ]
dir="$(dirname -- "$f")"
```

- 命令替换同理：`x="$(cmd)"`
- `$@` 用 `"$@"`
- 需要"按空格拆成参数列表"时用位置参数或 `${var:+...}`，不要留裸 `$var`
- `-- ` 终止选项解析，防止文件名以 `-` 开头
- `[[ ]]`、`=~` 在 bash 脚本里可用；buildpack 里禁止

## 四、错误定位：EXIT trap + 阶段标记

POSIX 没有 `ERR` trap 与 `LINENO`，用等价的 `EXIT` trap：

```sh
phase="init"
on_exit() {
  _exit_code=$?
  trap - EXIT
  if [ "${_exit_code}" -ne 0 ]; then
    printf 'ERROR: %s failed at phase "%s" with exit code %s\n' \
      "${0##*/}" "${phase}" "${_exit_code}" >&2
  fi
  exit "${_exit_code}"
}
trap on_exit EXIT
```

每进入一个逻辑阶段更新 `phase`（`resolve` / `install` / `env` / `sbom` …）。
这样容器里只看日志也能定位到阶段，而不是只有一行 `exit 1`。

bash 脚本可以用 `set -eEuo pipefail` + `trap on_error ERR` + `LINENO`。

## 五、命令替换与路径

- 只用 `$()`，禁用反引号
- `cd` 必须带失败处理：`cd -P -- "$dir" || { echo "..." >&2; exit 1; }`
- 不用 `$?` 做间接判断，写 `if cmd; then`

## 六、文件列表：不要塞进字符串

```sh
# BAD：改 IFS 前就按空格拆了，路径含空格必坏
for f in $(ls "$dir"); do ...; done

# GOOD：直接 glob，变量部分加引号
for f in "${dir}"/*.tar.gz; do
  [ -e "$f" ] || continue
  ...
done
```

本仓库有一个**有意按空格拆分**的场合：`find-links` 列表（`BP_PIP_FIND_LINKS` 的既有契约）：

```sh
_IFS_SAVED="${IFS}"
IFS=' '
# shellcheck disable=SC2086  # 有意按空格拆分：find-links 的既有契约
for d in ${find_links}; do
  set -- "$@" --find-links "${d}"
done
IFS="${_IFS_SAVED}"
```

这是"局部改回默认 IFS"的唯一合法用法，必须在注释里写明原因。

## 七、输入校验与破坏性操作

`bin/build` 的第一个参数是 layers 目录，环境变量来自平台：

```sh
layers_dir="${1:-}"
[ -n "${layers_dir}" ] || { echo "  ✗ 缺少 layers 目录参数" >&2; exit 1; }
[ -d "${layers_dir}" ] || { echo "  ✗ layers 目录不存在: ${layers_dir}" >&2; exit 1; }
```

对参与 `rm -rf` 的路径额外做防御：非空、非 `/`、非以 `/` 结尾，并用 `${var:?}`：

```sh
case "${layer}" in
  "" | "/" | "/*/") echo "  ✗ 层路径异常，拒绝清理" >&2; exit 1 ;;
esac
rm -rf "${layer:?}/bin" "${layer:?}/lib"
```

**复制失败必须硬失败**，不要 `|| echo 警告` 后继续——半成品进入产物会在运行期才暴露。

## 八、ShellCheck 门禁

提交前必过：

```bash
# buildpack（POSIX sh）
shellcheck -S warning -s sh buildpacks/paketo/*/bin/* buildpacks/paketo/common/*.sh
# bash 脚本
shellcheck -S warning -s bash script/check-updates.sh script/check-just-params.sh script/doc-check.sh
```

CI 的 `just check` 就是这么跑的，**warning 即失败**。
仓库根 `.shellcheckrc` 只禁用两条：

```ini
disable=SC1090   # source 路径运行时才确定
disable=SC1091
```

不要大面积禁用 `SC2086`（未引用变量）——那是这套规范最主要的自动化防线；
确需有意拆分时用局部 IFS 并加带原因的 `disable` 注释。

## 九、日志

- 结果/进度写 **stderr**（`>&2`），stdout 只留数据
- 统一前缀：`  · `（过程）、`  ✅ `（完成）、`  ⚠ `（告警）、`  ✗ `（错误）
- 失败信息要带**实际值**：文件路径、请求版本、实际版本
- `BP_LOG_LEVEL=debug` 时输出命令与内部路径（`uv` 调用、缓存目录、参数列表）
