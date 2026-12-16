# script/lib/protocol.sh — 向协议问取值。
#
# 脚本不再自己复述协议里的路径与命名规则（归档路径、镜像引用）：一律问
# `cnb pipeline variables`，规则改了脚本不用跟着改。
#
# 用法：
#   . "$root/script/lib/protocol.sh"
#   path=$(cnb_placeholder "$profile" "linux-amd64/debian/gnu" "artifact.runtime-pind")
#
# 参数：
#   $1 profile  pipeline.toml 路径
#   $2 coord    目标坐标 <platform>/<variant>/<libc>
#   $3 name     占位符名（不带 ${}），如 artifact.runtime-pind
#
# 找不到时输出为空并返回 1——调用方必须自己判断，不能当成空字符串继续。

# 仓库根由调用方提供（CNBX_REPO_ROOT）——sh 里拿不到"当前被 source 的文件"，
# 所以不在这里推断位置。
: "${CNBX_REPO_ROOT:?CNBX_REPO_ROOT 未设置（先 export CNBX_REPO_ROOT=<仓库根>）}"
CNBX_BIN_PATH="${CNBX_BIN:-$CNBX_REPO_ROOT/script/bin/cnb-linux-amd64}"

cnb_placeholder() {
  _profile=$1
  _coord=$2
  _name=$3
  "$CNBX_BIN_PATH" pipeline variables "$_profile" --target "$_coord" |
    awk -v want="\${${_name}}" '$1 == want { print $2; found = 1; exit } END { if (!found) exit 1 }'
}
