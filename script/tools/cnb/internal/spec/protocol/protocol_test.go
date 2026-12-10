package protocol

import "testing"

func TestImageRef(t *testing.T) {
	got := Parts{
		Registry: "localhost",
		Project:  "offline-paketo-bk",
		ID:       "builder",
		Arch:     "arm64",
		Variant:  "distroless",
		Libc:     "gnu",
	}.Image()
	want := "localhost/offline-paketo-bk/builder:arm64-distroless-gnu"
	if got != want {
		t.Fatalf("Image = %q, want %q", got, want)
	}
}

func TestImageRefWithoutRegistry(t *testing.T) {
	got := Parts{Project: "p", ID: "i", Arch: "amd64", Variant: "debian", Libc: "gnu"}.Image()
	want := "p/i:amd64-debian-gnu"
	if got != want {
		t.Fatalf("Image = %q, want %q", got, want)
	}
}

func TestImageRefWithNameAndTagOverride(t *testing.T) {
	got := Parts{Registry: "r", Name: "paketo/offline", ID: "i", Tag: "custom"}.Image()
	want := "r/paketo/offline:custom"
	if got != want {
		t.Fatalf("Image = %q, want %q", got, want)
	}
}

func TestArtifactAndChecksumPaths(t *testing.T) {
	got := ArtifactPath("/repo/bundle/linux-arm64/images", "runtime-pind-distroless.tar")
	want := "/repo/bundle/linux-arm64/images/runtime-pind-distroless.tar"
	if got != want {
		t.Fatalf("ArtifactPath = %q, want %q", got, want)
	}
	if got := ChecksumPath(want); got != want+".sha256" {
		t.Fatalf("ChecksumPath = %q", got)
	}
}

func TestBundlePaths(t *testing.T) {
	cases := map[string]string{
		BinariesDir("/b", "linux-amd64"):                               "/b/linux-amd64/binaries",
		ArchivesDir("/b", "linux-amd64"):                               "/b/linux-amd64/archives",
		ExtractedDir("/b", "linux-amd64", "uv/0.13.10"):                "/b/linux-amd64/binaries/uv/0.13.10",
		MarkerPath("/b", "linux-amd64", "uv@0.13.10"):                  "/b/linux-amd64/binaries/.meta/uv@0.13.10.sha256",
		ArchivePath("/b", "linux-amd64", "uv", "0.13.10", "uv.tar.gz"): "/b/linux-amd64/archives/uv/0.13.10/uv.tar.gz",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
	}
}

func TestPlaceholdersAndNames(t *testing.T) {
	if got := Placeholder("output.base"); got != "${output.base}" {
		t.Errorf("Placeholder = %q", got)
	}
	if got := OutputRef("base"); got != "${output.base}" {
		t.Errorf("OutputRef = %q", got)
	}
	if got := ArtifactRef("runtime-pind"); got != "${artifact.runtime-pind}" {
		t.Errorf("ArtifactRef = %q", got)
	}
	if got := AssetRef("uv", "version"); got != "${asset.uv.version}" {
		t.Errorf("AssetRef = %q", got)
	}
	if got := StageField("base", "dockerfile"); got != "stages[base].dockerfile" {
		t.Errorf("StageField = %q", got)
	}
	if got := StageListField("smoke", "requires", 2); got != "stages[smoke].requires[2]" {
		t.Errorf("StageListField = %q", got)
	}
	if got := StageKindField("image", 0, "dockerfile"); got != "stages.image[0].dockerfile" {
		t.Errorf("StageKindField = %q", got)
	}
	if got := StageKindField("image", 0, ""); got != "stages.image[0]" {
		t.Errorf("StageKindField base = %q", got)
	}
	if got := StageName("base", "amd64-debian-gnu"); got != "base@amd64-debian-gnu" {
		t.Errorf("StageName = %q", got)
	}
	if got := StageName("order", ""); got != "order" {
		t.Errorf("StageName global = %q", got)
	}
	if got := ElementPath("images", 3); got != "images[3]" {
		t.Errorf("ElementPath = %q", got)
	}
	if got := TablePath("base", "debian"); got != "base.debian" {
		t.Errorf("TablePath = %q", got)
	}
	if got := FieldPath("base.debian", "platforms"); got != "base.debian.platforms" {
		t.Errorf("FieldPath = %q", got)
	}
}

func TestParseAliases(t *testing.T) {
	got := ParseAliases(" a = x , b=y ")
	if got["a"] != "x" || got["b"] != "y" {
		t.Fatalf("ParseAliases = %v", got)
	}
	if ParseAliases("  ") != nil {
		t.Fatal("empty input should return nil")
	}
	// 缺 = 的条目被忽略
	if got := ParseAliases("bad,ok=1"); len(got) != 1 || got["ok"] != "1" {
		t.Fatalf("ParseAliases = %v", got)
	}
}
