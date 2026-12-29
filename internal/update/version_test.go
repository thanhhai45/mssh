package update

import "testing"

func TestNewer(t *testing.T) {
	cases := []struct {
		candidate, current string
		want               bool
	}{
		{"2.0.4", "2.0.3", true},
		{"2.0.10", "2.0.9", true},
		{"2.1.0", "2.0.99", true},
		{"3.0.0", "2.9.9", true},
		{"2.0.3", "2.0.3", false},
		{"2.0.2", "2.0.3", false},
		{"1.9.9", "2.0.0", false},
	}
	for _, tc := range cases {
		got, err := Newer(tc.candidate, tc.current)
		if err != nil || got != tc.want {
			t.Errorf("Newer(%q, %q) = %v, %v; want %v", tc.candidate, tc.current, got, err, tc.want)
		}
	}
	for _, bad := range []string{"", "2.0", "v2.0.4", "2.0.4-rc1", "2.0.4.1", "2.-1.0", "2.+1.0", "2..0"} {
		if _, err := Newer(bad, "2.0.3"); err == nil {
			t.Errorf("Newer(%q, …) accepted a malformed candidate", bad)
		}
		if _, err := Newer("2.0.4", bad); err == nil {
			t.Errorf("Newer(…, %q) accepted a malformed current version", bad)
		}
	}
}
