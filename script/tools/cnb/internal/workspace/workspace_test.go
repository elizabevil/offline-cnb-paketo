package workspace

import (
	"strings"
	"testing"

	"learn-cnb-paketo/tools/cnb/internal/spec/manifest"
)

func TestRequirePlatform(t *testing.T) {
	// 没有显式平台时报错，而不是默认宿主机平台。
	ctx := Context{}
	if _, err := ctx.RequirePlatform(); err == nil || !strings.Contains(err.Error(), "--platform") {
		t.Fatalf("RequirePlatform() error = %v, want missing --platform", err)
	}

	ctx.Platform = manifest.Platform(manifest.PlatformARM64)
	got, err := ctx.RequirePlatform()
	if err != nil {
		t.Fatalf("RequirePlatform: %v", err)
	}
	if got != manifest.PlatformARM64 {
		t.Errorf("platform = %q", got)
	}
}
