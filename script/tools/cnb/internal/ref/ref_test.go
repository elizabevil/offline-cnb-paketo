package ref

import "testing"

func TestImageRef(t *testing.T) {
	got := Image(Parts{
		Registry: "localhost",
		Project:  "offline-paketo-bk",
		ID:       "builder",
		Arch:     "arm64",
		Variant:  "distroless",
		Libc:     "gnu",
	})
	want := "localhost/offline-paketo-bk/builder:arm64-distroless-gnu"
	if got != want {
		t.Fatalf("Image = %q, want %q", got, want)
	}
}

func TestImageRefWithoutRegistry(t *testing.T) {
	got := Image(Parts{Project: "p", ID: "i", Arch: "amd64", Variant: "debian", Libc: "gnu"})
	want := "p/i:amd64-debian-gnu"
	if got != want {
		t.Fatalf("Image = %q, want %q", got, want)
	}
}

func TestArtifactName(t *testing.T) {
	if got := ArtifactName("runtime-pind", "debian"); got != "runtime-pind-debian.tar" {
		t.Fatalf("ArtifactName = %q", got)
	}
}

func TestArtifactPath(t *testing.T) {
	got := ArtifactPath("/repo/bundle", "linux-arm64", "runtime-pind", "distroless")
	want := "/repo/bundle/linux-arm64/images/runtime-pind-distroless.tar"
	if got != want {
		t.Fatalf("ArtifactPath = %q, want %q", got, want)
	}
}
