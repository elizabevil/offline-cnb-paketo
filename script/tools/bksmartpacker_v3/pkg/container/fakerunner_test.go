package container

import "testing"

func TestFakeRunnerImage(t *testing.T) {
	if got := FakeRunnerImage("linux/arm64"); got != "fake-cnb-runner:linux-arm64" {
		t.Fatalf("FakeRunnerImage = %q", got)
	}
	if got := FakeRunnerImage(""); got != "fake-cnb-runner:latest" {
		t.Fatalf("FakeRunnerImage empty = %q", got)
	}
}
