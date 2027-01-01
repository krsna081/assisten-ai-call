package main

import "testing"

func TestIsOwnerExactMatchOnly(t *testing.T) {
	AppConfig = &Config{Owners: []string{"+628123456789"}}
	cases := map[string]bool{
		"628123456789":                 true,
		"+628123456789":                true,
		"628123456789@s.whatsapp.net":  true,
		"628123456789:12@s.whatsapp":   true,
		"6281234567890":                false, // owner is a prefix of attacker
		"1628123456789":                false, // owner is a suffix of attacker
		"62812345678":                  false,
		"":                             false,
	}
	for sender, want := range cases {
		if got := IsOwner(sender); got != want {
			t.Errorf("IsOwner(%q) = %v, want %v", sender, got, want)
		}
	}
}

func TestNormalizePhone(t *testing.T) {
	if got := normalizePhone("+62 812-3456-789"); got != "628123456789" {
		t.Errorf("normalizePhone = %q", got)
	}
}
