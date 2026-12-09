package pipeline

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"learn-cnb-paketo/tools/cnb/internal/errs"
)

// Parse 解析流水线配置。
//
// 反序列化是严格的：文档里出现 struct 没有对应的键（顶层或嵌套）直接报错，
// 并指出键路径与行号。go-toml 默认会静默忽略未知键——那意味着 `build_arg`
// 这类拼写错误会悄悄丢掉参数，构建出少参数的镜像。
//
// 返回值里的 warnings 目前恒为空，保留签名是为了与其他 spec 解析器一致。
func Parse(data []byte) (*Config, []errs.Warning, error) {
	var f Config
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, nil, unknownKeyError(err)
	}
	return &f, nil, nil
}

// unknownKeyError 把 go-toml 的严格解码错误整理成一行一个键的可读错误。
func unknownKeyError(err error) error {
	var strict *toml.StrictMissingError
	if !errors.As(err, &strict) {
		return err
	}
	lines := make([]string, 0, len(strict.Errors))
	for i := range strict.Errors {
		e := &strict.Errors[i]
		path := strings.Join(e.Key(), ".")
		reason := strings.TrimPrefix(e.Error(), "toml: ")
		row, _ := e.Position()
		lines = append(lines, fmt.Sprintf("%s: %s (line %d)", path, reason, row))
	}
	return errors.New(strings.Join(lines, "\n"))
}
