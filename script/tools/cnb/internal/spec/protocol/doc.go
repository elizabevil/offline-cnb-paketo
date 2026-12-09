// Package protocol 汇集 cnb 依赖的协议字面量：配置键名、占位符、阶段命名、
// 镜像引用与归档路径、bundle 布局、CNB 环境变量名、URL scheme 与别名表格式。
//
// 这些字符串是跨仓库、跨工具的约定（脚本、Dockerfile、justfile 都按同一套
// 名字拼），改动会影响多个包，所以只在这里写一次；其它包从这里取，不自己拼。
//
// 本包不依赖任何业务包，只依赖标准库与 errs 之外的少量叶子包，避免环依赖。
package protocol
