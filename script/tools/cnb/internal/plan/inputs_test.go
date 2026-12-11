package plan

import (
	"os"
	"path/filepath"
	"testing"

	"learn-cnb-paketo/tools/cnb/internal/fsutil"
)

func TestCheckInputsMissing(t *testing.T) {
	issues := CheckInputs(map[string]string{"a": filepath.Join(t.TempDir(), "nope.tar")})
	if len(issues) != 1 || issues[0].Kind != InputMissing {
		t.Fatalf("issues = %+v, want one missing", issues)
	}
	if issues[0].ID != "a" {
		t.Errorf("ID = %q", issues[0].ID)
	}
}

func TestCheckInputsChecksum(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "a.tar")
	if err := os.WriteFile(archive, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	// sha256sum 格式：<hash>  <basename>
	if err := os.WriteFile(archive+".sha256", []byte("deadbeef  a.tar\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	issues := CheckInputs(map[string]string{"a": archive})
	if len(issues) != 1 || issues[0].Kind != InputChecksum {
		t.Fatalf("issues = %+v, want one checksum mismatch", issues)
	}
	if issues[0].Want != "deadbeef" || issues[0].Got == "deadbeef" {
		t.Errorf("want/got = %q/%q", issues[0].Want, issues[0].Got)
	}
}

func TestCheckInputsNoChecksum(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "a.tar")
	if err := os.WriteFile(archive, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	issues := CheckInputs(map[string]string{"a": archive})
	if len(issues) != 1 || issues[0].Kind != InputNoChecksum {
		t.Fatalf("issues = %+v, want one no-checksum", issues)
	}
}

func TestCheckInputsOK(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "a.tar")
	if err := os.WriteFile(archive, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum, err := fsutil.SHA256(archive)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive+".sha256", []byte(sum+"  a.tar\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if issues := CheckInputs(map[string]string{"a": archive}); len(issues) != 0 {
		t.Fatalf("issues = %+v, want none", issues)
	}
}
