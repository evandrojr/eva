package server

// Pedido de ajuda da dona Zete ao filho (Júnior) pelo Matrix/Element.
//
// Fluxo determinístico, sem LLM decidindo emergência:
//
//	"Oi Eva" + gatilho -> help.Classify (palavras-chave)
//	RECADO     -> repete em voz alta, envia só após "sim"/"pode mandar"
//	AJUDA      -> envia na hora; sem resposta em 5 min, chama
//	EMERGÊNCIA -> envia na hora e chama (m.call.invite)
//	chamada sem resposta em 60 s -> m.call.hangup + ligação e SMS do celular
//
// Sem Matrix (ou sem internet) o caminho de emergência vai direto para a
// ligação e o SMS do celular (termux-telephony-call / termux-sms-send).
// O 192 NÃO é acionado no dia 1 (campo emergency_192 reservado, ignorado).
//
// Configuração: ~/.eva/matrix.json (600). Log: ~/.eva/help_log.json.

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/eva/agent/internal/help"
	"github.com/evandrojr/vox/listener"
)

const (
	helpLogMax          = 300
	helpConfirmTTL      = 90 * time.Second
	helpFollowUp        = 10 * time.Second
	helpMaxFollowUps    = 3
	helpMaxReplyAge     = 30 * time.Minute
	helpResumeMaxAge    = 30 * time.Minute
	defaultAjudaEscalte = 5 * time.Minute
	defaultCallTimeout  = 60 * time.Second
	defaultDedupe       = 2 * time.Minute
)

// HelpLogEntry é uma linha de ~/.eva/help_log.json.
type HelpLogEntry struct {
	ID         string   `json:"id"`
	Level      string   `json:"level"`
	Transcript string   `json:"transcript"`
	Origin     string   `json:"origin"`
	Battery    string   `json:"battery,omitempty"`
	SentAt     string   `json:"sent_at"`
	Status     string   `json:"status"` // iniciado | enviado | aguardando_resposta | respondido | chamada_atendida | fallback_celular | falhou | duplicado | cancelado
	Events     []string `json:"events,omitempty"`
	CallID     string   `json:"call_id,omitempty"`
	AckedAt    string   `json:"acked_at,omitempty"`
	Reply      string   `json:"reply,omitempty"`
	EscalateAt string   `json:"escalate_at,omitempty"`
}

type pendingRecado struct {
	text      string
	pcm       []int16
	rate      int
	createdAt time.Time
	stays     int
}

type helpManager struct {
	mu      sync.Mutex // estado em memória e log
	cfg     help.Config
	client  *help.Client
	pending *pendingRecado
	recent  map[string]time.Time
	acks    map[string]chan string // id -> canal fechado/preenchido no ack ("respondido"|"atendida"|"recusada")
	callIDs map[string]string      // call_id -> id do pedido
	seen    map[string]bool        // event_ids já tratados
	lastWak time.Time

	listenCancel context.CancelFunc
	listenCfg    help.Config

	// Substituíveis nos testes.
	now        func() time.Time
	run        func(timeout time.Duration, name string, args ...string) ([]byte, error)
	speak      func(text string)
	beep       func()
	has        func(string) bool
	logPath    string
	cfgPath    string
	statePath  string
	ajudaWait  time.Duration // 0 = config/padrão
	callWait   time.Duration
	dedupeWait time.Duration
}

var theHelp = newHelpManager()

func newHelpManager() *helpManager {
	home, _ := os.UserHomeDir()
	m := &helpManager{
		recent:    map[string]time.Time{},
		acks:      map[string]chan string{},
		callIDs:   map[string]string{},
		seen:      map[string]bool{},
		now:       time.Now,
		run:       helpRun,
		speak:     helpSpeak,
		beep:      helpBeep,
		has:       hasCmd,
		logPath:   filepath.Join(home, ".eva", "help_log.json"),
		cfgPath:   help.ConfigPath(),
		statePath: filepath.Join(home, ".eva", "matrix_state.json"),
	}
	return m
}

func helpRun(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, name, args...)
	c.Env = desktopEnviron()
	return c.CombinedOutput()
}

// ── Configuração ────────────────────────────────────────────────────────────

