// Package telegram implements a Telegram bot for EVA using raw HTTP (no external library).
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const apiBase = "https://api.telegram.org/bot"

// ipv4Client força IPv4: em algumas redes móveis o IPv6 para api.telegram.org
// é resetado ("connection reset by peer").
var ipv4Client = &http.Client{Transport: &http.Transport{
	Proxy: http.ProxyFromEnvironment,
	DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "tcp4", addr)
	},
	TLSHandshakeTimeout: 15 * time.Second,
	IdleConnTimeout:     90 * time.Second,
},
	// Maior que o long-poll (30 s): sem isso uma rede travada prende o envio.
	Timeout: 75 * time.Second,
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

// Bot manages the Telegram bot lifecycle.
type Bot struct {
	token    string
	handler  Handler
	mu       sync.Mutex
	running  bool
	cancel   context.CancelFunc
	username string

	intercept Interceptor
}

// Interceptor vê a mensagem antes dos comandos. Devolve true se tratou
// (o handler normal não roda).
type Interceptor func(msg *TGMessage) bool

// SetInterceptor define o interceptador de mensagens.
func (b *Bot) SetInterceptor(fn Interceptor) {
	b.mu.Lock()
	b.intercept = fn
	b.mu.Unlock()
}

// Handler processes incoming messages and returns a reply.
type Handler func(chatID int64, userID int64, text string) string

// New creates a Bot (not started yet).
func New(token string, handler Handler) *Bot {
	return &Bot{token: token, handler: handler}
}

// IsRunning returns whether the polling loop is active.
func (b *Bot) IsRunning() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.running
}

// Username returns the bot's Telegram username (set after TestConnection).
func (b *Bot) Username() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.username
}

// TestConnection calls getMe and returns bot username or error.
func (b *Bot) TestConnection() (string, error) {
	resp, err := b.apiCall("getMe", nil)
	if err != nil {
		return "", err
	}
	result, ok := resp["result"].(map[string]any)
	if !ok {
		return "", fmt.Errorf("unexpected response")
	}
	uname, _ := result["username"].(string)
	b.mu.Lock()
	b.username = uname
	b.mu.Unlock()
	return uname, nil
}

// Start begins the long-polling loop in a goroutine.
func (b *Bot) Start() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.running {
		return fmt.Errorf("already running")
	}
	if b.token == "" {
		return fmt.Errorf("token not configured")
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.cancel = cancel
	b.running = true
	go b.pollLoop(ctx)
	return nil
}

// Stop halts the polling loop.
func (b *Bot) Stop() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.cancel != nil {
		b.cancel()
	}
	b.running = false
}

func (b *Bot) pollLoop(ctx context.Context) {
	offset := 0
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		updates, err := b.getUpdates(offset, 30)
		if err != nil {
			// brief pause on error, then retry
			select {
			case <-ctx.Done():
				return
			default:
			}
			continue
		}
		for _, u := range updates {
			offset = u.UpdateID + 1
			if u.Message == nil {
				continue
			}
			go b.processMessage(u.Message)
		}
	}
}

func (b *Bot) processMessage(msg *TGMessage) {
	b.mu.Lock()
	ic := b.intercept
	b.mu.Unlock()
	if ic != nil && ic(msg) {
		return
	}
	if msg.Text == "" && (msg.Voice != nil || msg.Audio != nil) {
		return // áudio sem interesse para o handler de texto
	}
	reply := b.handler(msg.Chat.ID, msg.From.ID, msg.Text)
	if strings.TrimSpace(reply) == "" {
		return
	}
	b.sendMessage(msg.Chat.ID, reply)
}

// sendMessage sanitizes text to plain text and sends it without parse_mode,
// splitting at the Telegram limit of 4096 characters.
func (b *Bot) sendMessage(chatID int64, text string) error {
	text = SanitizeText(ansiRe.ReplaceAllString(text, ""))
	if text == "" {
		return nil
	}
	for _, part := range splitMessage(text, maxMessageRunes) {
		if _, err := b.apiCall("sendMessage", map[string]any{
			"chat_id": chatID,
			"text":    part,
		}); err != nil {
			return err
		}
	}
	return nil
}

