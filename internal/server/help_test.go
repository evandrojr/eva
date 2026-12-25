package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eva/agent/internal/help"
	"github.com/eva/agent/internal/telegram"
	"github.com/evandrojr/vox/audio"
	"github.com/evandrojr/vox/listener"
)

type fakeHS struct {
	mu     sync.Mutex
	events []sentEvent
	media  int
	srv    *httptest.Server
}

type sentEvent struct {
	Type    string
	Content map[string]any
}

func newFakeHS(t *testing.T) *fakeHS {
	f := &fakeHS{}
	mux := http.NewServeMux()
	mux.HandleFunc("/_matrix/client/v3/createRoom", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"room_id":"!dm:test"}`)
	})
	mux.HandleFunc("/_matrix/client/v3/rooms/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(401)
			return
		}
		parts := strings.Split(r.URL.Path, "/") // "", _matrix, client, v3, rooms, room, send, type, txn
		var c map[string]any
		json.NewDecoder(r.Body).Decode(&c)
		f.mu.Lock()
		f.events = append(f.events, sentEvent{Type: parts[7], Content: c})
		f.mu.Unlock()
		io.WriteString(w, `{"event_id":"$e1"}`)
	})
	mux.HandleFunc("/_matrix/media/v3/upload", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if len(b) < 44 || string(b[:4]) != "RIFF" {
			w.WriteHeader(400)
			return
		}
		f.mu.Lock()
		f.media++
		f.mu.Unlock()
		io.WriteString(w, `{"content_uri":"mxc://test/abc"}`)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeHS) types() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, e := range f.events {
		t := e.Type
		if t == "m.room.message" {
			t = e.Content["msgtype"].(string)
		}
		out = append(out, t)
	}
	return out
}

func (f *fakeHS) find(typ string) *sentEvent {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.events {
		if f.events[i].Type == typ {
			return &f.events[i]
		}
	}
	return nil
}

type runRec struct {
	mu    sync.Mutex
	calls []string
}

func (r *runRec) run(_ time.Duration, name string, args ...string) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, name+" "+strings.Join(args, " "))
	return nil, nil
}
func (r *runRec) has(prefix string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}
func (r *runRec) joined() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.calls, "\n")
}

type said struct {
	mu   sync.Mutex
	list []string
	bips int
}

type fakeTG struct {
	mu     sync.Mutex
	ops    []string // "msg:<texto>", "voice", "doc"
	fail   bool
	files  map[string][]byte
	chatID int64
}

func (f *fakeTG) rec(op string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return errTG
	}
	f.ops = append(f.ops, op)
	return nil
}
func (f *fakeTG) SendMessage(_ int64, text string) error { return f.rec("msg:" + text) }
func (f *fakeTG) SendVoice(_ int64, _ string, ogg []byte, _ int, _ string) error {
	return f.rec("voice:" + string(ogg))
}
func (f *fakeTG) SendDocument(_ int64, name string, _ []byte, _ string) error {
	return f.rec("doc:" + name)
}
func (f *fakeTG) SendLocation(_ int64, lat, lon, _ float64) error {
	return f.rec(fmt.Sprintf("loc:%.6f,%.6f", lat, lon))
}
func (f *fakeTG) DownloadFile(id string) ([]byte, error) { return f.files[id], nil }
func (f *fakeTG) has(prefix string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, o := range f.ops {
		if strings.HasPrefix(o, prefix) {
			return true
		}
	}
	return false
}
func (f *fakeTG) count(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, o := range f.ops {
		if strings.HasPrefix(o, prefix) {
			n++
		}
	}
	return n
}
func (f *fakeTG) text() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, o := range f.ops {
		if strings.HasPrefix(o, "msg:") {
			return o
		}
	}
	return ""
}

var errTG = errors.New("sem internet")

const jrChat int64 = 569816047

// newTestHelp monta o gerenciador com Telegram falso (tg) e, se hs != nil,
// Matrix opcional. cfg vai para o help.json.
func newTestHelp(t *testing.T, hs *fakeHS, cfg help.Config) (*helpManager, *runRec, *said, *fakeTG) {
	t.Helper()
	dir := t.TempDir()
	m := newHelpManager()
	m.logPath = filepath.Join(dir, "help_log.json")
	m.cfgPath = filepath.Join(dir, "matrix.json")
	m.helpPath = filepath.Join(dir, "help.json")
	m.statePath = filepath.Join(dir, "matrix_state.json")
	rr := &runRec{}
	sd := &said{}
	tg := &fakeTG{files: map[string][]byte{}}
	m.run = rr.run
	m.has = func(string) bool { return true }
	m.speak = func(s string) { sd.mu.Lock(); sd.list = append(sd.list, s); sd.mu.Unlock() }
	m.beep = func() { sd.mu.Lock(); sd.bips++; sd.mu.Unlock() }
	m.telegram = func(help.Config) (tgSender, int64) { return tg, jrChat }
	m.encodeOgg = func(pcm []int16, _ int) ([]byte, error) { return []byte("OGG"), nil }
	m.transcribe = func(b []byte) (string, error) { return "transcrição de " + string(b), nil }
	m.ajudaWait = 150 * time.Millisecond
	m.callPoll = 5 * time.Millisecond
	m.callMaxWait = 100 * time.Millisecond
	m.locate = func() (*phoneLocation, error) {
		return &phoneLocation{Latitude: -12.992087, Longitude: -38.478162, Accuracy: 20, Source: "gps", At: m.now()}, nil
	}
	if cfg.DeviceName == "" {
		cfg.DeviceName = "A56 de teste"
	}
	if err := help.SaveConfig(m.helpPath, cfg); err != nil {
		t.Fatal(err)
	}
	if hs != nil {
		mc := help.Config{Homeserver: hs.srv.URL, UserID: "@eva-zete:test", AccessToken: "tok", Recipient: "@junior:test", RecipientPhone: cfg.RecipientPhone}
		if err := help.SaveConfig(m.cfgPath, mc); err != nil {
			t.Fatal(err)
		}
	}
	return m, rr, sd, tg
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timeout esperando: %s", what)
}

func statusOf(m *helpManager, i int) HelpLogEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	es := m.loadLogLocked()
	if i >= len(es) {
		return HelpLogEntry{}
	}
	return es[i]
}

func ctxWithAudio() context.Context {
	pcm := make([]int16, 1600)
	return listener.WithUtterance(listener.WithWakeTriggered(context.Background()),
		audio.Utterance{PCM: pcm, Format: audio.DefaultFormat()})
}

const phone = "+5571982864766"

func said1(sd *said) []string {
	sd.mu.Lock()
	defer sd.mu.Unlock()
	return append([]string(nil), sd.list...)
}

func TestHelpEmergenciaSemMatrixLigaESMS(t *testing.T) {
	m, rr, _, tg := newTestHelp(t, nil, help.Config{RecipientPhone: phone})
	reply, handled := m.HandleUtterance(ctxWithAudio(), "socorro, eu caí")
	if !handled || reply != replyEmergency {
		t.Fatalf("reply=%q handled=%v", reply, handled)
	}
	waitFor(t, "ligação", func() bool { return rr.has("termux-telephony-call " + phone) })
	waitFor(t, "sms", func() bool { return rr.has("termux-sms-send -n " + phone) })
	body := tg.text()
	for _, want := range []string{"EMERGÊNCIA", "socorro, eu caí", "Bateria:", "Aparelho: A56 de teste", "Hora:", "Nível:"} {
		if !strings.Contains(body, want) {
			t.Errorf("mensagem sem %q:\n%s", want, body)
		}
	}
	if !tg.has("voice:OGG") {
		t.Errorf("faltou a mensagem de voz: %v", tg.ops)
	}
	if strings.Contains(rr.joined(), "192") {
		t.Error("nunca ligar para o 192 no dia 1")
	}
	if e := statusOf(m, 0); e.Level != "emergencia" || e.Status != "fallback_celular" {
		t.Errorf("log = %+v", e)
	}
	if fi, err := os.Stat(m.logPath); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("help_log.json deve ter permissão 600: %v %v", fi, err)
	}
}

func TestHelpSemInternetEnviaSMSELiga(t *testing.T) {
	m, rr, _, tg := newTestHelp(t, nil, help.Config{RecipientPhone: phone})
	tg.fail = true
	m.HandleUtterance(ctxWithAudio(), "estou passando mal")
	waitFor(t, "ligação", func() bool { return rr.has("termux-telephony-call " + phone) })
	if !rr.has("termux-sms-send -n " + phone) {
		t.Errorf("faltou o SMS:\n%s", rr.joined())
	}
}

func TestHelpSemInternetAjudaLigaNaHora(t *testing.T) {
	m, rr, _, tg := newTestHelp(t, nil, help.Config{RecipientPhone: phone})
	tg.fail = true
	m.ajudaWait = time.Hour
	m.HandleUtterance(ctxWithAudio(), "preciso de ajuda")
	waitFor(t, "sms e ligação", func() bool { return rr.has("termux-sms-send") && rr.has("termux-telephony-call") })
}

func TestHelpRecadoSemInternetSoSMS(t *testing.T) {
	m, rr, _, tg := newTestHelp(t, nil, help.Config{RecipientPhone: phone})
	tg.fail = true
	m.HandleUtterance(ctxWithAudio(), "fala com meu filho que estou com saudade")
	m.HandleUtterance(ctxWithAudio(), "sim")
	waitFor(t, "sms", func() bool { return rr.has("termux-sms-send") })
	time.Sleep(100 * time.Millisecond)
	if rr.has("termux-telephony-call") {
		t.Error("recado não liga")
	}
}

func TestHelpSemCanalNaoMente(t *testing.T) {
	m, _, _, _ := newTestHelp(t, nil, help.Config{})
	m.telegram = func(help.Config) (tgSender, int64) { return nil, 0 }
	reply, handled := m.HandleUtterance(context.Background(), "socorro")
	if !handled || !strings.HasPrefix(reply, "Não consegui avisar") {
		t.Fatalf("reply=%q", reply)
	}
}

func TestHelpRecadoConfirmaAntesDeEnviarESoTelegram(t *testing.T) {
	m, rr, _, tg := newTestHelp(t, nil, help.Config{RecipientPhone: phone})
	reply, _ := m.HandleUtterance(ctxWithAudio(), "fala com meu filho que estou com saudade")
	if !strings.Contains(reply, "estou com saudade") || !strings.HasSuffix(reply, "Posso mandar?") {
		t.Fatalf("reply=%q", reply)
	}
	if tg.text() != "" {
		t.Fatal("não pode enviar antes do sim")
	}
	if m.stayAwake() == 0 {
		t.Error("o ouvido deve seguir aberto para o sim")
	}
	if r, h := m.HandleUtterance(ctxWithAudio(), "vou mandar para o seu filho estou com saudade posso mandar"); !h || r != "" {
		t.Errorf("eco deveria ser ignorado: %q %v", r, h)
	}
	reply, _ = m.HandleUtterance(ctxWithAudio(), "sim, pode mandar")
	if reply != "Pronto, avisei seu filho." {
		t.Fatalf("reply=%q", reply)
	}
	waitFor(t, "recado no Telegram", func() bool { return tg.has("voice:") })
	time.Sleep(100 * time.Millisecond)
	if !strings.Contains(tg.text(), "RECADO") {
		t.Error("nível RECADO ausente")
	}
	if rr.has("termux-") {
		t.Errorf("recado só Telegram:\n%s", rr.joined())
	}
}

func TestHelpRecadoCancela(t *testing.T) {
	m, _, _, tg := newTestHelp(t, nil, help.Config{})
	m.HandleUtterance(ctxWithAudio(), "manda um recado pro Júnior que comprei pão")
	reply, _ := m.HandleUtterance(ctxWithAudio(), "não, deixa")
	if reply != "Tudo bem, não mandei." {
		t.Fatalf("reply=%q", reply)
	}
	time.Sleep(100 * time.Millisecond)
	if tg.text() != "" {
		t.Fatal("cancelado não pode enviar")
	}
	if e := statusOf(m, 0); e.Status != "cancelado" {
		t.Errorf("log = %+v", e)
	}
	if m.stayAwake() != 0 {
		t.Error("sem pendência o ouvido não fica aberto")
	}
}

func TestHelpConversaNormalSegueParaAgente(t *testing.T) {
	m, _, _, _ := newTestHelp(t, nil, help.Config{})
	if _, handled := m.HandleUtterance(context.Background(), "que horas são"); handled {
		t.Fatal("conversa normal deve ir ao agente")
	}
}

func tgText(from int64, text string) *telegram.TGMessage {
	return &telegram.TGMessage{From: telegram.TGUser{ID: from}, Text: text}
}

func TestHelpAjudaRespondidaPorTextoNaoLiga(t *testing.T) {
	m, rr, sd, _ := newTestHelp(t, nil, help.Config{RecipientPhone: phone})
	m.ajudaWait = 500 * time.Millisecond
	m.HandleUtterance(ctxWithAudio(), "preciso de ajuda")
	waitFor(t, "aguardando", func() bool { return statusOf(m, 0).Status == "aguardando_resposta" })
	if !m.onTelegram(tgText(jrChat, "Já estou indo")) {
		t.Fatal("resposta com pedido aberto deve ser tratada")
	}
	waitFor(t, "respondido", func() bool { return statusOf(m, 0).Status == "respondido" })
	waitFor(t, "fala", func() bool { return len(said1(sd)) == 1 })
	if got := said1(sd)[0]; got != "Recado do Júnior: Já estou indo" {
		t.Errorf("fala = %q", got)
	}
	if sd.bips != 1 {
		t.Errorf("bipes = %d", sd.bips)
	}
	time.Sleep(700 * time.Millisecond)
	if rr.has("termux-telephony-call") {
		t.Fatal("respondida: não deve ligar")
	}
	if e := statusOf(m, 0); e.Reply != "Já estou indo" || e.AckedAt == "" {
		t.Errorf("log = %+v", e)
	}
}

func TestHelpAjudaRespondidaPorAudioTranscreveELe(t *testing.T) {
	m, rr, sd, tg := newTestHelp(t, nil, help.Config{RecipientPhone: phone})
	m.ajudaWait = 500 * time.Millisecond
	tg.files["f1"] = []byte("AUDIO")
	m.HandleUtterance(ctxWithAudio(), "me liga")
	waitFor(t, "aguardando", func() bool { return statusOf(m, 0).Status == "aguardando_resposta" })
	if !m.onTelegram(&telegram.TGMessage{From: telegram.TGUser{ID: jrChat}, Voice: &telegram.TGFile{FileID: "f1"}}) {
		t.Fatal("áudio com pedido aberto deve ser tratado")
	}
	waitFor(t, "fala", func() bool { return len(said1(sd)) == 1 })
	if got := said1(sd)[0]; got != "Recado do Júnior: transcrição de AUDIO" {
		t.Errorf("fala = %q", got)
	}
	time.Sleep(700 * time.Millisecond)
	if rr.has("termux-telephony-call") {
		t.Fatal("áudio também cancela a escalada")
	}
	if e := statusOf(m, 0); e.Reply != "transcrição de AUDIO" {
		t.Errorf("log reply = %q", e.Reply)
	}
}

func TestHelpAjudaSemRespostaSemMatrixLigaESMS(t *testing.T) {
	m, rr, _, tg := newTestHelp(t, nil, help.Config{RecipientPhone: phone})
	m.HandleUtterance(ctxWithAudio(), "me liga")
	waitFor(t, "ligação", func() bool { return rr.has("termux-telephony-call " + phone) })
	if tg.text() == "" {
		t.Error("ajuda deve mandar no Telegram antes")
	}
	waitFor(t, "sms", func() bool { return rr.has("termux-sms-send -n " + phone) })
}

func TestHelpRespostaSemPedidoAbertoNaoEhTratada(t *testing.T) {
	m, _, sd, _ := newTestHelp(t, nil, help.Config{})
	if m.onTelegram(tgText(jrChat, "oi")) {
		t.Fatal("sem pedido aberto o bot segue como sempre")
	}
	if len(said1(sd)) != 0 {
		t.Error("não deve falar")
	}
}

func TestHelpRespostaIgnoraComandoEOutroUsuario(t *testing.T) {
	m, _, sd, _ := newTestHelp(t, nil, help.Config{})
	m.HandleUtterance(ctxWithAudio(), "socorro")
	waitFor(t, "enviado", func() bool { return statusOf(m, 0).Status != "" })
	if m.onTelegram(tgText(jrChat, "/fale oi")) {
		t.Error("comando /fale segue como está")
	}
	if m.onTelegram(tgText(123, "intruso")) {
		t.Error("outro usuário não vale")
	}
	time.Sleep(50 * time.Millisecond)
	if len(said1(sd)) != 0 {
		t.Error("não deve falar")
	}
}

func TestHelpPedidoAntigoNaoEstaAberto(t *testing.T) {
	m, _, _, _ := newTestHelp(t, nil, help.Config{})
	m.updateLog(func(es []HelpLogEntry) []HelpLogEntry {
		return append(es, HelpLogEntry{ID: "x", Level: "recado", Status: "enviado",
			SentAt: time.Now().Add(-time.Hour).Format(time.RFC3339)})
	})
	if m.openRequest() {
		t.Error("pedido de 1 hora atrás não está aberto")
	}
}

func TestHelpPedidoRepetidoEm2MinutosNaoDuplica(t *testing.T) {
	m, _, _, tg := newTestHelp(t, nil, help.Config{})
	m.HandleUtterance(ctxWithAudio(), "Socorro")
	m.HandleUtterance(ctxWithAudio(), "socorro!")
	waitFor(t, "texto", func() bool { return tg.text() != "" })
	time.Sleep(100 * time.Millisecond)
	if n := tg.count("msg:EVA: pedido de ajuda"); n != 1 {
		t.Errorf("mensagens de texto = %d, quer 1", n)
	}
	if e := statusOf(m, 1); e.Status != "duplicado" {
		t.Errorf("segunda entrada = %+v", e)
	}
}

func TestHelpMatrixOpcionalAlemDoTelegram(t *testing.T) {
	hs := newFakeHS(t)
	m, _, _, tg := newTestHelp(t, hs, help.Config{RecipientPhone: phone})
	m.HandleUtterance(ctxWithAudio(), "fala com meu filho que cheguei")
	m.HandleUtterance(ctxWithAudio(), "sim")
	waitFor(t, "matrix", func() bool { return strings.Join(hs.types(), ",") == "m.text,m.audio" })
	if !tg.has("msg:") {
		t.Error("Telegram também deve receber")
	}
}

func TestHelpEmergenciaMatrixChamaETermoSemAtendimento(t *testing.T) {
	hs := newFakeHS(t)
	m, rr, _, tg := newTestHelp(t, hs, help.Config{RecipientPhone: phone})
	m.callWait = 300 * time.Millisecond
	m.HandleUtterance(ctxWithAudio(), "socorro")
	waitFor(t, "convite de chamada", func() bool { return hs.find("m.call.invite") != nil })
	inv := hs.find("m.call.invite")
	offer, ok := inv.Content["offer"].(map[string]any)
	if !ok {
		t.Fatalf("convite sem offer SDP: %v", inv.Content)
	}
	sdp, _ := offer["sdp"].(string)
	for _, want := range []string{"v=0", "m=audio", "a=fingerprint:sha-256", "a=setup:actpass"} {
		if !strings.Contains(sdp, want) {
			t.Errorf("SDP sem %q:\n%s", want, sdp)
		}
	}
	waitFor(t, "hangup", func() bool { return hs.find("m.call.hangup") != nil })
	hang := hs.find("m.call.hangup")
	if hang.Content["reason"] != "timeout" {
		t.Errorf("hangup reason = %v, quer timeout", hang.Content["reason"])
	}
	waitFor(t, "ligação", func() bool { return rr.has("termux-telephony-call " + phone) })
	waitFor(t, "sms", func() bool { return rr.has("termux-sms-send -n " + phone) })
	e := statusOf(m, 0)
	if e.CallID == "" {
		t.Error("log sem call_id")
	}
	if e.Status != "fallback_celular" {
		t.Errorf("status = %q, quer fallback_celular", e.Status)
	}
	if tg.text() == "" {
		t.Error("faltou a mensagem no Telegram")
	}
}

func TestHelpEmergenciaMatrixAtendidaNaoUsaReserva(t *testing.T) {
	hs := newFakeHS(t)
	m, rr, _, tg := newTestHelp(t, hs, help.Config{RecipientPhone: phone})
	m.callWait = 5 * time.Second
	m.HandleUtterance(ctxWithAudio(), "socorro")
	waitFor(t, "convite de chamada", func() bool { return hs.find("m.call.invite") != nil })
	inv := hs.find("m.call.invite")
	callID, _ := inv.Content["call_id"].(string)
	m.onEvent(help.Event{ID: "$answer-1", Type: "m.call.answer", Sender: "@junior:test", CallID: callID})
	waitFor(t, "chamada_atendida", func() bool { return statusOf(m, 0).Status == "chamada_atendida" })
	time.Sleep(300 * time.Millisecond)
	if rr.has("termux-telephony-call") || rr.has("termux-sms-send") {
		t.Errorf("atendeu: não deve usar a reserva:\n%s", rr.joined())
	}
	if hs.find("m.call.hangup") != nil {
		t.Error("atendeu: não deve mandar hangup")
	}
	if tg.text() == "" {
		t.Error("faltou a mensagem no Telegram")
	}
}

func TestHelpAjudaSemRespostaMatrixChamaESMS(t *testing.T) {
	hs := newFakeHS(t)
	m, rr, _, tg := newTestHelp(t, hs, help.Config{RecipientPhone: phone})
	m.ajudaWait = 200 * time.Millisecond
	m.callWait = 300 * time.Millisecond
	m.HandleUtterance(ctxWithAudio(), "preciso de ajuda")
	waitFor(t, "aguardando", func() bool { return statusOf(m, 0).Status == "aguardando_resposta" })
	waitFor(t, "convite de chamada", func() bool { return hs.find("m.call.invite") != nil })
	waitFor(t, "hangup", func() bool { return hs.find("m.call.hangup") != nil })
	waitFor(t, "ligação", func() bool { return rr.has("termux-telephony-call " + phone) })
	waitFor(t, "sms", func() bool { return rr.has("termux-sms-send -n " + phone) })
	if tg.text() == "" {
		t.Error("faltou a mensagem no Telegram")
	}
}

func TestHelpAjudaRespostaDuranteChamadaCancelaReserva(t *testing.T) {
	hs := newFakeHS(t)
	m, rr, _, tg := newTestHelp(t, hs, help.Config{RecipientPhone: phone})
	m.ajudaWait = 500 * time.Millisecond
	m.callWait = 5 * time.Second
	m.HandleUtterance(ctxWithAudio(), "preciso de ajuda")
	waitFor(t, "convite de chamada", func() bool { return hs.find("m.call.invite") != nil })
	if !m.onTelegram(tgText(jrChat, "Já estou indo")) {
		t.Fatal("resposta com pedido aberto deve ser tratada")
	}
	waitFor(t, "hangup", func() bool { return hs.find("m.call.hangup") != nil })
	time.Sleep(200 * time.Millisecond)
	if rr.has("termux-telephony-call") || rr.has("termux-sms-send") {
		t.Errorf("respondeu: não deve usar a reserva:\n%s", rr.joined())
	}
	if e := statusOf(m, 0); e.Status != "respondido" {
		t.Errorf("status = %q, quer respondido", e.Status)
	}
	if tg.text() == "" {
		t.Error("faltou a mensagem no Telegram")
	}
}

func TestHelpTelefoneVemDoMatrixJSON(t *testing.T) {
	hs := newFakeHS(t)
	m, _, _, _ := newTestHelp(t, hs, help.Config{})
	mc, err := help.LoadConfig(m.cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	mc.RecipientPhone = phone
	if err := help.SaveConfig(m.cfgPath, mc); err != nil {
		t.Fatal(err)
	}
	if cfg := m.reload(); cfg.RecipientPhone != phone {
		t.Errorf("telefone = %q, quer %q", cfg.RecipientPhone, phone)
	}
}

func TestHelp192DesligadoMesmoComConfig(t *testing.T) {
	m, rr, _, _ := newTestHelp(t, nil, help.Config{RecipientPhone: phone, Emergency192: true})
	m.HandleUtterance(ctxWithAudio(), "socorro")
	waitFor(t, "ligação", func() bool { return rr.has("termux-telephony-call " + phone) })
	if strings.Contains(rr.joined(), "192") {
		t.Error("o dia 1 não deve ligar para o 192")
	}
}

func TestHelpTelefoneVemDoHelpJSON(t *testing.T) {
	m, _, _, _ := newTestHelp(t, nil, help.Config{RecipientPhone: phone, AjudaEscalateSec: 30})
	cfg := m.reload()
	if cfg.RecipientPhone != phone || m.ajudaEscalate(cfg) != 150*time.Millisecond {
		t.Fatalf("cfg = %+v", cfg)
	}
	m.ajudaWait = 0
	if got := m.ajudaEscalate(cfg); got != 30*time.Second {
		t.Errorf("escalada = %v", got)
	}
	if fi, _ := os.Stat(m.helpPath); fi.Mode().Perm() != 0o600 {
		t.Errorf("help.json deve ter 600: %v", fi.Mode())
	}
}

func TestHelpTestEndpointRecadoSoTelegram(t *testing.T) {
	m, rr, _, tg := newTestHelp(t, nil, help.Config{RecipientPhone: phone})
	req := httptest.NewRequest("POST", "/help/test", nil)
	w := httptest.NewRecorder()
	m.handleTest(w, req)
	if !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Fatalf("resp = %s", w.Body.String())
	}
	waitFor(t, "telegram", func() bool { return tg.has("msg:") })
	time.Sleep(100 * time.Millisecond)
	if rr.has("termux-") {
		t.Error("teste de recado só Telegram")
	}
}

func TestAlertaSocorroEnviaTextoHoraLocalizacaoEResponde(t *testing.T) {
	m, _, _, tg := newTestHelp(t, nil, help.Config{})
	reply, handled := m.HandleUtterance(ctxWithAudio(), "Eva, socorro")
	if !handled || reply != replyEmergency {
		t.Fatalf("reply=%q handled=%v", reply, handled)
	}
	for _, want := range []string{"calma", "avisei seu filho", "SAMU", "um nove dois"} {
		if !strings.Contains(strings.ToLower(reply), strings.ToLower(want)) {
			t.Errorf("resposta sem %q: %s", want, reply)
		}
	}
	waitFor(t, "pin", func() bool { return tg.has("loc:-12.992087,-38.478162") })
	body := tg.text()
	for _, want := range []string{"EMERGÊNCIA", "socorro", "Hora:"} {
		if !strings.Contains(body, want) {
			t.Errorf("alerta sem %q:\n%s", want, body)
		}
	}
	waitFor(t, "mapa", func() bool {
		tg.mu.Lock()
		defer tg.mu.Unlock()
		for _, o := range tg.ops {
			if strings.Contains(o, "maps?q=-12.992087,-38.478162") {
				return true
			}
		}
		return false
	})
}

func TestAlertaTextoSaiAntesDoGPS(t *testing.T) {
	m, _, _, tg := newTestHelp(t, nil, help.Config{})
	release := make(chan struct{})
	m.locate = func() (*phoneLocation, error) {
		<-release
		return nil, errors.New("sem fix")
	}
	m.HandleUtterance(ctxWithAudio(), "caí")
	waitFor(t, "texto do alerta", func() bool { return strings.Contains(tg.text(), "EMERGÊNCIA") })
	if tg.has("loc:") {
		t.Error("pin não deveria existir antes do GPS")
	}
	close(release)
	waitFor(t, "aviso de GPS", func() bool {
		tg.mu.Lock()
		defer tg.mu.Unlock()
		for _, o := range tg.ops {
			if strings.Contains(o, "não consegui a localização") {
				return true
			}
		}
		return false
	})
}

func TestAlertaMeAjudaMandaAlertaDeAjuda(t *testing.T) {
	m, _, _, tg := newTestHelp(t, nil, help.Config{})
	m.ajudaWait = time.Hour
	reply, handled := m.HandleUtterance(ctxWithAudio(), "Eva, me ajuda")
	if !handled || reply != replyAjuda || !strings.Contains(reply, "SAMU") {
		t.Fatalf("reply=%q handled=%v", reply, handled)
	}
	waitFor(t, "pin", func() bool { return tg.has("loc:") })
	if !strings.Contains(tg.text(), "AJUDA") {
		t.Errorf("texto: %s", tg.text())
	}
}

func TestAlertaMeAjudaComTarefaNaoAlerta(t *testing.T) {
	m, _, _, tg := newTestHelp(t, nil, help.Config{})
	if _, handled := m.HandleUtterance(ctxWithAudio(), "me ajuda a ligar a televisão"); handled {
		t.Fatal("tarefa comum não é alerta")
	}
	time.Sleep(50 * time.Millisecond)
	if len(tg.ops) != 0 {
		t.Errorf("nada deveria ser enviado: %v", tg.ops)
	}
}

func TestAlertaCooldownNaoDuplicaMesmoComFalaDiferente(t *testing.T) {
	m, _, _, tg := newTestHelp(t, nil, help.Config{})
	clk := &testClock{t: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	m.now = clk.now
	m.HandleUtterance(ctxWithAudio(), "socorro")
	waitFor(t, "pin", func() bool { return tg.has("loc:") })
	clk.add(20 * time.Second)
	reply, handled := m.HandleUtterance(ctxWithAudio(), "socorro socorro eu caí")
	if !handled || reply != replyEmergency {
		t.Fatalf("a resposta calma continua: %q %v", reply, handled)
	}
	time.Sleep(100 * time.Millisecond)
	n := 0
	tg.mu.Lock()
	for _, o := range tg.ops {
		if strings.Contains(o, "EMERGÊNCIA") {
			n++
		}
	}
	tg.mu.Unlock()
	if n != 1 {
		t.Errorf("alertas enviados = %d, quer 1", n)
	}
	if e := statusOf(m, 1); e.Status != "duplicado" {
		t.Errorf("2º = %+v", e)
	}
	// Passado o cooldown (e o dedupe), alerta de novo.
	clk.add(3 * time.Minute)
	m.HandleUtterance(ctxWithAudio(), "me socorre")
	waitFor(t, "novo alerta", func() bool { return statusOf(m, 2).Status != "duplicado" && statusOf(m, 2).ID != "" })
	waitFor(t, "fim das entregas", func() bool { return tg.count("loc:") == 2 })
}

func TestAlertaEmergenciaDepoisDeAjudaNaoEhBloqueada(t *testing.T) {
	m, _, _, tg := newTestHelp(t, nil, help.Config{})
	m.ajudaWait = time.Hour
	clk := &testClock{t: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	m.now = clk.now
	m.HandleUtterance(ctxWithAudio(), "me ajuda")
	clk.add(5 * time.Second)
	m.HandleUtterance(ctxWithAudio(), "caí")
	waitFor(t, "emergência enviada", func() bool { return strings.Contains(tg.text(), "AJUDA") && tg.has("msg:EVA: pedido") })
	waitFor(t, "2 pins", func() bool { return tg.count("loc:") == 2 })
	if e := statusOf(m, 1); e.Level != "emergencia" || e.Status == "duplicado" {
		t.Errorf("2º = %+v", e)
	}
}

// testClock é um relógio falso seguro para goroutines.
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}
func (c *testClock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func TestAlertaEscritoNoChat(t *testing.T) {
	m, _, _, tg := newTestHelp(t, nil, help.Config{})
	reply, handled := m.HandleText("socorro, caí na cozinha")
	if !handled || reply != replyEmergency {
		t.Fatalf("reply=%q handled=%v", reply, handled)
	}
	waitFor(t, "pin", func() bool { return tg.has("loc:") })
	if !strings.Contains(tg.text(), "socorro, caí na cozinha") {
		t.Errorf("texto: %s", tg.text())
	}
	for _, s := range []string{"qual o remédio de hoje", "fala com meu filho que estou bem", "me ajuda a escrever um email"} {
		if _, h := m.HandleText(s); h {
			t.Errorf("%q não deveria alertar", s)
		}
	}
}

func TestAlertaNoNotebookSemTelefoneNemGPS(t *testing.T) {
	m, _, sd, tg := newTestHelp(t, nil, help.Config{RecipientPhone: phone})
	m.has = func(c string) bool {
		return c != "termux-telephony-call" && c != "termux-location" && c != "termux-sms-send"
	}
	located := false
	m.locate = func() (*phoneLocation, error) { located = true; return nil, errors.New("x") }
	reply, handled := m.HandleUtterance(ctxWithAudio(), "Eva, socorro")
	if !handled || reply != replyEmergency {
		t.Fatalf("reply=%q handled=%v", reply, handled)
	}
	waitFor(t, "sem GPS", func() bool { return tgHas(tg, "não tem GPS") })
	if !strings.Contains(tg.text(), "este aparelho não faz ligações") {
		t.Errorf("alerta sem aviso de ligação: %s", tg.text())
	}
	_ = sd
	if located {
		t.Error("não deveria tentar o GPS")
	}
}

// Caminho de voz de verdade: mesma função que o listener chama, com as
// transcrições que o whisper deu no A56.
func TestVozSocorroMalTranscritoAlerta(t *testing.T) {
	for _, heard := range []string{"Eva, sou curva!", "Emergência."} {
		m, _, _, tg := newTestHelp(t, nil, help.Config{})
		msg := voiceMessage(heard, "oi_eva", true)
		reply, handled := m.HandleUtterance(ctxWithAudio(), msg)
		if !handled || reply != replyEmergency {
			t.Fatalf("%q: reply=%q handled=%v", heard, reply, handled)
		}
		waitFor(t, "alerta", func() bool { return strings.Contains(tg.text(), "EMERGÊNCIA") })
	}
}