// reload relê o matrix.json e recria o cliente se mudou.
func (m *helpManager) reload() help.Config {
	cfg, err := help.LoadConfig(m.cfgPath)
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("[HELP] %v", err)
		}
		m.cfg, m.client = help.Config{}, nil
		return m.cfg
	}
	if cfg.Emergency192 {
		log.Printf("[HELP] emergency_192=true ignorado: o dia 1 não liga para o 192")
	}
	if m.client == nil || !reflect.DeepEqual(cfg, m.cfg) {
		// O token obtido por senha é gravado de volta pelo cliente; relido aqui.
		m.client = help.NewClient(cfg, m.cfgPath, m.statePath)
	}
	m.cfg = cfg
	return cfg
}

func (m *helpManager) config() (help.Config, *help.Client) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg, m.client
}

func orDur(sec int, override, def time.Duration) time.Duration {
	if override > 0 {
		return override
	}
	if sec > 0 {
		return time.Duration(sec) * time.Second
	}
	return def
}

func (m *helpManager) ajudaEscalate(c help.Config) time.Duration {
	return orDur(c.AjudaEscalateSec, m.ajudaWait, defaultAjudaEscalte)
}
func (m *helpManager) callTimeout(c help.Config) time.Duration {
	return orDur(c.CallTimeoutSec, m.callWait, defaultCallTimeout)
}
func (m *helpManager) dedupe(c help.Config) time.Duration {
	return orDur(c.DedupeSec, m.dedupeWait, defaultDedupe)
}

// canNotify diz se existe algum canal para avisar o filho.
func canNotify(c help.Config) bool {
	return c.MatrixReady() || (!c.Disabled && c.RecipientPhone != "")
}

// ── Log ─────────────────────────────────────────────────────────────────────

func (m *helpManager) loadLogLocked() []HelpLogEntry {
	data, err := os.ReadFile(m.logPath)
	if err != nil {
		return nil
	}
	var e []HelpLogEntry
	json.Unmarshal(data, &e)
	return e
}

func (m *helpManager) updateLog(fn func([]HelpLogEntry) []HelpLogEntry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	es := fn(m.loadLogLocked())
	if len(es) > helpLogMax {
		es = es[len(es)-helpLogMax:]
	}
	data, _ := json.MarshalIndent(es, "", "  ")
	os.MkdirAll(filepath.Dir(m.logPath), 0o700)
	os.WriteFile(m.logPath, data, 0o600)
}

func (m *helpManager) patch(id string, fn func(*HelpLogEntry)) {
	m.updateLog(func(es []HelpLogEntry) []HelpLogEntry {
		for i := len(es) - 1; i >= 0; i-- {
			if es[i].ID == id {
				fn(&es[i])
				break
			}
		}
		return es
	})
}

func (m *helpManager) event(id, status, msg string) {
	at := m.now().Format("15:04:05")
	log.Printf("[HELP] %s %s: %s", id, status, msg)
	m.patch(id, func(e *HelpLogEntry) {
		if status != "" {
			e.Status = status
		}
		if msg != "" {
			e.Events = append(e.Events, at+" "+msg)
		}
	})
}

func (m *helpManager) entry(id string) (HelpLogEntry, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	es := m.loadLogLocked()
	for i := len(es) - 1; i >= 0; i-- {
		if es[i].ID == id {
			return es[i], true
		}
	}
	return HelpLogEntry{}, false
}

// ── Voz: recebe a fala já sem a palavra de ativação ─────────────────────────

func (m *helpManager) markWake() {
	m.mu.Lock()
	m.lastWak = m.now()
	m.mu.Unlock()
}

// stayAwake diz ao ouvido para seguir aberto depois do "Posso mandar?".
func (m *helpManager) stayAwake() time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.pending
	if p == nil || m.now().Sub(p.createdAt) > helpConfirmTTL || p.stays >= helpMaxFollowUps {
		return 0
	}
	p.stays++
	return helpFollowUp
}

