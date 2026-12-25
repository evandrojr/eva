package server

// Ligações da emergência: o celular liga, em sequência, para os contatos de
// help.json (emergency_contacts) até alguém atender. Cada ligação é avisada
// no Telegram. O Termux:API não desliga nem detecta "atendeu" ao vivo: o
// resultado vem do registro de chamadas (termux-call-log) quando a ligação
// termina (duração > 0 = atendeu): a próxima só é discada depois que a
// anterior termina (a operadora encerra a não atendida em ~30-60 s). Caixa
// postal conta como atendida.

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/eva/agent/internal/help"
)

const (
	// Sem registro da ligação depois disso, ela ainda está em curso: alguém
	// atendeu e está falando.
	defaultCallMaxWait = 3 * time.Minute
	callLogPoll        = 3 * time.Second
)

type callResult int

const (
	callResFailed     callResult = iota // não discou
	callResNoAnswer                     // terminou sem atender
	callResAnswered                     // atendeu (duração > 0)
	callResInProgress                   // ainda em curso depois do tempo máximo
)

// emergencyContacts devolve os contatos de help.json; sem eles, o
// recipient_phone sozinho.
func emergencyContacts(cfg help.Config) []help.EmergencyContact {
	if len(cfg.EmergencyContacts) > 0 {
		return cfg.EmergencyContacts
	}
	if cfg.RecipientPhone != "" {
		return []help.EmergencyContact{{Name: "filho", Phone: cfg.RecipientPhone}}
	}
	return nil
}

// phoneDigits deixa só os dígitos; os 8 últimos identificam o número no
// registro de chamadas (que pode vir com ou sem +55 e DDD).
func phoneDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func samePhone(a, b string) bool {
	a, b = phoneDigits(a), phoneDigits(b)
	if len(a) < 8 || len(b) < 8 {
		return false
	}
	return a[len(a)-8:] == b[len(b)-8:]
}

// maskPhone mostra só os 4 últimos dígitos (log e Telegram).
func maskPhone(p string) string {
	d := phoneDigits(p)
	if len(d) <= 4 {
		return d
	}
	return "…" + d[len(d)-4:]
}

// callContacts liga para cada contato confirmado, um de cada vez, até um
// atender ou o Júnior responder o pedido no Telegram.
func (m *helpManager) callContacts(cfg help.Config, e HelpLogEntry) {
	contacts := emergencyContacts(cfg)
	if len(contacts) == 0 {
		m.event(e.ID, "falhou", "ligação: nenhum contato (emergency_contacts ou recipient_phone em help.json)")
		return
	}
	if !m.has("termux-telephony-call") {
		m.event(e.ID, "falhou", "ligação indisponível (sem termux-telephony-call)")
		m.notifyTG(cfg, "EVA: não consegui ligar para ninguém (termux-telephony-call indisponível).")
		return
	}
	for i, c := range contacts {
		name := c.Name
		if name == "" {
			name = "contato " + fmt.Sprint(i+1)
		}
		if c.Pending || phoneDigits(c.Phone) == "" {
			m.event(e.ID, "", "não liguei para "+name+": número pendente de confirmação")
			continue
		}
		if x, ok := m.entry(e.ID); ok && x.AckedAt != "" {
			m.event(e.ID, "", "Júnior já respondeu: parei as ligações")
			return
		}
		res, dur := m.callOne(e, c.Phone)
		switch res {
		case callResFailed:
			m.notifyTG(cfg, "EVA: tentei ligar para "+name+" ("+maskPhone(c.Phone)+"), mas a ligação não saiu.")
			continue
		case callResAnswered:
			m.event(e.ID, "fallback_celular", "ligação: "+name+" atendeu ("+dur+")")
			m.notifyTG(cfg, "EVA: liguei para "+name+" ("+maskPhone(c.Phone)+"): atendeu, "+dur+". Pode ter sido a caixa postal.")
			return
		case callResInProgress:
			m.event(e.ID, "fallback_celular", "ligação: "+name+" em curso (atendeu)")
			m.notifyTG(cfg, "EVA: liguei para "+name+" ("+maskPhone(c.Phone)+"): a ligação está em curso.")
			return
		default:
			m.event(e.ID, "fallback_celular", "ligação: "+name+" não atendeu")
			next := ""
			if i+1 < len(contacts) {
				next = " Ligando para o próximo."
			}
			m.notifyTG(cfg, "EVA: liguei para "+name+" ("+maskPhone(c.Phone)+"): não atendeu."+next)
		}
	}
	m.event(e.ID, "", "ligações: ninguém atendeu")
}

// callOne disca e espera a ligação terminar no registro de chamadas.
func (m *helpManager) callOne(e HelpLogEntry, phone string) (callResult, string) {
	start := m.now()
	if out, err := m.run(30*time.Second, "termux-telephony-call", phone); err != nil {
		m.event(e.ID, "", "ligação para "+maskPhone(phone)+" falhou: "+err.Error()+" "+strings.TrimSpace(string(out)))
		return callResFailed, ""
	}
	m.event(e.ID, "fallback_celular", "ligando para "+maskPhone(phone))
	maxWait := m.callMaxWait
	if maxWait == 0 {
		maxWait = defaultCallMaxWait
	}
	poll := m.callPoll
	if poll == 0 {
		poll = callLogPoll
	}
	deadline := time.Now().Add(maxWait)
	for time.Now().Before(deadline) {
		time.Sleep(poll)
		if ce, ok := m.lastCall(phone, start); ok {
			if ce.secs > 0 {
				return callResAnswered, ce.dur
			}
			return callResNoAnswer, ce.dur
		}
	}
	return callResInProgress, ""
}

type callLogEntry struct {
	secs int
	dur  string
}

// lastCall acha no registro a ligação feita para phone a partir de start.
func (m *helpManager) lastCall(phone string, start time.Time) (callLogEntry, bool) {
	out, err := m.run(15*time.Second, "termux-call-log", "-l", "10")
	if err != nil {
		return callLogEntry{}, false
	}
	var list []struct {
		Phone    string `json:"phone_number"`
		Type     string `json:"type"`
		Date     string `json:"date"`
		Duration string `json:"duration"`
	}
	if json.Unmarshal(out, &list) != nil {
		return callLogEntry{}, false
	}
	for _, c := range list {
		if c.Type != "OUTGOING" || !samePhone(c.Phone, phone) {
			continue
		}
		t, err := time.ParseInLocation("2006-01-02 15:04:05", c.Date, phoneZone())
		if err != nil || t.Before(start.Add(-5*time.Second)) {
			continue
		}
		return callLogEntry{secs: durationSecs(c.Duration), dur: c.Duration}, true
	}
	return callLogEntry{}, false
}

// durationSecs lê "MM:SS" ou "HH:MM:SS".
func durationSecs(s string) int {
	n := 0
	for _, p := range strings.Split(strings.TrimSpace(s), ":") {
		var v int
		if _, err := fmt.Sscan(p, &v); err != nil {
			return 0
		}
		n = n*60 + v
	}
	return n
}

// notifyTG avisa o Júnior no Telegram (melhor esforço).
func (m *helpManager) notifyTG(cfg help.Config, text string) {
	if sd, chat := m.telegram(cfg); sd != nil {
		sd.SendMessage(chat, text)
	}
}
