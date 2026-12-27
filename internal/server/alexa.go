package server

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/eva/agent/internal/agent"
)

// Endpoint de conversa por texto para canais de voz (skill da Alexa).
//
//	POST /api/alexa/chat   {"text": "...", "session_id": "..."} -> {"reply": "...", "pending": false}
//	GET  /api/alexa/result?session_id=...                       -> {"reply": "...", "pending": false}
//
// Autenticação: "Authorization: Bearer <token>". O token vem de EVA_ALEXA_TOKEN
// ou da chave "alexa_token" em ~/.eva/config.json. Sem token (ou com menos de
// 24 caracteres) o endpoint fica desligado (503).

const (
	alexaMinTokenLen  = 24
	alexaMaxBody      = 8 << 10
	alexaMaxTextRunes = 500
	alexaMaxReplyRune = 600
	alexaDefaultWait  = 6000 * time.Millisecond
	alexaMaxWait      = 7000 * time.Millisecond
	alexaStaleJob     = 2 * time.Minute
)

// alexaVoicePrompt é anexado ao prompt de sistema do EVA nas conversas por voz.
// A memória/persona da mãe vem de alexaMemoryPath (padrão ~/.eva/alexa/memory.md).
const alexaVoicePrompt = `CANAL: VOZ (Alexa). Você está falando em voz alta com uma senhora idosa de 87 anos, pós-AVC, que ouve menos do lado esquerdo. Ela não vê texto.
- Responda em português do Brasil, com no máximo 3 frases curtas, em linguagem simples e carinhosa.
- Sem markdown, listas, emojis, links, código ou símbolos. Escreva números e horários como se fala.
- Uma ideia por vez. Se precisar perguntar algo, faça uma única pergunta, no fim.
- Saúde: nunca mude, some ou suspenda doses de remédio. Em dúvida sobre sintomas (tontura forte, fala enrolada, fraqueza de um lado, dor no peito, queda, sangramento), diga com calma para ligar para o Júnior e, se for grave, para o 192.
- Ela é Dona Zete, de Salvador. Trate por Dona Zete ou Zete e fale como em Salvador: nunca use artigo antes de nomes de pessoas (diga "Júnior ligou", não "o Júnior ligou"; "Zete", não "a Zete").
- Use a memória e a rotina de remédios que você já conhece. Não use comandos de terminal nem arquivos neste canal.`

type alexaChatFn func(sessionID, text string) (string, error)

type alexaJob struct {
	done    chan struct{}
	started time.Time
	reply   string
	err     error
}

type alexaService struct {
	token func() string
	chat  alexaChatFn
	mu    sync.Mutex
	jobs  map[string]*alexaJob
}

type alexaRequest struct {
	Text      string `json:"text"`
	SessionID string `json:"session_id"`
	WaitMs    int    `json:"wait_ms"`
}

type alexaResponse struct {
	Reply     string `json:"reply"`
	Pending   bool   `json:"pending"`
	SessionID string `json:"session_id,omitempty"`
	Error     string `json:"error,omitempty"`
}

func newAlexaService(token func() string, chat alexaChatFn) *alexaService {
	return &alexaService{token: token, chat: chat, jobs: map[string]*alexaJob{}}
}

// authorize devolve o status HTTP (0 = ok).
func (s *alexaService) authorize(r *http.Request) int {
	want := s.token()
	if len(want) < alexaMinTokenLen {
		return http.StatusServiceUnavailable
	}
	got := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		return http.StatusUnauthorized
	}
	return 0
}

func writeAlexaJSON(w http.ResponseWriter, code int, v alexaResponse) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func parseWait(ms int) time.Duration {
	if ms <= 0 {
		return alexaDefaultWait
	}
	d := time.Duration(ms) * time.Millisecond
	if d > alexaMaxWait {
		return alexaMaxWait
	}
	return d
}

// ask inicia (ou reaproveita) o trabalho da sessão e espera até wait.
func (s *alexaService) ask(sessionID, text string, wait time.Duration) alexaResponse {
	s.mu.Lock()
	if j, ok := s.jobs[sessionID]; ok {
		select {
		case <-j.done:
			// resultado antigo não lido: descartado, a nova fala vale mais
		default:
			if time.Since(j.started) < alexaStaleJob {
				s.mu.Unlock()
				return alexaResponse{Pending: true, SessionID: sessionID}
			}
		}
	}
	j := &alexaJob{done: make(chan struct{}), started: time.Now()}
	s.jobs[sessionID] = j
	s.mu.Unlock()

	go func() {
		defer close(j.done)
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("[ALEXA] panic: %v", rec)
				j.err = errAlexaInternal
			}
		}()
		j.reply, j.err = s.chat(sessionID, text)
	}()
	return s.await(sessionID, j, wait)
}