// HandleUtterance trata a fala. handled=false: segue para o agente. reply
// vazio com handled=true: ignorar em silêncio. O áudio vem do contexto.
func (m *helpManager) HandleUtterance(ctx context.Context, text string) (reply string, handled bool) {
	cfg := m.reload()
	if cfg.Disabled {
		return "", false
	}
	var pcm []int16
	rate := 16000
	if u, ok := listener.UtteranceFrom(ctx); ok {
		pcm, rate = u.PCM, u.Format.SampleRate
	}

	m.mu.Lock()
	p := m.pending
	if p != nil && m.now().Sub(p.createdAt) > helpConfirmTTL {
		m.pending, p = nil, nil
	}
	fresh := p != nil && m.lastWak.After(p.createdAt)
	m.mu.Unlock()

	if p != nil {
		switch help.ParseConfirm(text) {
		case help.ConfirmYes:
			m.clearPending()
			if !canNotify(cfg) {
				return "Não consegui avisar seu filho. Ligue para ele.", true
			}
			m.submit(help.LevelRecado, p.text, p.pcm, p.rate)
			return "Pronto, avisei seu filho.", true
		case help.ConfirmNo:
			m.clearPending()
			m.logCancelled(p.text)
			return "Tudo bem, não mandei.", true
		}
		if !fresh {
			// Seguimento sem nova chamada: só sim/não valem (evita eco do EVA).
			return "", true
		}
		m.clearPending()
		m.logCancelled(p.text)
	}

	res := help.Classify(text)
	switch res.Level {
	case help.LevelNone:
		return "", false
	case help.LevelRecado:
		if res.Message == "" {
			return "Não entendi o recado. Diga de novo: Oi Eva, fala com meu filho, e o recado.", true
		}
		if !canNotify(cfg) {
			return "Não consegui avisar seu filho. Ligue para ele.", true
		}
		m.mu.Lock()
		m.pending = &pendingRecado{text: res.Message, pcm: pcm, rate: rate, createdAt: m.now()}
		m.mu.Unlock()
		return "Vou mandar para o seu filho: " + res.Message + ". Posso mandar?", true
	default:
		if !canNotify(cfg) {
			return "Não consegui avisar seu filho. Ligue para ele ou para o um nove dois.", true
		}
		m.submit(res.Level, text, pcm, rate)
		return "Já avisei seu filho.", true
	}
}

func (m *helpManager) clearPending() {
	m.mu.Lock()
	m.pending = nil
	m.mu.Unlock()
}

func (m *helpManager) logCancelled(text string) {
	id := m.newID()
	m.updateLog(func(es []HelpLogEntry) []HelpLogEntry {
		return append(es, HelpLogEntry{ID: id, Level: string(help.LevelRecado), Transcript: text,
			SentAt: m.now().Format(time.RFC3339), Status: "cancelado", Events: []string{"ela cancelou antes de enviar"}})
	})
}

func (m *helpManager) newID() string {
	return fmt.Sprintf("help-%s-%03d", m.now().Format("20060102-150405"), m.now().Nanosecond()/1e6)
}

// ── Envio ───────────────────────────────────────────────────────────────────

// submit registra e dispara a entrega em segundo plano.
func (m *helpManager) submit(level help.Level, transcript string, pcm []int16, rate int) {
	cfg := m.reload()
	key := string(level) + "|" + help.Normalize(transcript)
	now := m.now()

	m.mu.Lock()
	dup := false
	if t, ok := m.recent[key]; ok && now.Sub(t) < m.dedupe(cfg) {
		dup = true
	} else {
		m.recent[key] = now
	}
	for k, t := range m.recent {
		if now.Sub(t) > 10*time.Minute {
			delete(m.recent, k)
		}
	}
	m.mu.Unlock()

	id := m.newID()
	e := HelpLogEntry{
		ID: id, Level: string(level), Transcript: transcript,
		Origin: originName(cfg), Battery: batteryText(m.run),
		SentAt: now.Format(time.RFC3339), Status: "iniciado",
	}
	if dup {
		e.Status = "duplicado"
		e.Events = []string{"mesmo pedido em menos de " + m.dedupe(cfg).String() + ": não reenviado"}
		m.updateLog(func(es []HelpLogEntry) []HelpLogEntry { return append(es, e) })
		return
	}
	m.updateLog(func(es []HelpLogEntry) []HelpLogEntry { return append(es, e) })
	ack := make(chan string, 1)
	m.mu.Lock()
	m.acks[id] = ack
	m.mu.Unlock()
	go m.deliver(e, level, pcm, rate, ack)
}

func originName(c help.Config) string {
	if c.DeviceName != "" {
		return c.DeviceName
	}
	h, _ := os.Hostname()
	if h == "" {
		h = "desconhecido"
	}
	return h
}