// SendMessage sends a text message to a chat (exported for external notifications).
func (b *Bot) SendMessage(chatID int64, text string) error {
	return b.sendMessage(chatID, text)
}

// SendLocation envia um pin de localização nativo do Telegram.
func (b *Bot) SendLocation(chatID int64, lat, lon, accuracy float64) error {
	p := map[string]any{"chat_id": chatID, "latitude": lat, "longitude": lon}
	if accuracy > 0 && accuracy <= 1500 {
		p["horizontal_accuracy"] = accuracy
	}
	_, err := b.apiCall("sendLocation", p)
	return err
}

// SendFile sends a file notification to a chat (stub — sends filename as message).
func (b *Bot) SendFile(chatID int64, filename string, data []byte) error {
	b.sendMessage(chatID, fmt.Sprintf("📎 %s (%d bytes)", filename, len(data)))
	return nil
}

func (b *Bot) getUpdates(offset, timeout int) ([]Update, error) {
	resp, err := b.apiCall("getUpdates", map[string]any{
		"offset":  offset,
		"timeout": timeout,
		"limit":   100,
	})
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(resp["result"])
	var updates []Update
	json.Unmarshal(raw, &updates)
	return updates, nil
}

func (b *Bot) apiCall(method string, params map[string]any) (map[string]any, error) {
	url := apiBase + b.token + "/" + method
	var body io.Reader
	if params != nil {
		data, _ := json.Marshal(params)
		body = bytes.NewReader(data)
	}
	req, _ := http.NewRequest("POST", url, body)
	req.Header.Set("Content-Type", "application/json")
	client := ipv4Client
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var result map[string]any
	json.NewDecoder(resp.Body).Decode(&result)
	if ok, _ := result["ok"].(bool); !ok {
		desc, _ := result["description"].(string)
		return nil, fmt.Errorf("telegram API error: %s", desc)
	}
	return result, nil
}

// maxMessageRunes is the Telegram limit (4096 characters per message).
const maxMessageRunes = 4096

// splitMessage splits text into parts of at most maxLen characters (runes),
// preferring to break at a newline, then at a space.
func splitMessage(text string, maxLen int) []string {
	r := []rune(text)
	if len(r) <= maxLen {
		return []string{text}
	}
	var parts []string
	for len(r) > 0 {
		if len(r) <= maxLen {
			parts = append(parts, string(r))
			break
		}
		cut := maxLen
		for i := maxLen - 1; i > maxLen/2; i-- {
			if r[i] == '\n' {
				cut = i
				break
			}
		}
		if cut == maxLen {
			for i := maxLen - 1; i > maxLen/2; i-- {
				if r[i] == ' ' {
					cut = i
					break
				}
			}
		}
		parts = append(parts, string(r[:cut]))
		r = r[cut:]
		for len(r) > 0 && (r[0] == '\n' || r[0] == ' ') && cut < maxLen {
			r = r[1:]
			break
		}
	}
	return parts
}

// Telegram update types
type Update struct {
	UpdateID int        `json:"update_id"`
	Message  *TGMessage `json:"message"`
}

type TGMessage struct {
	MessageID int     `json:"message_id"`
	From      TGUser  `json:"from"`
	Chat      TGChat  `json:"chat"`
	Text      string  `json:"text"`
	Voice     *TGFile `json:"voice,omitempty"`
	Audio     *TGFile `json:"audio,omitempty"`
}

// TGFile é uma mensagem de voz ou áudio.
type TGFile struct {
	FileID   string `json:"file_id"`
	Duration int    `json:"duration"`
	FileSize int    `json:"file_size"`
}

type TGUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type TGChat struct {
	ID int64 `json:"id"`
}
