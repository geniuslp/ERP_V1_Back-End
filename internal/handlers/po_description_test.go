package handlers

import (
	"strings"
	"testing"
)

func TestNormalizeDescription_CountsCharactersNotBytes(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{"thai at the limit", strings.Repeat("ก", poLineDescriptionMaxRunes), false},
		{"thai over the limit", strings.Repeat("ก", poLineDescriptionMaxRunes+1), true},
		{"ascii at the limit", strings.Repeat("a", poLineDescriptionMaxRunes), false},
		{"ascii over the limit", strings.Repeat("a", poLineDescriptionMaxRunes+1), true},
		// 1000 Thai characters = 3000 bytes; the old byte-based check rejected anything above ~333.
		{"1000 thai characters", strings.Repeat("ก", 1000), false},
	}
	for _, c := range cases {
		in := c.in
		got, err := normalizeDescription(&in)
		if (err != nil) != c.wantErr {
			t.Fatalf("%s: err=%v wantErr=%v", c.name, err, c.wantErr)
		}
		if !c.wantErr && (got == nil || *got != c.in) {
			t.Fatalf("%s: value changed or nil", c.name)
		}
	}
}

func TestNormalizeDescription_EmptyIsNil(t *testing.T) {
	blank := "   "
	got, err := normalizeDescription(&blank)
	if err != nil || got != nil {
		t.Fatalf("blank: got=%v err=%v, want nil,nil", got, err)
	}
}
