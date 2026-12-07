package sbom

import "testing"

func TestLicenseFromText(t *testing.T) {
	cases := []struct {
		text     string
		wantID   string
		wantName string
	}{
		{"MIT", "MIT", ""},
		{"Apache-2.0", "Apache-2.0", ""},
		{"BSD-3-Clause", "BSD-3-Clause", ""},
		{"GPL2+", "", "GPL2+"},
		{"BSD", "", "BSD"},
		{"MIT OR Apache-2.0", "", "MIT OR Apache-2.0"},
		{"MIT License", "", "MIT License"},
	}
	for _, c := range cases {
		lic, ok := licenseFromText(c.text)
		if !ok {
			t.Errorf("%q: not recognized", c.text)
			continue
		}
		if lic.ID != c.wantID || lic.Name != c.wantName {
			t.Errorf("%q = %+v, want id=%q name=%q", c.text, lic, c.wantID, c.wantName)
		}
	}
}
