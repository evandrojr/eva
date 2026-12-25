package server

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eva/agent/internal/agent"
)

const testTok = "0123456789abcdef0123456789abcdef"

func newTestSvc(chat alexaChatFn) *alexaService {
	return newAlexaService(func() string { return testTok }, chat)
}

func post(s *alexaService, auth, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/alexa/chat", strings.NewReader(body))
	if auth != "" {
		r.Header.Set("Authorization", auth)
	}
	w := httptest.NewRecorder()
	s.handleChat(w, r)
	return w
}

func TestAlexaAuth(t *testing.T) {
	s := newTestSvc(func(string, string) (string, error) { return "oi", nil })
	body := `{"text":"oi","session_id":"s1"}`
	if c := post(s, "", body).Code; c != 401 {
		t.Fatalf("sem token: %d", c)
	}
	if c := post(s, "Bearer errado", body).Code; c != 401 {
		t.Fatalf("token errado: %d", c)
	}
	if c := post(s, "Bearer "+testTok, body).Code; c != 200 {
		t.Fatalf("token certo: %d", c)
	}
}

func TestAlexaDisabledWithoutToken(t *testing.T) {
	for _, tok := range []string{"", "curto"} {
		s := newAlexaService(func() string { return tok }, nil)
		if c := post(s, "Bearer "+tok, `{"text":"a","session_id":"b"}`).Code; c != 503 {
			t.Fatalf("token %q: %d", tok, c)
		}
	}
}

func TestAlexaValidation(t *testing.T) {
	s := newTestSvc(func(string, string) (string, error) { return "ok", nil })
	a := "Bearer " + testTok
	cases := []string{
		`{`,
		`{"text":"","session_id":"x"}`,
		`{"text":"oi","session_id":""}`,
		`{"text":"` + strings.Repeat("a", 501) + `","session_id":"x"}`,
		`{"text":"` + strings.Repeat("a", 9000) + `","session_id":"x"}`,
	}
	for _, c := range cases {
		if code := post(s, a, c).Code; code != 400 {
			t.Errorf("%.30s: esperava 400, veio %d", c, code)
		}
	}
	r := httptest.NewRequest(http.MethodGet, "/api/alexa/chat", nil)
	w := httptest.NewRecorder()
	s.handleChat(w, r)
	if w.Code != 405 {
		t.Errorf("GET: %d", w.Code)
	}
}

func TestAlexaReplyIsCleaned(t *testing.T) {
	s := newTestSvc(func(sid, text string) (string, error) {
		return "**Bom dia**, dona Zete! 😊\n- tome água\n[site](https://x.com)", nil
	})
	w := post(s, "Bearer "+testTok, `{"text":"oi","session_id":"s"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"reply":"Bom dia, dona Zete! tome água site"`) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

func TestAlexaSessionPassedThrough(t *testing.T) {
	var gotSid, gotText string
	s := newTestSvc(func(sid, text string) (string, error) { gotSid, gotText = sid, text; return "ok", nil })
	post(s, "Bearer "+testTok, `{"text":"como estou","session_id":"amzn1.ask.account.AB/../C"}`)
	if gotText != "como estou" || gotSid != "amzn1.ask.account.AB..C" {
		t.Fatalf("sid=%q text=%q", gotSid, gotText)
	}
}

func TestAlexaPendingThenResult(t *testing.T) {
	release := make(chan struct{})
	s := newTestSvc(func(string, string) (string, error) { <-release; return "pronto", nil })
	resp := s.ask("s", "oi", 20*time.Millisecond)
	if !resp.Pending {
		t.Fatal("esperava pending")
	}
	// segunda fala enquanto ocupado continua pendente, sem novo job
	if r := s.ask("s", "oi de novo", 10*time.Millisecond); !r.Pending {
		t.Fatal("esperava pending com sessão ocupada")
	}
	close(release)
	r := s.result("s", time.Second)
	if r.Pending || r.Reply != "pronto" {
		t.Fatalf("%+v", r)
	}
	if r := s.result("s", 10*time.Millisecond); r.Error == "" {
		t.Fatal("resultado deveria ter sido consumido")
	}
}

func TestAlexaChatErrorHidden(t *testing.T) {
	s := newTestSvc(func(string, string) (string, error) { return "", errors.New("segredo interno sk-123") })
	r := s.ask("s", "oi", time.Second)
	if r.Error == "" || strings.Contains(r.Error, "sk-") || r.Reply != "" {
		t.Fatalf("%+v", r)
	}
}

func TestAlexaPanicRecovered(t *testing.T) {
	s := newTestSvc(func(string, string) (string, error) { panic("boom") })
	if r := s.ask("s", "oi", time.Second); r.Error == "" {
		t.Fatalf("%+v", r)
	}
}

func TestCleanForVoiceTruncates(t *testing.T) {
	long := strings.Repeat("Frase curta aqui. ", 100)
	out := cleanForVoice(long)
	if len([]rune(out)) > alexaMaxReplyRune || !strings.HasSuffix(out, ".") {
		t.Fatalf("len=%d %q", len([]rune(out)), out[len(out)-20:])
	}
	if got := cleanForVoice("<think>x</think>Oi"); got != "Oi" {
		t.Fatal(got)
	}
}

func TestLastAssistantText(t *testing.T) {
	msgs := []agent.Message{
		{Role: "user", Content: "a"},
		{Role: "assistant", Content: "velha"},
		{Role: "user", Content: "b"},
		{Role: "assistant", ToolCalls: []agent.ToolCall{{ID: "1"}}, ToolCallID: "1", ToolCallResult: "x"},
		{Role: "assistant", Content: "final"},
	}
	if got := lastAssistantText(msgs); got != "final" {
		t.Fatal(got)
	}
	if got := lastAssistantText(msgs[:3]); got != "" {
		t.Fatalf("não deve pegar resposta de turno anterior: %q", got)
	}
}

func TestAlexaMemoryPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("EVA_ALEXA_MEMORY", "")
	if got, want := alexaMemoryPath(), home+"/.eva/alexa/memory.md"; got != want {
		t.Fatalf("padrão: %s != %s", got, want)
	}
	t.Setenv("EVA_ALEXA_MEMORY", "/x/mae.md")
	if got := alexaMemoryPath(); got != "/x/mae.md" {
		t.Fatalf("env: %s", got)
	}
}

func TestAlexaPromptSemArtigo(t *testing.T) {
	if !strings.Contains(alexaVoicePrompt, "Dona Zete") || !strings.Contains(alexaVoicePrompt, "artigo") {
		t.Fatal("prompt sem persona da mãe")
	}
}
