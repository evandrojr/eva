package help

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Config é o conteúdo de ~/.eva/matrix.json (permissão 600).
type Config struct {
	Homeserver  string `json:"homeserver"`             // https://matrix.org
	UserID      string `json:"user_id"`                // @eva-zete:matrix.org
	AccessToken string `json:"access_token,omitempty"` // token do bot (ou use password)
	Password    string `json:"password,omitempty"`     // usada só para obter o token
	DeviceID    string `json:"device_id,omitempty"`

	// Destinatário (Júnior).
	Recipient string `json:"recipient"` // @evandrojr-...:gitter.im
	// Ligação e SMS do celular para este número (help.json; não há padrão).
	RecipientPhone string `json:"recipient_phone,omitempty"`
	// Chat do Telegram do Júnior; vazio = primeiro de allowed_users do telegram.json.
	TelegramChatID int64 `json:"telegram_chat_id,omitempty"`
	// Token só para enviar o alerta (help.json), sem ligar o bot: serve para
	// um segundo aparelho (notebook) usar o mesmo bot sem disputar o
	// getUpdates com o celular. Vazio = token do telegram.json.
	TelegramToken string `json:"telegram_token,omitempty"`

	DeviceName string `json:"device_name,omitempty"` // "A56 da dona Zete"

	// Tempos (segundos); 0 = padrão.
	AjudaEscalateSec int `json:"ajuda_escalate_sec,omitempty"` // 300
	CallTimeoutSec   int `json:"call_timeout_sec,omitempty"`   // 60
	DedupeSec        int `json:"dedupe_sec,omitempty"`         // 120

	// Contatos para ligar em sequência na emergência (help.json). Vazio =
	// só recipient_phone. "pending": true = número a confirmar, não liga.
	EmergencyContacts []EmergencyContact `json:"emergency_contacts,omitempty"`

	// Reservado: o dia 1 NÃO liga para o 192 em nenhuma hipótese.
	Emergency192 bool `json:"emergency_192"`

	// Desliga o pedido de ajuda sem apagar a configuração.
	Disabled bool `json:"disabled,omitempty"`
}

// EmergencyContact é uma pessoa para quem o celular liga na emergência.
type EmergencyContact struct {
	Name    string `json:"name"`
	Phone   string `json:"phone"`
	Pending bool   `json:"pending,omitempty"` // número a confirmar: não liga
}

// ConfigPath é ~/.eva/matrix.json.
func ConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".eva", "matrix.json")
}

// LoadConfig lê o arquivo. Devolve os.ErrNotExist se não existir.
func LoadConfig(path string) (Config, error) {
	var c Config
	data, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("matrix.json inválido: %w", err)
	}
	c.Homeserver = strings.TrimRight(strings.TrimSpace(c.Homeserver), "/")
	c.Recipient = strings.TrimSpace(c.Recipient)
	c.RecipientPhone = strings.TrimSpace(c.RecipientPhone)
	return c, nil
}

// SaveConfig grava com permissão 600 (escrita atômica).
func SaveConfig(path string, c Config) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// MatrixReady diz se há o mínimo para falar com o Matrix.
func (c Config) MatrixReady() bool {
	return !c.Disabled && c.Homeserver != "" && c.Recipient != "" &&
		(c.AccessToken != "" || (c.UserID != "" && c.Password != ""))
}

// Client fala a API cliente-servidor do Matrix (v3), só o necessário.
type Client struct {
	cfg       Config
	cfgPath   string
	http      *http.Client
	syncHTTP  *http.Client
	statePath string

	mu     sync.Mutex
	roomID string
	since  string
}

// NewClient cria o cliente. statePath guarda room_id e o token de sync.
func NewClient(cfg Config, cfgPath, statePath string) *Client {
	c := &Client{
		cfg:       cfg,
		cfgPath:   cfgPath,
		statePath: statePath,
		http:      &http.Client{Timeout: 20 * time.Second},
		syncHTTP:  &http.Client{Timeout: 60 * time.Second},
	}
	c.loadState()
	return c
}

