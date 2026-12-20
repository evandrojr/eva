package telegram

import "testing"

func TestParseSpeak(t *testing.T) {
	cases := []struct {
		in   string
		text string
		ok   bool
	}{
		{"/fale bom dia mamãe", "bom dia mamãe", true},
		{"/fale@EvaMaraBot oi", "oi", true},
		{"/fale", "", true},
		{"/fala oi mãe", "oi mãe", true},
		{"/faleconosco x", "", false},
		{"fale oi", "", false},
	}
	for _, c := range cases {
		text, ok := parseSpeak(c.in)
		if text != c.text || ok != c.ok {
			t.Errorf("parseSpeak(%q) = %q,%v; quer %q,%v", c.in, text, ok, c.text, c.ok)
		}
	}
}

func TestHandleFaleCaracteresInvisiveis(t *testing.T) {
	var spoken string
	h := NewCommandHandler(nil, []int64{1}, nil, nil)
	h.SetSpeakFn(func(s string) string { spoken = s; return "ok" })
	for _, in := range []string{"/fale\u00a0Boa noite", "\u200e/fale Boa noite", "/fale\u2009Boa noite", "\ufeff/fale  Boa noite "} {
		spoken = ""
		if got := h.Handle(1, 1, in); got != "ok" || spoken != "Boa noite" {
			t.Errorf("%q -> %q spoken %q", in, got, spoken)
		}
	}
}

func TestHandleFaleEAcesso(t *testing.T) {
	var spoken string
	h := NewCommandHandler(nil, []int64{1}, nil, nil)
	h.SetSpeakFn(func(s string) string { spoken = s; return "ok" })
	if got := h.Handle(1, 1, "/fale bom dia mamãe"); got != "ok" || spoken != "bom dia mamãe" {
		t.Errorf("got %q spoken %q", got, spoken)
	}
	spoken = ""
	if got := h.Handle(2, 2, "/fale oi"); spoken != "" || got == "ok" {
		t.Errorf("usuário não autorizado falou: %q %q", got, spoken)
	}
	if got := NewCommandHandler(nil, nil, nil, nil).Handle(1, 1, "/status"); got == "" || got[0] != 0xE2 {
		t.Errorf("lista vazia deveria negar: %q", got)
	}
}
