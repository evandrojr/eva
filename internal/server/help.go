package server

// Pedido de ajuda da dona Zete ao filho (Júnior): Telegram mais a ligação
// comum do celular dela. Matrix é opcional.
//
// Fluxo determinístico, sem LLM decidindo emergência:
//
//	"Oi Eva" + gatilho -> help.Classify (palavras-chave)
//	RECADO     -> repete em voz alta, envia só após "sim"/"pode mandar"; só Telegram
//	AJUDA      -> Telegram na hora; sem resposta em 5 min, liga
//	EMERGÊNCIA -> Telegram na hora e, em seguida, liga
//	sem internet (Telegram e Matrix falharam) -> SMS; AJUDA e EMERGÊNCIA também ligam
//
// A resposta do Júnior no Telegram (texto ou áudio) enquanto há pedido aberto
// é lida em voz alta e cancela a escalada. O 192 NÃO é acionado no dia 1.
//
// Configuração: ~/.eva/help.json (600): recipient_phone, tempos, aparelho.
// Telegram: ~/.eva/telegram.json. Matrix opcional: ~/.eva/matrix.json.
// Log: ~/.eva/help_log.json.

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
	"sync/atomic"
	"time"

	"github.com/eva/agent/internal/help"
	"github.com/eva/agent/internal/telegram"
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
	// Cooldown de alerta: dois alertas do mesmo nível em menos de 60 s (a
	// mesma fala repetida ou re-transcrita) viram um só.
	alertCooldown = 60 * time.Second
	// Tempo máximo esperando o GPS; o alerta de texto sai antes, sem esperar.
	locationWait = 90 * time.Second
)

