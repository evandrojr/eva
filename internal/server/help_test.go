package server

import (
	"context"
	"encoding/json"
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

func newTestHelp(t *testing.T, hs *fakeHS, cfg help.Config) (*helpManager, *runRec, *said) {
	t.Helper()
	dir := t.TempDir()
	m := newHelpManager()
	m.logPath = filepath.Join(dir, "help_log.json")
	m.cfgPath = filepath.Join(dir, "matrix.json")
	m.statePath = filepath.Join(dir, "matrix_state.json")
	rr := &runRec{}
	sd := &said{}
	m.run = rr.run
	m.has = func(string) bool { return true }
	m.speak = func(s string) { sd.mu.Lock(); sd.list = append(sd.list, s); sd.mu.Unlock() }
	m.beep = func() { sd.mu.Lock(); sd.bips++; sd.mu.Unlock() }
	m.callWait = 150 * time.Millisecond
	m.ajudaWait = 150 * time.Millisecond
	if hs != nil {
		cfg.Homeserver = hs.srv.URL
	}
	if cfg.UserID == "" {
		cfg.UserID = "@eva-zete:test"
		cfg.AccessToken = "tok"
		cfg.Recipient = "@junior:test"
		cfg.DeviceName = "A56 de teste"
	}
	if err := help.SaveConfig(m.cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	return m, rr, sd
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

func TestHelpEmergenciaMatrixChamadaSemRespostaUsaCelular(t *testing.T) {
	hs := newFakeHS(t)
	m, rr, _ := newTestHelp(t, hs, help.Config{RecipientPhone: "+5571999990000"})

	reply, handled := m.HandleUtterance(ctxWithAudio(), "socorro, eu caí")
	if !handled || reply != "Já avisei seu filho." {
		t.Fatalf("reply=%q handled=%v", reply, handled)
	}
	waitFor(t, "ligação do celular", func() bool { return rr.has("termux-telephony-call") })

	types := strings.Join(hs.types(), ",")
	if types != "m.text,m.audio,m.call.invite,m.call.hangup" {
		t.Fatalf("eventos Matrix = %s", types)
	}
	body := hs.find("m.room.message").Content["body"].(string)
	for _, want := range []string{"EMERGÊNCIA", "socorro, eu caí", "Bateria:", "Aparelho: A56 de teste", "Hora:"} {
		if !strings.Contains(body, want) {
			t.Errorf("mensagem sem %q:\n%s", want, body)
		}
	}
	if _, ok := hs.find("m.room.message").Content["formatted_body"]; ok {
		t.Error("mensagem deve ser texto puro")
	}
	inv := hs.find("m.call.invite").Content
	offer := inv["offer"].(map[string]any)
	if offer["type"] != "offer" || !strings.HasPrefix(offer["sdp"].(string), "v=0") {
		t.Errorf("oferta inválida: %v", offer)
	}
	if hs.find("m.call.hangup").Content["call_id"] != inv["call_id"] {
		t.Error("hangup com outro call_id")
	}
	if !rr.has("termux-sms-send -n +5571999990000") {
		t.Errorf("sem SMS de reserva:\n%s", rr.joined())
	}
	if strings.Contains(rr.joined(), "192") {
		t.Error("nunca ligar para o 192 no dia 1")
	}
	e := statusOf(m, 0)
	if e.Level != "emergencia" || e.Status != "fallback_celular" {
		t.Errorf("log = %+v", e)
	}
	if fi, err := os.Stat(m.logPath); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("help_log.json deve ter permissão 600: %v %v", fi, err)
	}
}

func TestHelpEmergenciaSemMatrixVaiDiretoParaCelular(t *testing.T) {
	hs := newFakeHS(t)
	m, rr, _ := newTestHelp(t, hs, help.Config{RecipientPhone: "+5571999990000"})
	hs.srv.Close() // sem internet

	reply, _ := m.HandleUtterance(ctxWithAudio(), "estou passando mal")
	if reply != "Já avisei seu filho." {
		t.Fatalf("reply=%q", reply)
	}
	waitFor(t, "ligação", func() bool { return rr.has("termux-telephony-call +5571999990000") })
	if !rr.has("termux-sms-send") {
		t.Error("faltou o SMS")
	}
}

func TestHelpSemCanalNaoMente(t *testing.T) {
	m, _, _ := newTestHelp(t, nil, help.Config{UserID: "x", Recipient: "@j:t"})
	reply, handled := m.HandleUtterance(context.Background(), "socorro")
	if !handled || !strings.HasPrefix(reply, "Não consegui avisar") {
		t.Fatalf("reply=%q", reply)
	}
}

func TestHelpRecadoConfirmaAntesDeEnviar(t *testing.T) {
	hs := newFakeHS(t)
	m, _, _ := newTestHelp(t, hs, help.Config{})

	reply, _ := m.HandleUtterance(ctxWithAudio(), "fala com meu filho que estou com saudade")
	if !strings.Contains(reply, "estou com saudade") || !strings.HasSuffix(reply, "Posso mandar?") {
		t.Fatalf("reply=%q", reply)
	}
	if len(hs.types()) != 0 {
		t.Fatal("não pode enviar antes do sim")
	}
	if m.stayAwake() == 0 {
		t.Error("o ouvido deve seguir aberto para o sim")
	}
	// eco comprido sem nova chamada é ignorado
	if r, h := m.HandleUtterance(ctxWithAudio(), "vou mandar para o seu filho estou com saudade posso mandar"); !h || r != "" {
		t.Errorf("eco deveria ser ignorado: %q %v", r, h)
	}
	reply, _ = m.HandleUtterance(ctxWithAudio(), "sim, pode mandar")
	if reply != "Pronto, avisei seu filho." {
		t.Fatalf("reply=%q", reply)
	}
	waitFor(t, "recado no Matrix", func() bool { return strings.Join(hs.types(), ",") == "m.text,m.audio" })
	if hs.find("m.call.invite") != nil {
		t.Error("recado não chama")
	}
	if !strings.Contains(hs.find("m.room.message").Content["body"].(string), "RECADO") {
		t.Error("nível RECADO ausente")
	}
}

func TestHelpRecadoCancela(t *testing.T) {
	hs := newFakeHS(t)
	m, _, _ := newTestHelp(t, hs, help.Config{})
	m.HandleUtterance(ctxWithAudio(), "manda um recado pro Júnior que comprei pão")
	reply, _ := m.HandleUtterance(ctxWithAudio(), "não, deixa")
	if reply != "Tudo bem, não mandei." {
		t.Fatalf("reply=%q", reply)
	}
	time.Sleep(100 * time.Millisecond)
	if len(hs.types()) != 0 {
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
	m, _, _ := newTestHelp(t, nil, help.Config{})
	if _, handled := m.HandleUtterance(context.Background(), "que horas são"); handled {
		t.Fatal("conversa normal deve ir ao agente")
	}
}

func TestHelpAjudaRespondidaNaoChama(t *testing.T) {
	hs := newFakeHS(t)
	m, rr, _ := newTestHelp(t, hs, help.Config{RecipientPhone: "+55"})
	m.ajudaWait = 400 * time.Millisecond
	reply, _ := m.HandleUtterance(ctxWithAudio(), "preciso de ajuda")
	if reply != "Já avisei seu filho." {
		t.Fatal(reply)
	}
	waitFor(t, "aguardando", func() bool { return statusOf(m, 0).Status == "aguardando_resposta" })
	m.onEvent(help.Event{ID: "$r1", Type: "m.room.message", Sender: "@junior:test", MsgType: "m.text", Body: "Já estou indo", TS: time.Now().UnixMilli()})
	waitFor(t, "respondido", func() bool { return statusOf(m, 0).Status == "respondido" })
	time.Sleep(600 * time.Millisecond)
	if hs.find("m.call.invite") != nil || rr.has("termux-telephony-call") {
		t.Fatal("respondida: não deve chamar")
	}
}

func TestHelpAjudaSemRespostaChama(t *testing.T) {
	hs := newFakeHS(t)
	m, rr, _ := newTestHelp(t, hs, help.Config{RecipientPhone: "+55"})
	m.HandleUtterance(ctxWithAudio(), "me liga")
	waitFor(t, "chamada", func() bool { return hs.find("m.call.invite") != nil })
	waitFor(t, "celular", func() bool { return rr.has("termux-telephony-call +55") })
}

func TestHelpChamadaAtendidaNaoUsaCelular(t *testing.T) {
	hs := newFakeHS(t)
	m, rr, _ := newTestHelp(t, hs, help.Config{RecipientPhone: "+55"})
	m.callWait = 600 * time.Millisecond
	m.HandleUtterance(ctxWithAudio(), "dor no peito")
	waitFor(t, "chamada", func() bool { return hs.find("m.call.invite") != nil })
	callID := hs.find("m.call.invite").Content["call_id"].(string)
	m.onEvent(help.Event{ID: "$a1", Type: "m.call.answer", Sender: "@junior:test", CallID: callID})
	waitFor(t, "atendida", func() bool { return statusOf(m, 0).Status == "chamada_atendida" })
	time.Sleep(700 * time.Millisecond)
	if rr.has("termux-telephony-call") || hs.find("m.call.hangup") != nil {
		t.Fatal("atendida: sem reserva nem hangup")
	}
}

func TestHelpRespostaDoJuniorEhLidaUmaVez(t *testing.T) {
	m, _, sd := newTestHelp(t, nil, help.Config{})
	m.reload()
	ev := help.Event{ID: "$x", Type: "m.room.message", Sender: "@junior:test", MsgType: "m.text", Body: "Estou chegando", TS: time.Now().UnixMilli()}
	m.onEvent(ev)
	m.onEvent(ev) // mesmo evento (sync repetido)
	m.onEvent(help.Event{ID: "$y", Type: "m.room.message", Sender: "@outro:test", MsgType: "m.text", Body: "intruso", TS: time.Now().UnixMilli()})
	waitFor(t, "fala", func() bool { sd.mu.Lock(); defer sd.mu.Unlock(); return len(sd.list) >= 1 })
	time.Sleep(100 * time.Millisecond)
	sd.mu.Lock()
	defer sd.mu.Unlock()
	if len(sd.list) != 1 || sd.list[0] != "Recado do Júnior: Estou chegando" || sd.bips != 1 {
		t.Errorf("falas=%v bipes=%d", sd.list, sd.bips)
	}
}

func TestHelpPedidoRepetidoEm2MinutosNaoDuplica(t *testing.T) {
	hs := newFakeHS(t)
	m, _, _ := newTestHelp(t, hs, help.Config{})
	m.HandleUtterance(ctxWithAudio(), "Socorro")
	m.HandleUtterance(ctxWithAudio(), "socorro!")
	waitFor(t, "texto", func() bool { return len(hs.types()) >= 2 })
	time.Sleep(100 * time.Millisecond)
	n := 0
	for _, ty := range hs.types() {
		if ty == "m.text" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("mensagens de texto = %d, quer 1", n)
	}
	if e := statusOf(m, 1); e.Status != "duplicado" {
		t.Errorf("segunda entrada = %+v", e)
	}
}

func TestMatrixConfigPermissao600EToken(t *testing.T) {
	dir := t.TempDir()
	hs := newFakeHS(t)
	_ = hs
	path := filepath.Join(dir, "matrix.json")
	if err := help.SaveConfig(path, help.Config{Homeserver: "https://x", UserID: "@a:x", Password: "p", Recipient: "@b:y"}); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(path)
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("perm = %v", fi.Mode().Perm())
	}
	c, err := help.LoadConfig(path)
	if err != nil || c.Emergency192 {
		t.Fatalf("%v %+v", err, c)
	}
}