// batteryText lê a bateria pelo termux-battery-status ou por /sys.
func batteryText(run func(time.Duration, string, ...string) ([]byte, error)) string {
	if hasCmd("termux-battery-status") {
		if out, err := run(10*time.Second, "termux-battery-status"); err == nil {
			var b struct {
				Percentage int    `json:"percentage"`
				Status     string `json:"status"`
			}
			if json.Unmarshal(out, &b) == nil {
				st := map[string]string{"CHARGING": "carregando", "DISCHARGING": "na bateria", "FULL": "cheia", "NOT_CHARGING": "sem carregar"}[b.Status]
				if st == "" {
					st = strings.ToLower(b.Status)
				}
				return fmt.Sprintf("%d%% (%s)", b.Percentage, st)
			}
		}
	}
	if m, _ := filepath.Glob("/sys/class/power_supply/BAT*/capacity"); len(m) > 0 {
		if data, err := os.ReadFile(m[0]); err == nil {
			return strings.TrimSpace(string(data)) + "%"
		}
	}
	return "indisponível"
}

func helpMessageText(e HelpLogEntry, at time.Time) string {
	level := help.Level(e.Level)
	title := "EVA: pedido de ajuda da dona Zete"
	if level == help.LevelRecado {
		title = "EVA: recado da dona Zete"
	}
	return strings.Join([]string{
		title,
		"Nível: " + level.Label(),
		"Ela disse: " + e.Transcript,
		"Hora: " + at.Format("02/01/2006 15:04:05"),
		"Bateria: " + e.Battery,
		"Aparelho: " + e.Origin,
		"Para responder, escreva nesta sala: o EVA lê em voz alta para ela.",
	}, "\n")
}

// deliver executa o fluxo de um pedido. Roda em goroutine.
func (m *helpManager) deliver(e HelpLogEntry, level help.Level, pcm []int16, rate int, ack chan string) {
	defer func() {
		m.mu.Lock()
		delete(m.acks, e.ID)
		m.mu.Unlock()
	}()
	cfg, cl := m.config()
	sentAt, _ := time.Parse(time.RFC3339, e.SentAt)
	text := helpMessageText(e, sentAt)

	// 1. Mensagem (e áudio) no Matrix. Na emergência, espera pouco: sem
	// internet o celular entra logo em ação.
	matrixOK := false
	var room string
	if cfg.MatrixReady() && cl != nil {
		limit := 30 * time.Second
		if level == help.LevelEmergency {
			limit = 10 * time.Second
		}
		ctx, cancel := context.WithTimeout(context.Background(), limit)
		r, err := cl.RoomID(ctx)
		if err == nil {
			_, err = cl.SendText(ctx, r, text)
		}
		cancel()
		if err != nil {
			m.event(e.ID, "", "Matrix: texto falhou: "+err.Error())
		} else {
			matrixOK, room = true, r
			m.event(e.ID, "enviado", "Matrix: texto enviado")
		}
		if matrixOK && len(pcm) > 0 {
			actx, acancel := context.WithTimeout(context.Background(), 60*time.Second)
			wav := help.PCMToWAV(pcm, rate)
			_, aerr := cl.SendAudio(actx, r, "pedido-"+e.ID+".wav", "audio/wav", wav, help.PCMDuration(pcm, rate))
			acancel()
			if aerr != nil {
				m.event(e.ID, "", "Matrix: áudio falhou: "+aerr.Error())
			} else {
				m.event(e.ID, "", "Matrix: áudio enviado")
			}
		}
	} else {
		m.event(e.ID, "", "Matrix não configurado")
	}

	// 2. Reserva imediata quando o Matrix não entregou.
	switch level {
	case help.LevelEmergency:
		if !matrixOK {
			m.phoneFallback(cfg, e, true)
			return
		}
	case help.LevelAjuda, help.LevelRecado:
		if !matrixOK {
			m.phoneFallback(cfg, e, false) // só SMS
		}
	}
	if level == help.LevelRecado {
		return
	}

	// 3. AJUDA espera a resposta antes de chamar.
	if level == help.LevelAjuda {
		wait := m.ajudaEscalate(cfg)
		m.patch(e.ID, func(x *HelpLogEntry) {
			x.Status = "aguardando_resposta"
			x.EscalateAt = m.now().Add(wait).Format(time.RFC3339)
		})
		select {
		case how := <-ack:
			m.event(e.ID, "respondido", "Júnior respondeu ("+how+")")
			return
		case <-time.After(wait):
			m.event(e.ID, "", "sem resposta em "+wait.String()+": chamando")
		}
	}

	// 4. Chamada 1:1 pelo Element; sem Matrix, direto o telefone.
	m.callStage(cfg, cl, room, matrixOK, e, ack)
}