// Respostas calmas, faladas depois de avisar o filho.
const (
	replyEmergency = "Calma, dona Zete, estou aqui com a senhora. Já avisei seu filho agora mesmo. Se for algo grave, ligue para o SAMU, um nove dois."
	replyAjuda     = "Calma, já avisei seu filho. Se for algo grave, ligue para o SAMU, um nove dois."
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

type callTrack struct {
	id       string
	answered chan struct{}
}

type helpManager struct {
	mu          sync.Mutex // estado em memória e log
	cfg         help.Config
	client      *help.Client
	pending     *pendingRecado
	recent      map[string]time.Time
	acks        map[string]chan string // id -> canal preenchido quando o Júnior responde
	seen        map[string]bool        // event_ids já tratados
	activeCalls map[string]*callTrack  // chamadas 1:1 em andamento, por call_id
	lastWak     time.Time
	idSeq       atomic.Int64 // sem m.mu: newID é chamado dentro de updateLog

	listenCancel context.CancelFunc
	listenCfg    help.Config

	// Substituíveis nos testes.
	now        func() time.Time
	run        func(timeout time.Duration, name string, args ...string) ([]byte, error)
	speak      func(text string)
	beep       func()
	has        func(string) bool
	logPath    string
	cfgPath    string // matrix.json (opcional)
	helpPath   string // help.json
	statePath  string
	warnedPerm bool

	// Telegram: devolve o remetente e o chat do Júnior (nil se não configurado).
	telegram   func(cfg help.Config) (tgSender, int64)
	encodeOgg  func(pcm []int16, rate int) ([]byte, error)
	transcribe func(ogg []byte) (string, error)
	ajudaWait  time.Duration // 0 = config/padrão
	callWait   time.Duration
	dedupeWait time.Duration

	// locate devolve a posição do celular (GPS, rede ou último local).
	locate func() (*phoneLocation, error)

	callPoll    time.Duration // 0 = callLogPoll
	callMaxWait time.Duration // 0 = defaultCallMaxWait
}

// tgLocator é implementado por quem envia o pin nativo de localização
// (telegram.Bot).
type tgLocator interface {
	SendLocation(chatID int64, lat, lon, accuracy float64) error
}

var theHelp = newHelpManager()

func newHelpManager() *helpManager {
	home, _ := os.UserHomeDir()
	m := &helpManager{
		recent:      map[string]time.Time{},
		acks:        map[string]chan string{},
		seen:        map[string]bool{},
		activeCalls: map[string]*callTrack{},
		now:         time.Now,
		run:         helpRun,
		speak:       helpSpeak,
		beep:        helpBeep,
		has:         hasCmd,
		logPath:     filepath.Join(home, ".eva", "help_log.json"),
		cfgPath:     help.ConfigPath(),
		helpPath:    help.HelpConfigPath(),
		telegram:    defaultTelegramSender,
		encodeOgg:   encodeOggOpus,
		transcribe:  transcribeOgg,
		statePath:   filepath.Join(home, ".eva", "matrix_state.json"),
	}
	m.locate = func() (*phoneLocation, error) { return getPhoneLocation(execLocationRunner, m.now) }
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

// reload relê help.json e, se existir, matrix.json (opcional), e recria o
// cliente Matrix se mudou.
func (m *helpManager) reload() help.Config {
	mcfg, err := help.LoadConfig(m.cfgPath)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("[HELP] %v", err)
		}
		mcfg = help.Config{}
	}
	cfg := mcfg
	if hc, herr := help.LoadConfig(m.helpPath); herr == nil {
		cfg = help.Overlay(mcfg, hc)
	} else if !os.IsNotExist(herr) {
		log.Printf("[HELP] %v", herr)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.warnedPerm && help.LoosePerm(m.helpPath) {
		m.warnedPerm = true
		log.Printf("[HELP] %s deveria ter permissão 600", m.helpPath)
	}
	if cfg.Emergency192 {
		log.Printf("[HELP] emergency_192=true ignorado: o dia 1 não liga para o 192")
	}
	switch {
	case !mcfg.MatrixReady():
		m.client = nil
	case m.client == nil || !reflect.DeepEqual(cfg, m.cfg):
		// O token obtido por senha é gravado de volta pelo cliente em matrix.json.
		m.client = help.NewClient(mcfg, m.cfgPath, m.statePath)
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
func (m *helpManager) canNotify(c help.Config) bool {
	if c.Disabled {
		return false
	}
	if sd, _ := m.telegram(c); sd != nil {
		return true
	}
	return c.MatrixReady() || c.RecipientPhone != ""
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
			if !m.canNotify(cfg) {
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
		if !m.canNotify(cfg) {
			return "Não consegui avisar seu filho. Ligue para ele.", true
		}
		m.mu.Lock()
		m.pending = &pendingRecado{text: res.Message, pcm: pcm, rate: rate, createdAt: m.now()}
		m.mu.Unlock()
		return "Vou mandar para o seu filho: " + res.Message + ". Posso mandar?", true
	default:
		if !m.canNotify(cfg) {
			return "Não consegui avisar seu filho. Ligue para ele ou para o um nove dois.", true
		}
		m.submit(res.Level, text, pcm, rate)
		if res.Level == help.LevelEmergency {
			return replyEmergency, true
		}
		return replyAjuda, true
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
	// O contador evita IDs iguais para dois pedidos no mesmo milissegundo.
	seq := m.idSeq.Add(1)
	return fmt.Sprintf("help-%s-%03d-%d", m.now().Format("20060102-150405"), m.now().Nanosecond()/1e6, seq)
}

// ── Envio ───────────────────────────────────────────────────────────────────

// submit registra e dispara a entrega em segundo plano.
func (m *helpManager) submit(level help.Level, transcript string, pcm []int16, rate int, noDedupe ...bool) string {
	cfg := m.reload()
	key := string(level) + "|" + help.Normalize(transcript)
	now := m.now()

	m.mu.Lock()
	dup := false
	// Cooldown por nível: alerta (ajuda/emergência) do mesmo nível em menos
	// de 60 s não é reenviado, mesmo que o STT tenha escrito a fala diferente.
	alertKey := "alerta|" + string(level)
	cool := level != help.LevelRecado && len(noDedupe) == 0
	if t, ok := m.recent[key]; ok && now.Sub(t) < m.dedupe(cfg) && len(noDedupe) == 0 {
		dup = true
	} else if t, ok := m.recent[alertKey]; cool && ok && now.Sub(t) < alertCooldown {
		dup = true
	} else {
		m.recent[key] = now
		if cool {
			m.recent[alertKey] = now
		}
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
		e.Events = []string{"mesmo pedido em menos de " + m.dedupe(cfg).String() + " (ou alerta igual em menos de " + alertCooldown.String() + "): não reenviado"}
		m.updateLog(func(es []HelpLogEntry) []HelpLogEntry { return append(es, e) })
		return id
	}
	m.updateLog(func(es []HelpLogEntry) []HelpLogEntry { return append(es, e) })
	ack := make(chan string, 1)
	m.mu.Lock()
	m.acks[id] = ack
	m.mu.Unlock()
	go m.deliver(e, level, pcm, rate, ack)
	return id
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
		"Para responder, escreva ou mande áudio para este bot: o EVA lê em voz alta para ela.",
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
	text := helpMessageText(e, sentAt.In(phoneZone()))
	if level != help.LevelRecado && !m.has("termux-telephony-call") {
		// Notebook ou aparelho sem telefone: o alerta diz que não haverá ligação.
		text += "\nATENÇÃO: este aparelho não faz ligações. Ligue você para ela."
	}

	// 1. Mensagem e áudio: Telegram e, se configurado, Matrix.
	tgOK := m.sendTelegram(cfg, e, text, pcm, rate)
	matrixOK := m.sendMatrix(cfg, cl, e, level, text, pcm, rate)
	delivered := tgOK || matrixOK

	// 1b. Alerta de ajuda/emergência leva a localização. O texto já saiu;
	// o GPS pode demorar, então vai em seguida e sem travar a ligação.
	if tgOK && level != help.LevelRecado {
		go m.sendLocation(cfg, e)
	}

	// 2. Sem internet: SMS; AJUDA e EMERGÊNCIA também ligam. O RECADO nunca toca.
	if !delivered {
		m.phoneFallback(cfg, e, true, level != help.LevelRecado)
		return
	}
	switch level {
	case help.LevelRecado:
		return
	case help.LevelEmergency:
		// Chamada Matrix primeiro; se não atender em 60 s (ou se não houver
		// Matrix), a reserva é ligação + SMS no celular.
		if out := m.callMatrix(cfg, cl, e, m.callTimeout(cfg), ack); out != callAnswered && out != callReplied {
			m.phoneFallback(cfg, e, true, true)
		}
		return
	}

	// 3. AJUDA espera a resposta antes de ligar.
	wait := m.ajudaEscalate(cfg)
	m.patch(e.ID, func(x *HelpLogEntry) {
		x.Status = "aguardando_resposta"
		x.EscalateAt = m.now().Add(wait).Format(time.RFC3339)
	})
	select {
	case how := <-ack:
		m.event(e.ID, "respondido", "Júnior respondeu ("+how+")")
	case <-time.After(wait):
		m.event(e.ID, "", "sem resposta em "+wait.String()+": chamando")
		if out := m.callMatrix(cfg, cl, e, m.callTimeout(cfg), ack); out != callAnswered && out != callReplied {
			m.phoneFallback(cfg, e, true, true)
		}
	}
}

// sendTelegram manda o texto e o áudio dela. true se o texto chegou.
func (m *helpManager) sendTelegram(cfg help.Config, e HelpLogEntry, text string, pcm []int16, rate int) bool {
	sd, chat := m.telegram(cfg)
	if sd == nil {
		m.event(e.ID, "", "Telegram não configurado")
		return false
	}
	if err := sd.SendMessage(chat, text); err != nil {
		m.event(e.ID, "", "Telegram: texto falhou: "+err.Error())
		return false
	}
	m.event(e.ID, "enviado", "Telegram: texto enviado")
	if len(pcm) == 0 {
		return true
	}
	dur := int(help.PCMDuration(pcm, rate).Round(time.Second) / time.Second)
	ogg, err := m.encodeOgg(pcm, rate)
	if err == nil {
		err = sd.SendVoice(chat, "pedido-"+e.ID+".ogg", ogg, dur, "")
		if err == nil {
			m.event(e.ID, "", "Telegram: áudio enviado (voz)")
			return true
		}
	} else {
		m.event(e.ID, "", "Telegram: sem ogg/opus ("+err.Error()+"): enviando WAV")
	}
	if err2 := sd.SendDocument(chat, "pedido-"+e.ID+".wav", help.PCMToWAV(pcm, rate), "Áudio dela"); err2 != nil {
		m.event(e.ID, "", "Telegram: áudio falhou: "+err2.Error())
	} else {
		m.event(e.ID, "", "Telegram: áudio enviado (arquivo WAV)")
	}
	return true
}

// sendMatrix é opcional: sem matrix.json pronto não faz nada e não é erro.
func (m *helpManager) sendMatrix(cfg help.Config, cl *help.Client, e HelpLogEntry, level help.Level, text string, pcm []int16, rate int) bool {
	if cl == nil || !cfg.MatrixReady() {
		return false
	}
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
		return false
	}
	m.event(e.ID, "enviado", "Matrix: texto enviado")
	if len(pcm) > 0 {
		actx, acancel := context.WithTimeout(context.Background(), 60*time.Second)
		_, aerr := cl.SendAudio(actx, r, "pedido-"+e.ID+".wav", "audio/wav", help.PCMToWAV(pcm, rate), help.PCMDuration(pcm, rate))
		acancel()
		if aerr != nil {
			m.event(e.ID, "", "Matrix: áudio falhou: "+aerr.Error())
		} else {
			m.event(e.ID, "", "Matrix: áudio enviado")
		}
	}
	return true
}

// phoneFallback usa a rede do celular: SMS com a transcrição e/ou a ligação
// comum. Nunca liga para o 192.
func (m *helpManager) phoneFallback(cfg help.Config, e HelpLogEntry, sms, call bool) {
	if sms && cfg.RecipientPhone == "" {
		m.event(e.ID, "falhou", "celular: recipient_phone não configurado em help.json")
	} else if sms {
		sentAt, _ := time.Parse(time.RFC3339, e.SentAt)
		msg := fmt.Sprintf("EVA %s da dona Zete (%s): %s. Bateria %s. Aparelho %s.",
			help.Level(e.Level).Label(), sentAt.In(phoneZone()).Format("15:04"), e.Transcript, e.Battery, e.Origin)
		if m.has("termux-sms-send") {
			if out, err := m.run(30*time.Second, "termux-sms-send", "-n", cfg.RecipientPhone, msg); err != nil {
				m.event(e.ID, "", "SMS falhou: "+err.Error()+" "+strings.TrimSpace(string(out)))
			} else {
				m.event(e.ID, "fallback_celular", "SMS enviado")
			}
		} else {
			m.event(e.ID, "", "SMS indisponível (sem termux-sms-send)")
		}
	}
	if call {
		m.callContacts(cfg, e)
	}
}

// ── Chamada 1:1 no Matrix ───────────────────────────────────────────────────

type callOutcome int

const (
	callUnavailable callOutcome = iota
	callTimeout
	callAnswered
	callReplied
)

// callMatrix envia m.call.invite e espera o m.call.answer do Júnior por até
// timeout. Em timeout manda m.call.hangup. Se o Júnior responder antes
// (ack do Telegram/Matrix), encerra a chamada e devolve callReplied.
func (m *helpManager) callMatrix(cfg help.Config, cl *help.Client, e HelpLogEntry, timeout time.Duration, stop <-chan string) callOutcome {
	if cl == nil || !cfg.MatrixReady() {
		return callUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	room, err := cl.RoomID(ctx)
	cancel()
	if err != nil {
		m.event(e.ID, "", "Matrix: sala indisponível para chamada: "+err.Error())
		return callUnavailable
	}
	callID := m.newID()
	ans := make(chan struct{}, 1)
	m.mu.Lock()
	if m.activeCalls == nil {
		m.activeCalls = map[string]*callTrack{}
	}
	m.activeCalls[callID] = &callTrack{id: callID, answered: ans}
	m.mu.Unlock()
	sendCtx, sendCancel := context.WithTimeout(context.Background(), 10*time.Second)
	err = cl.CallInviteID(sendCtx, room, callID, timeout)
	sendCancel()
	if err != nil {
		m.mu.Lock()
		delete(m.activeCalls, callID)
		m.mu.Unlock()
		m.event(e.ID, "", "Matrix: convite de chamada falhou: "+err.Error())
		return callUnavailable
	}
	m.patch(e.ID, func(x *HelpLogEntry) { x.CallID = callID })
	m.event(e.ID, "", "convite de chamada enviado ("+callID+")")
	defer func() {
		m.mu.Lock()
		delete(m.activeCalls, callID)
		m.mu.Unlock()
	}()
	select {
	case <-ans:
		m.event(e.ID, "chamada_atendida", "Júnior atendeu a chamada")
		return callAnswered
	case how := <-stop:
		m.hangupCall(e, cl, room, callID, "user")
		m.event(e.ID, "respondido", "Júnior respondeu durante a chamada ("+how+")")
		return callReplied
	case <-time.After(timeout):
		m.event(e.ID, "", "sem atendimento em "+timeout.String()+": encerrando chamada")
		m.hangupCall(e, cl, room, callID, "timeout")
		return callTimeout
	}
}

func (m *helpManager) hangupCall(e HelpLogEntry, cl *help.Client, room, callID, reason string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := cl.CallHangup(ctx, room, callID, reason); err != nil {
		m.event(e.ID, "", "hangup da chamada falhou: "+err.Error())
	}
}

// ── Resposta do Júnior ──────────────────────────────────────────────────────

// openRequest diz se há pedido aberto: enviado há menos de helpMaxReplyAge.
func (m *helpManager) openRequest() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.acks) > 0 {
		return true
	}
	es := m.loadLogLocked()
	for i := len(es) - 1; i >= 0; i-- {
		e := es[i]
		switch help.Level(e.Level) {
		case help.LevelRecado, help.LevelAjuda, help.LevelEmergency:
		default:
			continue
		}
		if e.Status == "cancelado" || e.Status == "duplicado" {
			continue
		}
		if t, err := time.Parse(time.RFC3339, e.SentAt); err == nil && m.now().Sub(t) < helpMaxReplyAge {
			return true
		}
	}
	return false
}

// onTelegram trata mensagem do Júnior no bot. true = tratada (não vai ao
// agente). Só vale com pedido aberto; sem ele (ou comando /...) o bot segue
// como sempre.
func (m *helpManager) onTelegram(msg *telegram.TGMessage) bool {
	cfg := m.reload()
	if cfg.Disabled {
		return false
	}
	_, chat := m.telegram(cfg)
	if chat == 0 || msg.From.ID != chat {
		return false
	}
	text := strings.TrimSpace(msg.Text)
	if strings.HasPrefix(text, "/") {
		return false
	}
	file := msg.Voice
	if file == nil {
		file = msg.Audio
	}
	if text == "" && file == nil {
		return false
	}
	if !m.openRequest() {
		return false
	}
	sd, _ := m.telegram(cfg)
	if text != "" {
		m.ackAll("telegram", text)
		go m.speakReply(text)
		return true
	}
	m.ackAll("telegram", "[áudio]")
	go func() {
		body := "ele mandou um áudio, mas não consegui entender."
		if dl, ok := sd.(tgDownloader); ok {
			if data, err := dl.DownloadFile(file.FileID); err != nil {
				log.Printf("[HELP] baixar áudio do Júnior: %v", err)
			} else if t, err := m.transcribe(data); err != nil || strings.TrimSpace(t) == "" {
				log.Printf("[HELP] transcrever áudio do Júnior: %v", err)
			} else {
				body = strings.TrimSpace(t)
				m.patchOpen(func(e *HelpLogEntry) { e.Reply = body })
			}
		}
		m.speakReply(body)
	}()
	return true
}

// patchOpen aplica fn nos pedidos abertos mais recentes (resposta ainda sem texto).
func (m *helpManager) patchOpen(fn func(*HelpLogEntry)) {
	m.updateLog(func(es []HelpLogEntry) []HelpLogEntry {
		for i := len(es) - 1; i >= 0; i-- {
			if es[i].AckedAt != "" && es[i].Reply == "[áudio]" {
				fn(&es[i])
			}
		}
		return es
	})
}

// onEvent trata um evento da sala Matrix (opcional): texto lido em voz alta.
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

	// Resposta à nossa chamada: libera a espera do callMatrix.
	if ev.Type == "m.call.answer" {
		m.mu.Lock()
		if m.activeCalls != nil {
			if ct := m.activeCalls[ev.CallID]; ct != nil {
				select {
				case ct.answered <- struct{}{}:
				default:
				}
				delete(m.activeCalls, ev.CallID)
			}
		}
		m.mu.Unlock()
		return
	}

	if ev.Type != "m.room.message" || (ev.MsgType != "m.text" && ev.MsgType != "m.emote") {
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

// ackAll confirma os pedidos abertos (o Júnior respondeu): cancela a escalada.
func (m *helpManager) ackAll(how, reply string) {
	m.mu.Lock()
	chans := make(map[string]chan string, len(m.acks))
	for id, ch := range m.acks {
		chans[id] = ch
	}
	m.mu.Unlock()
	at := m.now().Format(time.RFC3339)
	for _, ch := range chans {
		select {
		case ch <- how:
		default:
		}
	}
	patched := len(chans) > 0
	m.updateLog(func(es []HelpLogEntry) []HelpLogEntry {
		for i := range es {
			if _, in := chans[es[i].ID]; in {
				es[i].AckedAt, es[i].Reply = at, reply
			}
		}
		if patched {
			return es
		}
		// Sem pedido em andamento (ex.: RECADO já entregue): marca o mais recente.
		for i := len(es) - 1; i >= 0; i-- {
			switch help.Level(es[i].Level) {
			case help.LevelRecado, help.LevelAjuda, help.LevelEmergency:
				if es[i].Status != "cancelado" && es[i].Status != "duplicado" && es[i].AckedAt == "" {
					es[i].AckedAt, es[i].Reply = at, reply
					return es
				}
			}
		}
		return append(es, HelpLogEntry{ID: m.newID(), Level: "resposta", Transcript: reply,
			SentAt: at, Status: "respondido", Reply: reply, AckedAt: at})
	})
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
				c, _ := m.config()
				m.event(e.ID, "", "retomada: sem resposta, ligando")
				m.phoneFallback(c, e, false, true)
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
		sd, chat := m.telegram(cfg)
		m.mu.Lock()
		listening := m.listenCancel != nil
		m.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{
			"telegram_ready": sd != nil && chat != 0,
			"phone_set":      cfg.RecipientPhone != "",
			"matrix_ready":   cfg.MatrixReady(),
			"listening":      listening,
			"ajuda_escalate": m.ajudaEscalate(cfg).String(),
			"open_request":   m.openRequest(),
			"emergency_192":  false,
		})
	})
	// Teste do fluxo real: POST /help/test?level=recado|ajuda|emergencia
	// (padrão: recado). Só o RECADO é seguro: AJUDA liga após a espera e
	// EMERGÊNCIA liga na hora. Nunca chama o 192.
	http.HandleFunc("/help/test", m.handleTest)
}