func (c *Client) Config() Config { return c.cfg }

type clientState struct {
	RoomID string `json:"room_id"`
	Since  string `json:"since,omitempty"`
}

func (c *Client) loadState() {
	if c.statePath == "" {
		return
	}
	data, err := os.ReadFile(c.statePath)
	if err != nil {
		return
	}
	var st clientState
	if json.Unmarshal(data, &st) == nil {
		c.roomID, c.since = st.RoomID, st.Since
	}
}

func (c *Client) saveStateLocked() {
	if c.statePath == "" {
		return
	}
	data, _ := json.Marshal(clientState{RoomID: c.roomID, Since: c.since})
	os.MkdirAll(filepath.Dir(c.statePath), 0o700)
	os.WriteFile(c.statePath, data, 0o600)
}

// do executa uma chamada autenticada e decodifica a resposta JSON.
func (c *Client) do(ctx context.Context, hc *http.Client, method, path string, query url.Values, body any, out any) error {
	var rd io.Reader
	ctype := ""
	switch b := body.(type) {
	case nil:
	case []byte:
		rd = bytes.NewReader(b)
	default:
		data, err := json.Marshal(b)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(data)
		ctype = "application/json"
	}
	u := c.cfg.Homeserver + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return err
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	if c.cfg.AccessToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.AccessToken)
	}
	return c.exec(hc, req, out)
}