// callStage toca o Element e, sem atendimento no prazo, usa o celular.
func (m *helpManager) callStage(cfg help.Config, cl *help.Client, room string, matrixOK bool, e HelpLogEntry, ack chan string) {
	if !matrixOK || cl == nil {
		if room == "" && cfg.MatrixReady() && cl != nil {
			// Ajuda: o Matrix pode ter voltado depois do primeiro envio.
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			r, err := cl.RoomID(ctx)
			cancel()
			if err == nil {
				room, matrixOK = r, true
			}
		}
		if !matrixOK {
			m.phoneFallback(cfg, e, true)
			return
		}
	}
	timeout := m.callTimeout(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	callID, err := cl.CallInvite(ctx, room, timeout)
	cancel()
	if err != nil {
		m.event(e.ID, "", "Matrix: chamada falhou: "+err.Error())
		m.phoneFallback(cfg, e, true)
		return
	}
	m.mu.Lock()
	m.callIDs[callID] = e.ID
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.callIDs, callID)
		m.mu.Unlock()
	}()
	m.patch(e.ID, func(x *HelpLogEntry) { x.CallID = callID })
	m.event(e.ID, "aguardando_resposta", "Matrix: chamada tocando ("+callID+")")

	select {
	case how := <-ack:
		switch how {
		case "recusada":
			m.event(e.ID, "", "chamada recusada pelo Júnior: usando o celular")
			m.hangup(cl, room, callID, e.ID, "user_busy")
			m.phoneFallback(cfg, e, true)
		case "atendida":
			m.event(e.ID, "chamada_atendida", "Júnior atendeu a chamada")
		default:
			m.event(e.ID, "respondido", "Júnior respondeu por mensagem")
			m.hangup(cl, room, callID, e.ID, "user_hangup")
		}
	case <-time.After(timeout):
		m.event(e.ID, "", "chamada sem resposta em "+timeout.String())
		m.hangup(cl, room, callID, e.ID, "invite_timeout")
		m.phoneFallback(cfg, e, true)
	}
}

func (m *helpManager) hangup(cl *help.Client, room, callID, id, reason string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := cl.CallHangup(ctx, room, callID, reason); err != nil {
		m.event(id, "", "Matrix: hangup falhou: "+err.Error())
	} else {
		m.event(id, "", "Matrix: hangup enviado ("+reason+")")
	}
}

// phoneFallback usa a rede do celular: SMS com a transcrição e, se call,
// a ligação. Nunca liga para o 192.
func (m *helpManager) phoneFallback(cfg help.Config, e HelpLogEntry, call bool) {
	if cfg.RecipientPhone == "" {
		m.event(e.ID, "falhou", "reserva do celular: recipient_phone não configurado")
		return
	}
	sentAt, _ := time.Parse(time.RFC3339, e.SentAt)
	sms := fmt.Sprintf("EVA %s da dona Zete (%s): %s. Bateria %s. Aparelho %s.",
		help.Level(e.Level).Label(), sentAt.Format("15:04"), e.Transcript, e.Battery, e.Origin)
	if m.has("termux-sms-send") {
		if out, err := m.run(30*time.Second, "termux-sms-send", "-n", cfg.RecipientPhone, sms); err != nil {
			m.event(e.ID, "", "SMS falhou: "+err.Error()+" "+strings.TrimSpace(string(out)))
		} else {
			m.event(e.ID, "fallback_celular", "SMS enviado")
		}
	} else {
		m.event(e.ID, "", "SMS indisponível (sem termux-sms-send)")
	}
	if call {
		if m.has("termux-telephony-call") {
			if out, err := m.run(30*time.Second, "termux-telephony-call", cfg.RecipientPhone); err != nil {
				m.event(e.ID, "falhou", "ligação falhou: "+err.Error()+" "+strings.TrimSpace(string(out)))
			} else {
				m.event(e.ID, "fallback_celular", "ligação feita")
			}
		} else {
			m.event(e.ID, "", "ligação indisponível (sem termux-telephony-call)")
		}
	}
}

