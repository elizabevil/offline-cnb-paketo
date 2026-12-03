package container

import "strings"

// FakeRunnerImageBase 是 fake run image 的固定名称。
const FakeRunnerImageBase = "fake-cnb-runner"

// FakeRunnerImage 按目标平台返回 fake runner 镜像名，避免架构间互相覆盖。
func FakeRunnerImage(platform string) string {
	if platform != "" {
		return FakeRunnerImageBase + ":" + strings.ReplaceAll(platform, "/", "-")
	}
	return FakeRunnerImageBase + ":latest"
}
