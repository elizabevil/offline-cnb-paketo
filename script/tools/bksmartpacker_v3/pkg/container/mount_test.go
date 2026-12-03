package container

import "testing"

func TestParseMountArgs(t *testing.T) {
	mounts, err := ParseMountArgs([]string{
		"--mount", "type=bind,source=/cache,target=/layers/cache,readonly",
		"--mount=type=volume,source=data,target=/data",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(mounts) != 2 {
		t.Fatalf("mounts = %#v", mounts)
	}
	if mounts[0].Source != "/cache" || mounts[0].Target != "/layers/cache" || !mounts[0].ReadOnly {
		t.Fatalf("mount[0] = %#v", mounts[0])
	}
	if mounts[1].Type != MountTypeVolume || mounts[1].Source != "data" || mounts[1].Target != "/data" {
		t.Fatalf("mount[1] = %#v", mounts[1])
	}
}

func TestParseMountArgsRejectsInvalid(t *testing.T) {
	for _, args := range [][]string{
		{"-v", "/tmp:/tmp"},
		{"--mount", "type=bind,source=/tmp"},
		{"--mount", "type=bind,source=/tmp,target=/tmp,unknown=1"},
	} {
		if _, err := ParseMountArgs(args); err == nil {
			t.Fatalf("expected error for %#v", args)
		}
	}
}
