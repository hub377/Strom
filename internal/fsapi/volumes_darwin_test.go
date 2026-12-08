//go:build darwin

package fsapi

import "testing"

func TestWholeDisk(t *testing.T) {
	for in, want := range map[string]string{
		"/dev/disk3s1s1": "disk3", "/dev/disk3s5": "disk3", "/dev/disk12s2": "disk12",
		"/dev/disk": "", "//alice@example.com/share": "", "map auto_home": "",
	} {
		if got := wholeDisk(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}
