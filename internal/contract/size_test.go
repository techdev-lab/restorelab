package contract

import (
	"testing"
	"time"
)

func TestParseByteSize(t *testing.T) {
	cases := []struct {
		input    string
		expected ByteSize
		wantErr  bool
	}{
		{"1024", 1024, false},
		{"1KiB", KiB, false},
		{"512MiB", 512 * MiB, false},
		{"20GiB", 20 * GiB, false},
		{"1.5GiB", ByteSize(1.5 * float64(GiB)), false},
		{"", 0, true},
		{"abc", 0, true},
		{"10TB", 0, true}, // unsupported suffix
	}

	for _, tc := range cases {
		got, err := ParseByteSize(tc.input)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseByteSize(%q): expected error, got %v", tc.input, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseByteSize(%q): unexpected error: %v", tc.input, err)
			continue
		}
		if got != tc.expected {
			t.Errorf("ParseByteSize(%q) = %d, want %d", tc.input, got, tc.expected)
		}
	}
}

func TestParseDuration(t *testing.T) {
	cases := []struct {
		input    string
		expected time.Duration
		wantErr  bool
	}{
		{"30m", 30 * time.Minute, false},
		{"1h", time.Hour, false},
		{"90s", 90 * time.Second, false},
		{"", 0, true},
		{"abc", 0, true},
		{"-5m", 0, true},
		{"0s", 0, true},
	}

	for _, tc := range cases {
		got, err := ParseDuration(tc.input)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ParseDuration(%q): expected error, got %v", tc.input, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseDuration(%q): unexpected error: %v", tc.input, err)
			continue
		}
		if got != tc.expected {
			t.Errorf("ParseDuration(%q) = %v, want %v", tc.input, got, tc.expected)
		}
	}
}