// handleTest: POST /help/test?level=... roda o fluxo real.
func (m *helpManager) handleTest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != "POST" {
		http.Error(w, "method not allowed", 405)
		return
	}
	cfg := m.reload()
	level := help.Level(strings.ToLower(strings.TrimSpace(r.URL.Query().Get("level"))))
	if level == "" {
		level = help.LevelRecado
	}
	switch level {
	case help.LevelRecado, help.LevelAjuda, help.LevelEmergency:
	default:
		http.Error(w, "level deve ser recado, ajuda ou emergencia", 400)
		return
	}
	if !m.canNotify(cfg) {
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "sem canal: configure telegram.json e help.json"})
		return
	}
	id := m.submit(level, "teste do EVA, pode ignorar", nil, 0, true)
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "id": id, "level": string(level)})
}

// HandleText trata um pedido escrito (chat do EVA). Só ajuda e emergência
// alertam; recado e conversa seguem para o agente. Sem confirmação.
func (m *helpManager) HandleText(text string) (reply string, handled bool) {
	cfg := m.reload()
	if cfg.Disabled {
		return "", false
	}
	res := help.Classify(text)
	if res.Level != help.LevelAjuda && res.Level != help.LevelEmergency {
		return "", false
	}
	if !m.canNotify(cfg) {
		return "Não consegui avisar seu filho. Ligue para ele ou para o SAMU, 192.", true
	}
	m.submit(res.Level, text, nil, 0)
	if res.Level == help.LevelEmergency {
		return replyEmergency, true
	}
	return replyAjuda, true
}

