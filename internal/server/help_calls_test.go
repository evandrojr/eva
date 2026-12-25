package server

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eva/agent/internal/help"
)

// fakePhone simula termux-telephony-call e termux-call-log: cada número tem
// a duração com que a ligação termina ("00:00" = não atendeu).
type fakePhone struct {
	mu     sync.Mutex
	result map[string]string // dígitos -> duração
	calls  []string
	log    []string // JSON das entradas
}

func (f *fakePhone) run(_ time.Duration, name string, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch name {
	case "termux-telephony-call":
		n := args[0]
		f.calls = append(f.calls, n)
		if d, ok := f.result[phoneDigits(n)]; ok {
			f.log = append([]string{fmt.Sprintf(`{"phone_number":"%s","type":"OUTGOING","date":"%s","duration":"%s"}`,
				n, time.Now().In(phoneZone()).Format("2006-01-02 15:04:05"), d)}, f.log...)
		}
	case "termux-call-log":
		return []byte("[" + strings.Join(f.log, ",") + "]"), nil
	}
	return nil, nil
}

func (f *fakePhone) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

var tresContatos = []help.EmergencyContact{
	{Name: "Evandro", Phone: "+5571900000001"},
	{Name: "Ana Paula", Phone: "7190000002", Pending: true},
	{Name: "Amanda", Phone: "+5571900000003"},
}

func tgHas(tg *fakeTG, sub string) bool {
	tg.mu.Lock()
	defer tg.mu.Unlock()
	for _, o := range tg.ops {
		if strings.Contains(o, sub) {
			return true
		}
	}
	return false
}

func TestLigacoesEmSequenciaPulaPendente(t *testing.T) {
	m, _, _, tg := newTestHelp(t, nil, help.Config{RecipientPhone: "+5571900000001", EmergencyContacts: tresContatos})
	fp := &fakePhone{result: map[string]string{"5571900000001": "00:00", "5571900000003": "00:15"}}
	m.run = fp.run
	m.HandleUtterance(ctxWithAudio(), "socorro")
	waitFor(t, "Amanda atendeu", func() bool { return tgHas(tg, "Amanda (…0003): atendeu") })
	got := fp.called()
	if len(got) != 2 || got[0] != "+5571900000001" || got[1] != "+5571900000003" {
		t.Fatalf("ligações = %v", got)
	}
	if !tgHas(tg, "Evandro (…0001): não atendeu. Ligando para o próximo.") {
		t.Errorf("faltou aviso do Evandro: %v", tg.ops)
	}
	waitFor(t, "evento pendente", func() bool {
		return strings.Contains(strings.Join(statusOf(m, 0).Events, "|"), "Ana Paula: número pendente de confirmação")
	})
}

func TestLigacoesParaNoPrimeiroQueAtende(t *testing.T) {
	m, _, _, tg := newTestHelp(t, nil, help.Config{RecipientPhone: "+5571900000001", EmergencyContacts: tresContatos})
	fp := &fakePhone{result: map[string]string{"5571900000001": "00:42"}}
	m.run = fp.run
	m.HandleUtterance(ctxWithAudio(), "caí")
	waitFor(t, "Evandro atendeu", func() bool { return tgHas(tg, "Evandro (…0001): atendeu, 00:42") })
	time.Sleep(50 * time.Millisecond)
	if got := fp.called(); len(got) != 1 {
		t.Fatalf("ligações = %v", got)
	}
}

func TestLigacaoEmCursoNaoLigaParaOutro(t *testing.T) {
	m, _, _, tg := newTestHelp(t, nil, help.Config{RecipientPhone: "+5571900000001", EmergencyContacts: tresContatos})
	fp := &fakePhone{result: map[string]string{}} // sem registro: ainda falando
	m.run = fp.run
	m.HandleUtterance(ctxWithAudio(), "socorro")
	waitFor(t, "em curso", func() bool { return tgHas(tg, "está em curso") })
	if got := fp.called(); len(got) != 1 {
		t.Fatalf("ligações = %v", got)
	}
}

func TestLigacaoSemContatosUsaRecipientPhone(t *testing.T) {
	m, _, _, _ := newTestHelp(t, nil, help.Config{RecipientPhone: "+5571900000001"})
	fp := &fakePhone{result: map[string]string{"5571900000001": "00:05"}}
	m.run = fp.run
	m.HandleUtterance(ctxWithAudio(), "socorro")
	waitFor(t, "ligou", func() bool { return len(fp.called()) == 1 })
}

func TestRegistroDeChamadas(t *testing.T) {
	if !samePhone("+55 71 98286-4766", "71982864766") || samePhone("123", "123") {
		t.Error("samePhone")
	}
	if durationSecs("01:05") != 65 || durationSecs("1:00:00") != 3600 || durationSecs("x") != 0 {
		t.Error("durationSecs")
	}
	if maskPhone("+5571982864766") != "…4766" {
		t.Error(maskPhone("+5571982864766"))
	}
}

func TestTelegramTokenSoDoHelpJSON(t *testing.T) {
	t.Setenv("HOME", t.TempDir()) // sem telegram.json: o bot não sobe
	if sd, _ := defaultTelegramSender(help.Config{TelegramChatID: jrChat}); sd != nil {
		t.Fatal("sem token não há remetente")
	}
	sd, chat := defaultTelegramSender(help.Config{TelegramChatID: jrChat, TelegramToken: "123:abc"})
	if sd == nil || chat != jrChat {
		t.Fatalf("sd=%v chat=%d", sd, chat)
	}
}
