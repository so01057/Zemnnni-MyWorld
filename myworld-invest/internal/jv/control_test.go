package jv

import "testing"

func TestHasControl(t *testing.T) {
	for s, want := range map[string]bool{
		"":           false,
		"키움 연금 1":    false,
		"a\x00b":     true,
		"a\tb":       true,
		"a\nb":       true,
		"a\x1b[31m":  true,
		"a\x7f":      true,
		"a\u0085b":   true,
		"a\xffb":     true,
		"한글 ABC 😀 ½": false,
	} {
		if got := HasControl(s, false); got != want {
			t.Errorf("HasControl(%q, false) = %v", s, got)
		}
	}
	for s, want := range map[string]bool{"첫 줄\n둘째 줄\r\n": false, "a\tb": true, "a\x00\n": true} {
		if got := HasControl(s, true); got != want {
			t.Errorf("HasControl(%q, true) = %v", s, got)
		}
	}
}