// helpTextHook é chamado pelo chat escrito do EVA antes do agente.
func helpTextHook(text string) (string, bool) {
	return theHelp.HandleText(text)
}

// helpVoiceHook é chamado por handleVoiceUtterance.
func helpVoiceHook(ctx context.Context, text string) (string, bool) {
	return theHelp.HandleUtterance(ctx, text)
}

// sendLocation manda ao filho o mapa (texto) e o pin nativo do Telegram com a
// posição do celular. Se não achar a posição, avisa que não achou.
func (m *helpManager) sendLocation(cfg help.Config, e HelpLogEntry) {
	sd, chat := m.telegram(cfg)
	if sd == nil || m.locate == nil {
		return
	}
	if !m.has("termux-location") && os.Getenv("EVA_TERMUX_SSH") == "" {
		m.event(e.ID, "", "localização: aparelho sem GPS (sem termux-location)")
		sd.SendMessage(chat, "EVA: este aparelho ("+e.Origin+") não tem GPS, então não há localização neste alerta.")
		return
	}
	type res struct {
		l   *phoneLocation
		err error
	}
	ch := make(chan res, 1)
	go func() {
		l, err := m.locate()
		ch <- res{l, err}
	}()
	var r res
	select {
	case r = <-ch:
	case <-time.After(locationWait):
		r.err = fmt.Errorf("timeout")
	}
	if r.err != nil || r.l == nil {
		m.event(e.ID, "", "localização indisponível: "+fmt.Sprint(r.err))
		sd.SendMessage(chat, "EVA: não consegui a localização GPS do celular dela agora ("+fmt.Sprint(r.err)+"). Ligue para ela.")
		return
	}
	r.l.At = r.l.At.In(phoneZone())
	if err := sd.SendMessage(chat, "EVA: localização dela neste alerta\n"+formatLocation(r.l)); err != nil {
		m.event(e.ID, "", "Telegram: localização (texto) falhou: "+botTokenRe.ReplaceAllString(err.Error(), "bot<token>"))
	} else {
		m.event(e.ID, "", "Telegram: localização enviada ("+r.l.Source+")")
	}
	if pin, ok := sd.(tgLocator); ok {
		if err := pin.SendLocation(chat, r.l.Latitude, r.l.Longitude, r.l.Accuracy); err != nil {
			m.event(e.ID, "", "Telegram: pin de localização falhou: "+botTokenRe.ReplaceAllString(err.Error(), "bot<token>"))
		}
	}
}

var (
	phoneZoneOnce sync.Once
	phoneZoneLoc  *time.Location
)

// phoneZone é o fuso do aparelho para o horário mostrado ao filho. No Termux
// o Go não acha o fuso (sem $TZ nem /etc/localtime) e time.Local vira UTC;
// então lê o fuso do Android (persist.sys.timezone).
func phoneZone() *time.Location {
	phoneZoneOnce.Do(func() {
		phoneZoneLoc = time.Local
		if os.Getenv("TZ") != "" || time.Local.String() != "UTC" {
			return
		}
		out, err := exec.Command("getprop", "persist.sys.timezone").Output()
		if err != nil {
			return
		}
		if l, err := time.LoadLocation(strings.TrimSpace(string(out))); err == nil {
			phoneZoneLoc = l
		}
	})
	return phoneZoneLoc
}
