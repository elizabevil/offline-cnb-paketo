// Package jsonx 是 JSON 的唯一入口。
//
// JSON 库（标准库 encoding/json/v2）只在这个包里出现：编码、解码、写文件
// 都走这里，换实现或统一升级只改这一处。业务包不直接 import encoding/json。
package jsonx

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"os"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
)

// RawMessage 是原始 JSON 值（对应 v2 的 jsontext.Value）。
type RawMessage = jsontext.Value

// Marshal 编码为 JSON。
func Marshal(v any) ([]byte, error) { return json.Marshal(v) }

// MarshalIndent 编码为缩进 JSON。
//
// v1 的 prefix（每行前缀）在 v2 没有对应概念，这里不提供。
func MarshalIndent(v any, indent string) ([]byte, error) {
	if indent == "" {
		return json.Marshal(v)
	}
	return json.Marshal(v, jsontext.WithIndent(indent))
}

// Unmarshal 解析 JSON 字节。
func Unmarshal(data []byte, out any) error { return json.Unmarshal(data, out) }

// Encode 写 JSON 到 w（v2 的 MarshalWrite）。
func Encode(w io.Writer, v any) error { return json.MarshalWrite(w, v) }

// Decode 从 r 读一个 JSON 值（v2 的 UnmarshalRead）。
func Decode(r io.Reader, out any) error { return json.UnmarshalRead(r, out) }

// Read 读取 JSON 文件到 out。
func Read(path string, out any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return Unmarshal(data, out)
}

// Write 写出 JSON 文件（紧凑）。
func Write(path string, v any) error {
	data, err := Marshal(v)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, fsutil.FileMode)
}

// WriteIndent 写出缩进 JSON 文件。
func WriteIndent(path string, v any, indent string) error {
	data, err := MarshalIndent(v, indent)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, fsutil.FileMode)
}
