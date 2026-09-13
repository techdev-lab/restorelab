package restic

import "testing"

func TestParseResticVersion(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"restic 0.17.0 compiled with go1.22.1 on linux/amd64", "0.17.0"},
		{"restic 0.16.4 compiled with go1.22.0", "0.16.4"},
		{"garbage", ""},
	}
	for _, tc := range cases {
		got := parseResticVersion(tc.input)
		if got != tc.want {
			t.Errorf("parseResticVersion(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.17.0", "0.17.0", 0},
		{"0.17.0", "0.16.0", 1},
		{"0.16.0", "0.17.0", -1},
		{"1.0.0", "0.99.99", 1},
		{"0.17.1", "0.17.0", 1},
	}
	for _, tc := range cases {
		got := compareVersions(tc.a, tc.b)
		if got != tc.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
