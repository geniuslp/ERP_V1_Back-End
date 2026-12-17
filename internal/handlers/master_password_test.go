package handlers

import "testing"

func TestIsMasterPassword(t *testing.T) {
	const master = "test-only-master-value"
	cases := []struct {
		master, given string
		want          bool
	}{
		{master, master, true},
		{master, master + "x", false},
		{master, "", false},
		{"", "", false},
		{"short", "short", false},
	}
	for _, c := range cases {
		if got := isMasterPassword(c.master, c.given); got != c.want {
			t.Errorf("isMasterPassword(%q, %q) = %v, want %v", c.master, c.given, got, c.want)
		}
	}
}
