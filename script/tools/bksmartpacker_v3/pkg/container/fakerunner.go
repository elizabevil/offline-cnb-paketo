package container

import (
	"strings"

	"bksmartpacker/pkg/model"
)

// FakeRunnerImageBase 是 fake run image 的固定名称。
const FakeRunnerImageBase = "fake-cnb-runner"

// FakeRunnerImage 按目标平台返回 fake runner 镜像名，避免架构间互相覆盖。
func FakeRunnerImage(p model.Platform) string {
	if p.Valid() {
		return FakeRunnerImageBase + ":" + strings.ReplaceAll(p.Slash(), "/", "-")
	}
	return FakeRunnerImageBase + ":latest"
}
