package container

import (
	"reflect"
	"testing"
)

func TestImportChanges(t *testing.T) {
	got := importChanges(map[string]string{
		"io.buildpacks.base.distro.version": "13",
		"io.buildpacks.base.distro.name":    "debian",
	})
	want := []string{
		"ENV HOME=/app",
		"WORKDIR /app",
		"LABEL io.buildpacks.base.distro.name=debian",
		"LABEL io.buildpacks.base.distro.version=13",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("importChanges = %v, want %v", got, want)
	}
}

func TestImportChangesWithoutLabels(t *testing.T) {
	got := importChanges(nil)
	want := []string{"ENV HOME=/app", "WORKDIR /app"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("importChanges = %v, want %v", got, want)
	}
}