func (c *Client) exec(hc *http.Client, req *http.Request, out any) error {
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode/100 != 2 {
		var e struct {
			Code string `json:"errcode"`
			Msg  string `json:"error"`
		}
		json.Unmarshal(data, &e)
		return &APIError{Status: resp.StatusCode, Code: e.Code, Msg: e.Msg}
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

// APIError é um erro HTTP do homeserver.
type APIError struct {
	Status int
	Code   string
	Msg    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("matrix %d %s: %s", e.Status, e.Code, e.Msg)
}

// EnsureLogin obtém o access_token pela senha, se ainda não houver, e grava
// o token no matrix.json (a senha é removida do arquivo).
func (c *Client) EnsureLogin(ctx context.Context) error {
	if c.cfg.AccessToken != "" {
		return nil
	}
	if c.cfg.UserID == "" || c.cfg.Password == "" {
		return errors.New("matrix.json sem access_token nem user_id+password")
	}
	local := strings.TrimPrefix(c.cfg.UserID, "@")
	if i := strings.Index(local, ":"); i >= 0 {
		local = local[:i]
	}
	req := map[string]any{
		"type":                        "m.login.password",
		"identifier":                  map[string]string{"type": "m.id.user", "user": local},
		"password":                    c.cfg.Password,
		"initial_device_display_name": "EVA (dona Zete)",
	}
	if c.cfg.DeviceID != "" {
		req["device_id"] = c.cfg.DeviceID
	}
	var resp struct {
		AccessToken string `json:"access_token"`
		DeviceID    string `json:"device_id"`
		UserID      string `json:"user_id"`
	}
	if err := c.do(ctx, c.http, "POST", "/_matrix/client/v3/login", nil, req, &resp); err != nil {
		return fmt.Errorf("login: %w", err)
	}
	c.cfg.AccessToken = resp.AccessToken
	c.cfg.DeviceID = resp.DeviceID
	if resp.UserID != "" {
		c.cfg.UserID = resp.UserID
	}
	c.cfg.Password = ""
	if c.cfgPath != "" {
		if err := SaveConfig(c.cfgPath, c.cfg); err != nil {
			return fmt.Errorf("gravar token: %w", err)
		}
	}
	return nil
}

// RoomID devolve a sala direta com o destinatário, criando-a (e convidando)
// na primeira vez.
func (c *Client) RoomID(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.roomID != "" {
		id := c.roomID
		c.mu.Unlock()
		return id, nil
	}
	c.mu.Unlock()
	if err := c.EnsureLogin(ctx); err != nil {
		return "", err
	}
	var resp struct {
		RoomID string `json:"room_id"`
	}
	err := c.do(ctx, c.http, "POST", "/_matrix/client/v3/createRoom", nil, map[string]any{
		"is_direct": true,
		"invite":    []string{c.cfg.Recipient},
		"preset":    "trusted_private_chat",
		"name":      "EVA - dona Zete",
	}, &resp)
	if err != nil {
		return "", fmt.Errorf("criar sala: %w", err)
	}
	c.mu.Lock()
	c.roomID = resp.RoomID
	c.saveStateLocked()
	c.mu.Unlock()
	return resp.RoomID, nil
}

func newTxn() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// SendEvent envia um evento de sala e devolve o event_id.
func (c *Client) SendEvent(ctx context.Context, room, evType string, content any) (string, error) {
	if err := c.EnsureLogin(ctx); err != nil {
		return "", err
	}
	var resp struct {
		EventID string `json:"event_id"`
	}
	p := fmt.Sprintf("/_matrix/client/v3/rooms/%s/send/%s/%s",
		url.PathEscape(room), url.PathEscape(evType), newTxn())
	if err := c.do(ctx, c.http, "PUT", p, nil, content, &resp); err != nil {
		return "", err
	}
	return resp.EventID, nil
}

// SendText envia texto puro (sem formatted_body).
func (c *Client) SendText(ctx context.Context, room, text string) (string, error) {
	return c.SendEvent(ctx, room, "m.room.message", map[string]any{
		"msgtype": "m.text",
		"body":    text,
	})
}

// SendAudio envia o áudio como m.audio (sobe para o repositório de mídia).
func (c *Client) SendAudio(ctx context.Context, room, filename, mime string, data []byte, duration time.Duration) (string, error) {
	if err := c.EnsureLogin(ctx); err != nil {
		return "", err
	}
	var up struct {
		ContentURI string `json:"content_uri"`
	}
	q := url.Values{"filename": {filename}}
	req, err := http.NewRequestWithContext(ctx, "POST", c.cfg.Homeserver+"/_matrix/media/v3/upload?"+q.Encode(), bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", mime)
	req.Header.Set("Authorization", "Bearer "+c.cfg.AccessToken)
	hc := &http.Client{Timeout: 60 * time.Second}
	if err := c.exec(hc, req, &up); err != nil {
		return "", fmt.Errorf("upload: %w", err)
	}
	return c.SendEvent(ctx, room, "m.room.message", map[string]any{
		"msgtype": "m.audio",
		"body":    filename,
		"url":     up.ContentURI,
		"info": map[string]any{
			"mimetype": mime,
			"size":     len(data),
			"duration": duration.Milliseconds(),
		},
	})
}

// Event é o recorte de um evento de timeline que interessa.
type Event struct {
	ID      string
	Type    string
	Sender  string
	Body    string // m.room.message
	MsgType string
	CallID  string // m.call.*
	TS      int64
}

type syncResp struct {
	NextBatch string `json:"next_batch"`
	Rooms     struct {
		Join map[string]struct {
			Timeline struct {
				Events []struct {
					EventID string          `json:"event_id"`
					Type    string          `json:"type"`
					Sender  string          `json:"sender"`
					TS      int64           `json:"origin_server_ts"`
					Content json.RawMessage `json:"content"`
				} `json:"events"`
			} `json:"timeline"`
		} `json:"join"`
	} `json:"rooms"`
}

// Sync faz um long-poll (timeout em ms) e devolve os eventos da sala direta.
// Na primeira chamada sem token só obtém o ponto de partida (eventos
// antigos não são entregues).
func (c *Client) Sync(ctx context.Context, timeoutMS int) ([]Event, error) {
	if err := c.EnsureLogin(ctx); err != nil {
		return nil, err
	}
	room, err := c.RoomID(ctx)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	since := c.since
	c.mu.Unlock()
	q := url.Values{
		"timeout": {fmt.Sprint(timeoutMS)},
		"filter":  {fmt.Sprintf(`{"room":{"rooms":[%q],"timeline":{"limit":20},"state":{"types":[]},"ephemeral":{"types":[]},"account_data":{"types":[]}},"presence":{"types":[]},"account_data":{"types":[]}}`, room)},
	}
	first := since == ""
	if first {
		q.Set("timeout", "0")
	} else {
		q.Set("since", since)
	}
	var sr syncResp
	if err := c.do(ctx, c.syncHTTP, "GET", "/_matrix/client/v3/sync", q, nil, &sr); err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.since = sr.NextBatch
	c.saveStateLocked()
	c.mu.Unlock()
	if first {
		return nil, nil
	}
	var out []Event
	for _, e := range sr.Rooms.Join[room].Timeline.Events {
		ev := Event{ID: e.EventID, Type: e.Type, Sender: e.Sender, TS: e.TS}
		var ct struct {
			Body    string `json:"body"`
			MsgType string `json:"msgtype"`
			CallID  string `json:"call_id"`
		}
		json.Unmarshal(e.Content, &ct)
		ev.Body, ev.MsgType, ev.CallID = ct.Body, ct.MsgType, ct.CallID
		out = append(out, ev)
	}
	return out, nil
}

// Listen roda o sync em laço até ctx acabar, chamando fn para cada evento
// do destinatário (mensagens e resposta/fim de chamada). Erros de rede
// fazem espera crescente (2s a 60s).
func (c *Client) Listen(ctx context.Context, fn func(Event)) {
	backoff := 2 * time.Second
	for ctx.Err() == nil {
		evs, err := c.Sync(ctx, 25000)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < 60*time.Second {
				backoff *= 2
			}
			continue
		}
		backoff = 2 * time.Second
		for _, e := range evs {
			if e.Sender == c.cfg.UserID {
				continue
			}
			fn(e)
		}
		// Primeiro sync (timeout 0) volta logo; evita laço apertado.
		if len(evs) == 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(200 * time.Millisecond):
			}
		}
	}
}