// ── Resposta do Júnior ──────────────────────────────────────────────────────

// onEvent trata um evento da sala: texto lido em voz alta; atendimento ou
// recusa da chamada.
func (m *helpManager) onEvent(ev help.Event) {
	cfg, _ := m.config()
	if ev.Sender != cfg.Recipient {
		return
	}
	m.mu.Lock()
	if m.seen[ev.ID] {
		m.mu.Unlock()
		return
	}
	m.seen[ev.ID] = true
	if len(m.seen) > 500 {
		m.seen = map[string]bool{ev.ID: true}
	}
	m.mu.Unlock()

	switch ev.Type {
	case "m.call.answer":
		m.ackCall(ev.CallID, "atendida")
	case "m.call.reject", "m.call.hangup":
		m.ackCall(ev.CallID, "recusada")
	case "m.room.message":
		if ev.MsgType != "m.text" && ev.MsgType != "m.emote" {
			return
		}
		body := strings.TrimSpace(ev.Body)
		if body == "" {
			return
		}
		if ev.TS > 0 && m.now().Sub(time.UnixMilli(ev.TS)) > helpMaxReplyAge {
			log.Printf("[HELP] resposta antiga ignorada (%s)", body)
			return
		}
		m.ackAll("mensagem", body)
		go m.speakReply(body)
	}
}

func (m *helpManager) ackCall(callID, how string) {
	m.mu.Lock()
	id := m.callIDs[callID]
	ch := m.acks[id]
	m.mu.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- how:
	default:
	}
}

// ackAll confirma todos os pedidos em andamento (o Júnior respondeu).
func (m *helpManager) ackAll(how, reply string) {
	m.mu.Lock()
	chans := make(map[string]chan string, len(m.acks))
	for id, ch := range m.acks {
		chans[id] = ch
	}
	m.mu.Unlock()
	at := m.now().Format(time.RFC3339)
	for id, ch := range chans {
		select {
		case ch <- "mensagem":
		default:
		}
		m.patch(id, func(e *HelpLogEntry) { e.AckedAt = at; e.Reply = reply })
	}
	// Respostas sem pedido ativo também ficam registradas.
	if len(chans) == 0 {
		m.updateLog(func(es []HelpLogEntry) []HelpLogEntry {
			return append(es, HelpLogEntry{ID: m.newID(), Level: "resposta", Transcript: reply,
				SentAt: at, Status: "respondido", Reply: reply, AckedAt: at})
		})
	}
}

func (m *helpManager) speakReply(body string) {
	voiceMu.Lock()
	defer voiceMu.Unlock()
	m.beep()
	m.speak("Recado do Júnior: " + body)
}

// ── Voz do EVA (celular e notebook) ─────────────────────────────────────────

// helpSpeak fala com o termux-tts-speak no celular (volume em 80%) e com o
// TTS do EVA no notebook.
func helpSpeak(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if hasCmd("termux-tts-speak") {
		ensureSpeakVolume(minSpeakVolume)
		if out, err := helpRun(2*time.Minute, "termux-tts-speak", "-l", "pt", "-n", "BR", "-s", "MUSIC", text); err != nil {
			log.Printf("[HELP] termux-tts-speak: %v %s", err, strings.TrimSpace(string(out)))
		}
		return
	}
	speakVoice(text, loadVoiceSettings())
}

// helpBeep toca um bipe curto antes da leitura.
func helpBeep() {
	wav := earconWAV(880, 300, 0.6)
	f, err := os.CreateTemp("", "eva-bipe-*.wav")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	f.Write(wav)
	f.Close()
	ensureSpeakVolume(minSpeakVolume)
	for _, p := range [][]string{{"pw-play"}, {"paplay"}, {"aplay", "-q"}} {
		if hasCmd(p[0]) {
			runCmd(5*time.Second, p[0], append(p[1:], f.Name())...)
			return
		}
	}
	if hasCmd("termux-media-player") {
		runCmd(5*time.Second, "termux-media-player", "play", f.Name())
		time.Sleep(700 * time.Millisecond)
		runCmd(5*time.Second, "termux-media-player", "stop")
	}
}