// result entrega a resposta de um trabalho pendente.
func (s *alexaService) result(sessionID string, wait time.Duration) alexaResponse {
	s.mu.Lock()
	j, ok := s.jobs[sessionID]
	s.mu.Unlock()
	if !ok {
		return alexaResponse{SessionID: sessionID, Error: "nada pendente"}
	}
	return s.await(sessionID, j, wait)
}

func (s *alexaService) await(sessionID string, j *alexaJob, wait time.Duration) alexaResponse {
	select {
	case <-j.done:
		s.mu.Lock()
		if s.jobs[sessionID] == j {
			delete(s.jobs, sessionID)
		}
		s.mu.Unlock()
		if j.err != nil {
			return alexaResponse{SessionID: sessionID, Error: "falha ao conversar"}
		}
		return alexaResponse{Reply: cleanForVoice(j.reply), SessionID: sessionID}
	case <-time.After(wait):
		return alexaResponse{Pending: true, SessionID: sessionID}
	}
}

type alexaErr string

func (e alexaErr) Error() string { return string(e) }

const errAlexaInternal = alexaErr("erro interno")

func (s *alexaService) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if code := s.authorize(r); code != 0 {
		writeAlexaJSON(w, code, alexaResponse{Error: http.StatusText(code)})
		return
	}
	var req alexaRequest
	body, err := io.ReadAll(io.LimitReader(r.Body, alexaMaxBody+1))
	if err != nil || len(body) > alexaMaxBody || json.Unmarshal(body, &req) != nil {
		writeAlexaJSON(w, http.StatusBadRequest, alexaResponse{Error: "json inválido"})
		return
	}
	req.Text = strings.TrimSpace(req.Text)
	sid := sanitizeSessionID(req.SessionID)
	if req.Text == "" || sid == "" || utf8.RuneCountInString(req.Text) > alexaMaxTextRunes {
		writeAlexaJSON(w, http.StatusBadRequest, alexaResponse{Error: "text e session_id são obrigatórios (texto até 500 caracteres)"})
		return
	}
	writeAlexaJSON(w, http.StatusOK, s.ask(sid, req.Text, parseWait(req.WaitMs)))
}

func (s *alexaService) handleResult(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if code := s.authorize(r); code != 0 {
		writeAlexaJSON(w, code, alexaResponse{Error: http.StatusText(code)})
		return
	}
	sid := sanitizeSessionID(r.URL.Query().Get("session_id"))
	if sid == "" {
		writeAlexaJSON(w, http.StatusBadRequest, alexaResponse{Error: "session_id obrigatório"})
		return
	}
	ms, _ := strconv.Atoi(r.URL.Query().Get("wait_ms"))
	writeAlexaJSON(w, http.StatusOK, s.result(sid, parseWait(ms)))
}

var sessionIDRe = regexp.MustCompile(`[^A-Za-z0-9._:-]`)

// sanitizeSessionID mantém só caracteres seguros e limita o tamanho (64).
func sanitizeSessionID(id string) string {
	id = sessionIDRe.ReplaceAllString(strings.TrimSpace(id), "")
	if len(id) > 64 {
		id = id[len(id)-64:]
	}
	return id
}

var (
	mdLinkRe   = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	urlRe      = regexp.MustCompile(`https?://\S+`)
	codeFence  = regexp.MustCompile("(?s)```.*?```")
	mdMarkRe   = regexp.MustCompile("[*_`#>~|]+")
	bulletRe   = regexp.MustCompile(`(?m)^\s*(?:[-+•]|\d+[.)])\s+`)
	spacesRe   = regexp.MustCompile(`\s+`)
	emojiRe    = regexp.MustCompile(`[\x{1F000}-\x{1FAFF}\x{2600}-\x{27BF}\x{FE0F}\x{200D}]`)
	thinkTagRe = regexp.MustCompile(`(?s)<think>.*?</think>`)
)

// cleanForVoice tira markdown, links, emojis e limita o tamanho para fala.
func cleanForVoice(s string) string {
	s = thinkTagRe.ReplaceAllString(s, "")
	s = codeFence.ReplaceAllString(s, "")
	s = mdLinkRe.ReplaceAllString(s, "$1")
	s = urlRe.ReplaceAllString(s, "")
	s = bulletRe.ReplaceAllString(s, "")
	s = mdMarkRe.ReplaceAllString(s, "")
	s = emojiRe.ReplaceAllString(s, "")
	s = strings.TrimSpace(spacesRe.ReplaceAllString(s, " "))
	if utf8.RuneCountInString(s) <= alexaMaxReplyRune {
		return s
	}
	r := []rune(s)[:alexaMaxReplyRune]
	cut := -1
	for i := len(r) - 1; i > alexaMaxReplyRune/2; i-- {
		if r[i] == '.' || r[i] == '!' || r[i] == '?' {
			cut = i
			break
		}
	}
	if cut >= 0 {
		return string(r[:cut+1])
	}
	return strings.TrimSpace(string(r)) + "."
}

