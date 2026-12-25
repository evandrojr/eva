package telegram

import (
	"strings"
	"testing"
)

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

func TestHandleRemindersToggle(t *testing.T) {
	var calls []bool
	h := NewCommandHandler(nil, []int64{1}, nil, nil)
	h.SetRemindersFn(func(on bool) string {
		calls = append(calls, on)
		if on {
			return "ligados"
		}
		return "desligados"
	})

	if got := h.Handle(1, 1, "/lembretes-off"); got != "desligados" {
		t.Errorf("/lembretes-off: %q", got)
	}
	if got := h.Handle(1, 1, "/lembretes-on"); got != "ligados" {
		t.Errorf("/lembretes-on: %q", got)
	}
	if got := h.Handle(1, 1, "/lembretes-off@EvaMaraBot"); got != "desligados" {
		t.Errorf("/lembretes-off@Bot: %q", got)
	}
	if got := h.Handle(1, 1, "/lembretes-on@EvaMaraBot"); got != "ligados" {
		t.Errorf("/lembretes-on@Bot: %q", got)
	}
	want := []bool{false, true, false, true}
	if len(calls) != len(want) {
		t.Fatalf("chamadas: %v", calls)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Fatalf("chamadas: %v; quer %v", calls, want)
		}
	}

	if got := h.Handle(2, 2, "/lembretes-off"); got == "desligados" {
		t.Errorf("usuário não autorizado conseguiu desligar: %q", got)
	}
	off := NewCommandHandler(nil, []int64{1}, nil, nil)
	if got := off.Handle(1, 1, "/lembretes-off"); got != "Lembretes não disponível." {
		t.Errorf("sem função deveria avisar: %q", got)
	}
}

func TestHandleLocalizacao(t *testing.T) {
	var got []int64
	h := NewCommandHandler(nil, []int64{1}, nil, nil)
	h.SetLocationFn(func(chat int64) string { got = append(got, chat); return "" })
	for _, in := range []string{"/localizacao", "/loc", "/loc@EvaBot", "\u200e/localizacao"} {
		h.Handle(42, 1, in)
	}
	if len(got) != 4 || got[0] != 42 {
		t.Fatalf("got %v", got)
	}
	if r := h.Handle(42, 99, "/loc"); r != "⛔ Acesso negado." || len(got) != 4 {
		t.Errorf("usuário não autorizado: %q %v", r, got)
	}
	h.Handle(42, 1, "/locais") // não é /loc
	if len(got) != 4 {
		t.Error("/locais não deve acionar")
	}
}

func TestHandleLocalizacaoIndisponivel(t *testing.T) {
	h := NewCommandHandler(nil, []int64{1}, nil, nil)
	if r := h.Handle(1, 1, "/loc"); !strings.Contains(r, "não disponível") {
		t.Error(r)
	}
}