// ── Ciclo de vida ───────────────────────────────────────────────────────────

// startHelp liga o ouvinte do Matrix (se configurado) e retoma AJUDAs
// pendentes de uma reinicialização. Chamado em goroutine.
func startHelp() {
	m := theHelp
	m.resume()
	for {
		m.syncListener()
		time.Sleep(30 * time.Second)
	}
}

func (m *helpManager) syncListener() {
	cfg := m.reload()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.listenCancel != nil && reflect.DeepEqual(cfg, m.listenCfg) {
		return
	}
	if m.listenCancel != nil {
		m.listenCancel()
		m.listenCancel = nil
	}
	if !cfg.MatrixReady() || m.client == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.listenCancel, m.listenCfg = cancel, cfg
	cl := m.client
	log.Printf("[HELP] ouvindo respostas de %s no Matrix (%s)", cfg.Recipient, cfg.Homeserver)
	go cl.Listen(ctx, m.onEvent)
}

// resume recoloca na fila as AJUDAs que estavam esperando resposta quando o
// EVA reiniciou (ainda dentro da janela).
func (m *helpManager) resume() {
	m.reload()
	m.mu.Lock()
	es := m.loadLogLocked()
	m.mu.Unlock()
	for _, e := range es {
		if e.Level != string(help.LevelAjuda) || e.Status != "aguardando_resposta" || e.EscalateAt == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339, e.EscalateAt)
		sent, err2 := time.Parse(time.RFC3339, e.SentAt)
		if err != nil || err2 != nil || m.now().Sub(sent) > helpResumeMaxAge {
			continue
		}
		wait := at.Sub(m.now())
		if wait < 0 {
			wait = 0
		}
		log.Printf("[HELP] retomando AJUDA %s (chama em %s)", e.ID, wait.Round(time.Second))
		ack := make(chan string, 1)
		m.mu.Lock()
		m.acks[e.ID] = ack
		m.mu.Unlock()
		go func(e HelpLogEntry) {
			defer func() {
				m.mu.Lock()
				delete(m.acks, e.ID)
				m.mu.Unlock()
			}()
			select {
			case how := <-ack:
				m.event(e.ID, "respondido", "Júnior respondeu ("+how+")")
			case <-time.After(wait):
				c, cl := m.config()
				m.event(e.ID, "", "retomada: sem resposta, chamando")
				m.callStage(c, cl, "", false, e, ack)
			}
		}(e)
	}
}

// ── HTTP ────────────────────────────────────────────────────────────────────

func registerHelpHandlers() {
	m := theHelp
	http.HandleFunc("/help/log", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		m.mu.Lock()
		es := m.loadLogLocked()
		m.mu.Unlock()
		if es == nil {
			es = []HelpLogEntry{}
		}
		json.NewEncoder(w).Encode(es)
	})
	http.HandleFunc("/help/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		cfg := m.reload()
		m.mu.Lock()
		listening := m.listenCancel != nil
		m.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{
			"config_present": cfg.Homeserver != "" || cfg.Recipient != "",
			"matrix_ready":   cfg.MatrixReady(),
			"phone_set":      cfg.RecipientPhone != "",
			"listening":      listening,
			"recipient":      cfg.Recipient,
			"homeserver":     cfg.Homeserver,
			"emergency_192":  false,
		})
	})
	// Teste de conexão: manda UMA mensagem de texto na sala. Não chama,
	// não manda SMS, não liga.
	http.HandleFunc("/help/test", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "POST" {
			http.Error(w, "method not allowed", 405)
			return
		}
		cfg := m.reload()
		_, cl := m.config()
		if !cfg.MatrixReady() || cl == nil {
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "matrix.json ausente ou incompleto"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		room, err := cl.RoomID(ctx)
		if err == nil {
			_, err = cl.SendText(ctx, room, "EVA: teste de conexão. Se você leu isto, o canal funciona. Responda aqui para ouvir a resposta no aparelho dela.")
		}
		if err != nil {
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "room_id": room})
	})
}

// helpVoiceHook é chamado por handleVoiceUtterance.
func helpVoiceHook(ctx context.Context, text string) (string, bool) {
	return theHelp.HandleUtterance(ctx, text)
}
