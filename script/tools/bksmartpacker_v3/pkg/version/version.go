// Package version 汇总 bksmartpacker 的构建与 VCS 信息。
package version

import (
	"encoding/json"
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
)

// Version 由 ldflags 注入；未注入时为 dev。
var Version = "dev"

// Info 是版本命令的 JSON 输出。
type Info struct {
	Version    string `json:"version"`
	Commit     string `json:"commit"`
	CommitTime string `json:"commit_time"`
	Modified   bool   `json:"modified"`
	GoVersion  string `json:"go_version"`
	OS         string `json:"os"`
	Arch       string `json:"arch"`
}

// Get 读取 buildinfo 并合并注入版本。
func Get() Info {
	info := Info{
		Version:   Version,
		GoVersion: runtime.Version(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
	}
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return info
	}
	for _, setting := range bi.Settings {
		switch setting.Key {
		case "vcs.revision":
			info.Commit = setting.Value
		case "vcs.time":
			info.CommitTime = setting.Value
		case "vcs.modified":
			info.Modified = setting.Value == "true"
		}
	}
	if info.Version == "dev" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		info.Version = bi.Main.Version
	}
	return info
}

// JSON 返回缩进 JSON。
func (i Info) JSON() ([]byte, error) {
	return json.MarshalIndent(i, "", "  ")
}

// String 返回单行摘要。
func (i Info) String() string {
	parts := []string{fmt.Sprintf("%s/%s", i.OS, i.Arch), i.GoVersion}
	if i.Commit != "" {
		commit := i.Commit
		if len(commit) > 8 {
			commit = commit[:8]
		}
		parts = append(parts, commit)
	}
	if i.Modified {
		parts = append(parts, "dirty")
	}
	return fmt.Sprintf("bksmartpacker %s (%s)", i.Version, strings.Join(parts, ", "))
}
