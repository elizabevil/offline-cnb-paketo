package protocol

import "testing"

func TestParseImageRef(t *testing.T) {
	cases := []struct {
		in       string
		registry string
		repo     string
		tag      string
		digest   string
		bad      bool
	}{
		{in: "run:latest", registry: "index.docker.io", repo: "library/run", tag: "latest"},
		{in: "run", registry: "index.docker.io", repo: "library/run"},
		{in: "run@sha256:abc", registry: "index.docker.io", repo: "library/run", digest: "sha256:abc"},
		{in: "team/run", registry: "index.docker.io", repo: "team/run"},
		{in: "library/run:1", registry: "index.docker.io", repo: "library/run", tag: "1"},
		{in: "localhost/x", registry: "localhost", repo: "x"},
		{in: "localhost:5000/team/run:1.0", registry: "localhost:5000", repo: "team/run", tag: "1.0"},
		{in: "ghcr.io/a/b@sha256:ff", registry: "ghcr.io", repo: "a/b", digest: "sha256:ff"},
		{in: "docker.io/library/run:1", registry: "index.docker.io", repo: "library/run", tag: "1"},
		{in: "", bad: true},
		{in: "  ", bad: true},
		{in: "run:", bad: true},
		{in: "run@", bad: true},
		{in: "@sha256:abc", bad: true},
	}
	for _, c := range cases {
		got, err := ParseImageRef(c.in)
		if c.bad {
			if err == nil {
				t.Errorf("%q 应报错", c.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		if got.Registry != c.registry || got.Repo != c.repo || got.Tag != c.tag || got.Digest != c.digest {
			t.Errorf("%q = %+v, want %+v", c.in, got,
				ImageRef{Registry: c.registry, Repo: c.repo, Tag: c.tag, Digest: c.digest})
		}
	}
}

func TestImageRefFormats(t *testing.T) {
	hub, err := ParseImageRef("run:1")
	if err != nil {
		t.Fatal(err)
	}
	if got := hub.Name(); got != "index.docker.io/library/run" {
		t.Errorf("Name() = %q", got)
	}
	if got := hub.DockerName(); got != "docker.io/library/run" {
		t.Errorf("DockerName() = %q", got)
	}
	if got := hub.ShortName(); got != "library/run" {
		t.Errorf("ShortName() = %q", got)
	}
	if got := hub.String(); got != "index.docker.io/library/run:1" {
		t.Errorf("String() = %q", got)
	}

	priv, err := ParseImageRef("localhost:5000/x:1")
	if err != nil {
		t.Fatal(err)
	}
	if got := priv.Name(); got != "localhost:5000/x" {
		t.Errorf("Name() = %q", got)
	}
	if got := priv.DockerName(); got != "localhost:5000/x" {
		t.Errorf("DockerName() = %q", got)
	}
	if got := priv.ShortName(); got != "localhost:5000/x" {
		t.Errorf("ShortName() = %q", got)
	}
	if got := priv.String(); got != "localhost:5000/x:1" {
		t.Errorf("String() = %q", got)
	}
}
