package main

import "testing"

func TestReorderFlagsFirst(t *testing.T) {
	cases := []struct {
		name       string
		in         []string
		valueFlags map[string]bool
		want       []string
	}{
		{
			name:       "already reordered",
			in:         []string{"--json=a", "file.yaml"},
			valueFlags: map[string]bool{"json": true},
			want:       []string{"--json=a", "file.yaml"},
		},
		{
			name:       "flag with = after positional",
			in:         []string{"file.yaml", "--json=a"},
			valueFlags: map[string]bool{"json": true},
			want:       []string{"--json=a", "file.yaml"},
		},
		{
			name:       "flag and value as separate args",
			in:         []string{"file.yaml", "--json", "a"},
			valueFlags: map[string]bool{"json": true},
			want:       []string{"--json", "a", "file.yaml"},
		},
		{
			name:       "bool flag",
			in:         []string{"file.yaml", "--verbose"},
			valueFlags: map[string]bool{},
			want:       []string{"--verbose", "file.yaml"},
		},
		{
			name:       "double dash terminator",
			in:         []string{"--json=a", "--", "file.yaml"},
			valueFlags: map[string]bool{"json": true},
			want:       []string{"--json=a", "file.yaml"},
		},
		{
			name:       "multiple flags",
			in:         []string{"file.yaml", "--json=a", "--html=b"},
			valueFlags: map[string]bool{"json": true, "html": true},
			want:       []string{"--json=a", "--html=b", "file.yaml"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := reorderFlagsFirst(tc.in, tc.valueFlags)
			if len(got) != len(tc.want) {
				t.Fatalf("length: got %d, want %d (%v)", len(got), len(tc.want), got)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("pos %d: got %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}
