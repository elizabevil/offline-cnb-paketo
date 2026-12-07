package sbom

import "testing"

func TestPypiPURL(t *testing.T) {
	cases := []struct {
		name, version, want string
	}{
		{"requests", "2.31.0", "pkg:pypi/requests@2.31.0"},
		{"Zope.Interface", "5.0", "pkg:pypi/zope-interface@5.0"},
		{"Flask_SQLAlchemy", "3.0.5", "pkg:pypi/flask-sqlalchemy@3.0.5"},
	}
	for _, c := range cases {
		if got := PypiPURL(c.name, c.version); got != c.want {
			t.Errorf("PypiPURL(%q, %q) = %q, want %q", c.name, c.version, got, c.want)
		}
	}
}

func TestNpmPURL(t *testing.T) {
	cases := []struct {
		name, version, want string
	}{
		{"left-pad", "1.3.0", "pkg:npm/left-pad@1.3.0"},
		{"@scope/widget", "2.0.0", "pkg:npm/%40scope/widget@2.0.0"},
	}
	for _, c := range cases {
		if got := NpmPURL(c.name, c.version); got != c.want {
			t.Errorf("NpmPURL(%q, %q) = %q, want %q", c.name, c.version, got, c.want)
		}
	}
}
