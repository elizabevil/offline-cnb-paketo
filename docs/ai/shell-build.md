1. 脚本骨架：每个 Buildpack 入口强制启用严格模式
   所有 bin/detect 和 bin/build 必须以以下三行为起点：

bash
#!/usr/bin/env bash
set -eEuo pipefail
IFS=$'\n\t'
-e：任何未处理命令失败即退出。

-E：ERR trap 会被函数继承。

-u：展开未定义变量时报错，而不是静默为空字符串。

pipefail：管道中任意环节失败都会使整体失败；不加时只检查最后一个命令，上游失败会被吞掉。

IFS=$'\n\t'：把默认的“空格也作为分隔符”去掉，降低文件名含空格时被意外拆分的概率（仅在确实需要按空格拆分的场合再局部改回）。

Buildpack 官方教程中的 bin/build 示例同样以 set -eo pipefail 开头，这是 CNB 生态的既定预期，直接沿用即可。

2. 引用：所有变量展开默认加双引号，例外必须显式论证
   这是避免“变量解析问题”最直接、收益最高的一条规则。

规则 2.1：普通变量一律 "${var}"。

未加引号的 $var 会经历 word splitting（按 IFS 拆分）和 pathname expansion（*、?、[ 被当成 glob）。一个文件名里带空格，$file 就会变成多个参数；带 * 时还可能被展开成完全不同的路径列表。

bash
# BAD
cp $file $target
mkdir -p $CNB_LAYERS_DIR/node-js

# GOOD
cp -- "$file" "$target"
mkdir -p "${CNB_LAYERS_DIR}/node-js"
-- 用于终止选项解析，防止文件名以 - 开头时被误认为命令选项。

规则 2.2：命令替换的结果同样必须引用。

$(cmd) 的输出和变量一样会经历拆分与 glob 展开。

bash
# BAD
dir=$(dirname $f)
cd $(dirname "$f")

# GOOD
dir="$(dirname -- "$f")"
cd -P -- "$(dirname -- "$f")"
规则 2.3：[ ] 中的变量也必须引用。

空值或多词值在 [ ] 中不加引号会直接导致语法错误。

bash
# BAD
[ $foo = bar ]
[ -n $foo ]

# GOOD
[ "$foo" = bar ]
[ -n "$foo" ]
规则 2.4：有意不引用时，必须使用更安全的替代结构。

如果确实需要“按空格拆分出一个参数列表”，不要留下裸露的 $var，而应使用数组或 ${var:+...} 形式。

bash
# BAD：想把 options 拆成多个参数，但引号会让它变成一个整体
options="-j 5 -B"
make $options file

# GOOD：用数组承载多参数
options=(-j 5 -B)
[[ $debug == "yes" ]] && options+=(-d)
make "${options[@]}" file

# 可选参数用 + 展开，而不是裸变量
bash ${debug:+"-x"} script
规则 2.5：不要在双引号内对 ~ 抱期望。

"~/mydir" 中的 ~ 是字面字符，不会展开为家目录；需要家目录时写 "$HOME/mydir"，需要在引号外展开时再单独处理。

规则 2.6：[[ ]] 中 =~ 右侧不要加引号。

[[ $x =~ 'pattern' ]] 会退化为字面量比较，而不是正则匹配。把正则存入变量，右侧用变量引用。

3. 错误处理：ERR trap + 明确的退出码，让失败可诊断
   set -e 只保证“失败会退出”，但不告诉你在哪一行、以什么码失败。Buildpack 在容器里运行，日志是唯一线索，需要额外加上下文。

规则 3.1：注册 ERR trap，输出行号和退出码。

bash
on_error() {
local exit_code=$?
printf 'ERROR: %s failed on line %s with exit code %s\n' \
"${0##*/}" "$LINENO" "$exit_code" >&2
exit "$exit_code"
}
trap on_error ERR
set -E 使这个 trap 在函数内部也生效，否则函数里的失败会绕过 trap。

规则 3.2：在脚本头部以注释声明退出码语义。

Buildpack 的 bin/detect 依赖退出码通信（例如 0 表示匹配，100 表示不匹配），把这些约定写在文件顶部，既方便自己维护，也方便他人调试。

规则 3.3：cd 必须带失败处理。

cd 失败时如果继续执行后续 rm -rf、cp 等操作，可能作用在错误目录上。裸 cd 是 ShellCheck 的经典告警 SC2164。

bash
# BAD
cd /some/path
rm -rf ./*

# GOOD
cd /some/path || exit 1
# 或者
cd -P -- /some/path || { echo "cannot cd" >&2; exit 1; }
规则 3.4：不要用 $? 做间接判断。

优先写成 if command; then，而不是“先执行、再检查 $?”。后者在 set -e 下容易失效，也更容易掩盖真实失败点（SC2181）。

4. 命令替换：只用 $()，禁用反引号
   反引号在嵌套时转义规则混乱，且更容易引入命令注入风险；$() 在现代 Bash 中可读性、可嵌套性和转义清晰度都更好。

bash
# BAD
version=`node --version`

# GOOD
version="$(node --version)"
嵌套场景下差异更明显：

bash
# BAD：反引号嵌套需要反斜杠转义，极易出错
result=`echo \`date\``

# GOOD：$() 直接嵌套，内外独立
result="$(echo "$(date)")"
5. 路径与数组：不要把文件列表塞进字符串
   Buildpack 经常需要遍历文件或拼接路径，字符串承载列表是问题的温床。

规则 5.1：需要遍历多文件时使用数组或 glob，不要用 ls 解析。

ls 的输出格式不是为程序解析设计的，文件名含空格或换行时必然出错。

bash
# BAD
for f in $(ls "$dir"); do ...

# GOOD：直接 glob，并对路径中的变量部分加引号、glob 部分放在引号外
for f in "${dir}"/*; do
[ -e "$f" ] || continue
...
done
如果 glob 来自变量拼接，变量部分加引号，glob 字符放在引号外："${dir}"/*.txt 会展开，而 "${dir}/*.txt" 不会。

规则 5.2：需要把“多词”内容存入变量时，用数组而非空格分隔字符串。

bash
# BAD
files="a b c"
for f in $files; do ...

# GOOD
files=("a b" "c")
for f in "${files[@]}"; do ...
从多行文本构建数组时，用 mapfile -t，而不是 array=( $var )；后者会触发不受控的 word splitting 和 glob（SC2206）。

6. 输入校验：Buildpack 接收的外部值在使用前必须校验
   bin/build 的第一个位置参数是 layers 目录，环境变量（CNB_*）也来自外部。不要假设它们一定存在或一定合法。

bash
layers_dir="${1:-}"
if [ -z "$layers_dir" ]; then
echo "ERROR: layers directory argument is required" >&2
exit 1
fi

if [ ! -d "$layers_dir" ]; then
echo "ERROR: layers directory does not exist: $layers_dir" >&2
exit 1
fi
对于可能参与 rm -rf、cp -r 的路径，额外做“非空、非根、非当前目录”的防御性检查，避免变量异常时作用到容器根文件系统。

7. 强制 ShellCheck，并用 .shellcheckrc 固定规则
   规范如果只靠人工遵守，在多次迭代后必然松弛。把 ShellCheck 作为提交前/CI 门禁。

bash
shellcheck -o all -s bash bin/detect bin/build
-o all 开启全部可选检查，-s bash 明确方言，避免把 Bash 特性误报为 POSIX 问题。

仓库根目录放置 .shellcheckrc，只禁用确实不适用的规则，并写明原因：

ini
# .shellcheckrc
# source 路径在 Buildpack 运行时才确定，静态分析无法跟随
disable=SC1090
disable=SC1091
不要大面积禁用 SC2086。SC2086 正是“未引用变量”的核心告警，大规模禁用等于放弃这条规范最主要的自动化防线。确需有意的拆分时，用数组或 ${var:+...} 改写，而不是关掉规则。

提交前至少保证没有 error 级发现；warning 级逐条确认是“有意为之”还是“待修复”。