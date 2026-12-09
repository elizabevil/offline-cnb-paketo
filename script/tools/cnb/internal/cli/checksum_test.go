package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteChecksum(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "runtime-pind-debian.tar")
	if err := os.WriteFile(archive, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum, err := writeChecksum(archive)
	if err != nil {
		t.Fatal(err)
	}
	if len(sum) != 64 {
		t.Fatalf("sum = %q, want 64 hex chars", sum)
	}
	data, err := os.ReadFile(archive + ".sha256")
	if err != nil {
		t.Fatal(err)
	}
	want := sum + "  runtime-pind-debian.tar\n"
	if string(data) != want {
		t.Errorf("checksum file = %q, want %q", data, want)
	}
}
