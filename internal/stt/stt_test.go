package stt

import "testing"

func TestNormalizeLanguage(t *testing.T) {
	tests := map[string]string{
		"pt-BR": "pt",
		"pt_BR": "pt",
		"pt":    "pt",
		"en-US": "en",
		"":      "pt",
	}
	for input, want := range tests {
		if got := NormalizeLanguage(input); got != want {
			t.Errorf("NormalizeLanguage(%q) = %q, want %q", input, got, want)
		}
	}
}
