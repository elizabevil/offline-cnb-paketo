package container

import (
	"testing"

	"bksmartpacker/pkg/model"
)

func TestFakeRunnerImage(t *testing.T) {
	if got := FakeRunnerImage(model.Platform{OS: "linux", Arch: "arm64"}); got != "fake-cnb-runner:linux-arm64" {
		t.Fatalf("FakeRunnerImage = %q", got)
	}
	if got := FakeRunnerImage(model.Platform{}); got != "fake-cnb-runner:latest" {
		t.Fatalf("FakeRunnerImage empty = %q", got)
	}
}