// lastAssistantText devolve o último texto do assistente (ignora saída de ferramentas).
func lastAssistantText(msgs []agent.Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		m := msgs[i]
		if m.Role == "assistant" && m.Content != "" && len(m.ToolCalls) == 0 {
			return m.Content
		}
		if m.Role == "user" {
			break
		}
	}
	return ""
}

func alexaToken() string {
	if t := strings.TrimSpace(os.Getenv("EVA_ALEXA_TOKEN")); t != "" {
		return t
	}
	home, _ := os.UserHomeDir()
	data, err := os.ReadFile(filepath.Join(home, ".eva", "config.json"))
	if err != nil {
		return ""
	}
	var cfg map[string]any
	if json.Unmarshal(data, &cfg) != nil {
		return ""
	}
	t, _ := cfg["alexa_token"].(string)
	return strings.TrimSpace(t)
}

// alexaMemoryPath: arquivo de memória/persona usado só no canal Alexa (a da mãe).
// Ordem: EVA_ALEXA_MEMORY, "alexa_memory" em ~/.eva/config.json, ~/.eva/alexa/memory.md.
// Se o arquivo não existir, o agente cai na memória padrão (~/.eva/default/memory.md).
func alexaMemoryPath() string {
	if p := strings.TrimSpace(os.Getenv("EVA_ALEXA_MEMORY")); p != "" {
		return p
	}
	home, _ := os.UserHomeDir()
	if data, err := os.ReadFile(filepath.Join(home, ".eva", "config.json")); err == nil {
		var cfg map[string]any
		if json.Unmarshal(data, &cfg) == nil {
			if p, _ := cfg["alexa_memory"].(string); strings.TrimSpace(p) != "" {
				return strings.TrimSpace(p)
			}
		}
	}
	return filepath.Join(home, ".eva", "alexa", "memory.md")
}

var (
	alexaAgents   = map[string]*agent.Agent{}
	alexaAgentsMu sync.Mutex
)

// alexaAgentChat usa o mesmo cérebro do EVA (gateway/modelo/chave de ~/.eva/config.json,
// memória padrão em ~/.eva/default/memory.md), sem shell nem arquivos.
func alexaAgentChat(sessionID, text string) (string, error) {
	home, _ := os.UserHomeDir()
	saved := map[string]any{}
	if data, err := os.ReadFile(filepath.Join(home, ".eva", "config.json")); err == nil {
		json.Unmarshal(data, &saved)
	}
	str := func(k string) string { v, _ := saved[k].(string); return v }
	// alexa_gateway/alexa_model/alexa_api_key (opcionais) sobrepõem os do EVA só neste canal:
	// a Alexa corta em ~8 s, então vale apontar para um modelo rápido.
	pick := func(k string) string {
		if v := strings.TrimSpace(str("alexa_" + k)); v != "" {
			return v
		}
		if k == "gateway" {
			return resolveGatewayURL(saved, "gateway")
		}
		return str(k)
	}
	maxCtx := 8000
	if v, ok := saved["max_context_tokens"].(float64); ok && v > 0 {
		maxCtx = int(v)
	}

	memory, _ := os.ReadFile(alexaMemoryPath())

	alexaAgentsMu.Lock()
	ag, ok := alexaAgents[sessionID]
	if !ok {
		ag = agent.New(agent.Config{
			Yes:              true,
			PermInternet:     true,
			Gateway:          pick("gateway"),
			Model:            pick("model"),
			APIKey:           pick("llm_api_key"),
			FirecrawlKey:     str("firecrawl"),
			MaxContextTokens: maxCtx,
			SystemSuffix:     alexaVoicePrompt,
			WorkspaceMemory:  string(memory),
		})
		alexaAgents[sessionID] = ag
	}
	alexaAgentsMu.Unlock()

	// Um job por sessão por vez (garantido por alexaService.ask), então o agente
	// não recebe chamadas concorrentes.
	if err := ag.Execute(text, false); err != nil {
		return "", err
	}
	return lastAssistantText(ag.GetMessages()), nil
}

func registerAlexaHandlers() {
	svc := newAlexaService(alexaToken, alexaAgentChat)
	http.HandleFunc("/api/alexa/chat", svc.handleChat)
	http.HandleFunc("/api/alexa/result", svc.handleResult)

	// Listener dedicado, só com as rotas da Alexa. É este (e não a Web UI inteira,
	// que tem terminal e arquivos) que deve ser exposto por Tailscale Funnel/túnel.
	if addr := strings.TrimSpace(os.Getenv("EVA_ALEXA_ADDR")); addr != "" {
		mux := http.NewServeMux()
		mux.HandleFunc("/api/alexa/chat", svc.handleChat)
		mux.HandleFunc("/api/alexa/result", svc.handleResult)
		srv := &http.Server{
			Addr:              addr,
			Handler:           mux,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      15 * time.Second,
		}
		go func() {
			log.Printf("[ALEXA] listener dedicado em %s", addr)
			if err := srv.ListenAndServe(); err != nil {
				log.Printf("[ALEXA] listener encerrado: %v", err)
			}
		}()
	}
}