// ── Chamada 1:1 ────────────────────────────────────────────────────────────

// CallInvite devolve uma chamada tocando no Element do destinatário
// (m.call.invite com oferta SDP). Devolve o call_id.
func (c *Client) CallInvite(ctx context.Context, room string, lifetime time.Duration) (string, error) {
	callID := "eva" + newTxn()
	if err := c.CallInviteID(ctx, room, callID, lifetime); err != nil {
		return "", err
	}
	return callID, nil
}

// CallInviteID é CallInvite com um call_id já escolhido. O chamador registra
// a chamada antes de enviar, para não perder um m.call.answer que chegue
// antes do retorno do envio.
func (c *Client) CallInviteID(ctx context.Context, room, callID string, lifetime time.Duration) error {
	_, err := c.SendEvent(ctx, room, "m.call.invite", map[string]any{
		"call_id":  callID,
		"version":  "1",
		"party_id": c.partyID(),
		"lifetime": lifetime.Milliseconds(),
		"offer":    map[string]string{"type": "offer", "sdp": BuildOfferSDP()},
	})
	return err
}

// CallHangup encerra (ou cancela) a chamada.
func (c *Client) CallHangup(ctx context.Context, room, callID, reason string) error {
	_, err := c.SendEvent(ctx, room, "m.call.hangup", map[string]any{
		"call_id":  callID,
		"version":  "1",
		"party_id": c.partyID(),
		"reason":   reason,
	})
	return err
}

func (c *Client) partyID() string {
	if c.cfg.DeviceID != "" {
		return c.cfg.DeviceID
	}
	return "eva"
}
