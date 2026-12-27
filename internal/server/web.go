package server

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"embed"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/eva/agent/internal/agent"
	"github.com/eva/agent/internal/telegram"
)

var tgBot *telegram.Bot

// telegramMsgFn returns a function that sends a message via the Telegram bot.
func telegramMsgFn() func(string) error {
	return func(msg string) error {
		if tgBot == nil || !tgBot.IsRunning() {
			return fmt.Errorf("Telegram bot not running")
		}
		cfg := loadTelegramConfig()
		var lastErr error
		for _, uid := range cfg.AllowedUsers {
			if err := tgBot.SendMessage(uid, msg); err != nil {
				lastErr = err
			}
		}
		return lastErr
	}
}

// redactSensitive replaces known sensitive patterns (tokens, keys) with [REDACTED].
func redactSensitive(s string) string {
	// Telegram bot token: digits:digits-alphanum
	re := regexp.MustCompile(`\b\d{8,10}:[\w\-]{30,45}\b`)
	s = re.ReplaceAllString(s, "[REDACTED_TOKEN]")
	// API keys: sk-...
	re2 := regexp.MustCompile(`\bsk-[\w\-]{20,60}\b`)
	s = re2.ReplaceAllString(s, "[REDACTED_API_KEY]")
	// Firecrawl keys: fc-...
	re3 := regexp.MustCompile(`\bfc-[\w\-]{20,60}\b`)
	s = re3.ReplaceAllString(s, "[REDACTED_FC_KEY]")
	return s
}

var sessions = make(map[string]*agent.Agent)
var sessionMutex sync.Mutex

// liveConfigMu protects hot-reloaded config values.
var liveConfigMu sync.RWMutex
var liveConfigLastMod time.Time

// applyLiveConfig reads ~/.eva/config.json and updates runtime state.
func applyLiveConfig(cfgPath string, firstLoad bool) {
	info, err := os.Stat(cfgPath)
	if err != nil {
		return
	}
	if !firstLoad && !info.ModTime().After(liveConfigLastMod) {
		return
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return
	}
	var tmp map[string]any
	if json.Unmarshal(data, &tmp) != nil {
		return
	}
	liveConfigMu.Lock()
	defer liveConfigMu.Unlock()
	liveConfigLastMod = info.ModTime()
	if v, ok := tmp["terminal_enabled"].(bool); ok {
		terminalEnabled = v
	}
	if !firstLoad {
		log.Println("[CONFIG] Configuração recarregada automaticamente")
	}
}

// watchConfig polls ~/.eva/config.json and hot-reloads on change.
func watchConfig(cfgPath string) {
	for {
		time.Sleep(5 * time.Second)
		applyLiveConfig(cfgPath, false)
		spawnVoice() // hot-reload das chaves voice_* (reinicia o ouvido se mudaram)
	}
}

// Run is the main entry point: parse args and dispatch.
func Run(args []string, webFS embed.FS) error {
	cfg, err := ParseArgs(args)
	if err != nil {
		if err.Error() == "flag: help requested" {
			return nil
		}
		return err
	}

	if cfg.Help || cfg.Setup {
		PrintHelp()
		if cfg.Setup {
			fmt.Println("\n--- Setup ---")
			return SetupAPIKeys()
		}
		return nil
	}

	if cfg.Execute == "" && cfg.ExecuteFile == "" && !cfg.Interactive && !cfg.Terminal && !cfg.Web && !cfg.Install {
		return runWebWithConfig(cfg.Port, cfg.Lan, cfg.TerminalEnabled, webFS, cfg.HTTPS, cfg.HTTPSPort)
	}

	if cfg.Web {
		return runWebWithConfig(cfg.Port, cfg.Lan, cfg.TerminalEnabled, webFS, cfg.HTTPS, cfg.HTTPSPort)
	}

	if cfg.Install {
		return InstallService(cfg.Port, cfg.HTTPS, cfg.HTTPSPort)
	}

	startEvaGateway()

	// Load local config
	home, _ := os.UserHomeDir()
	cfgPath := filepath.Join(home, ".eva", "config.json")
	if data, err := os.ReadFile(cfgPath); err == nil {
		var tmp map[string]any
		if json.Unmarshal(data, &tmp) == nil {
			if v, ok := tmp["perm_internet"].(bool); ok {
				cfg.PermInternet = v
			}
			if v, ok := tmp["perm_exec"].(bool); ok {
				cfg.PermExec = v
			}
			if v, ok := tmp["verbose"].(bool); ok {
				cfg.Verbose = v
			}
			if v, ok := tmp["insecure_skip_verify"].(bool); ok {
				cfg.InsecureSkipVerify = v
			}
			// terminal_enabled in config file overrides default (but CLI flag takes precedence)
			if !cfg.TerminalEnabled {
				if v, ok := tmp["terminal_enabled"].(bool); ok {
					cfg.TerminalEnabled = v
				}
			}
			if cfg.Gateway == "" {
				cfg.Gateway = resolveGatewayURL(tmp, "gateway")
			}
			if v, ok := tmp["model"].(string); ok && cfg.Model == "" {
				cfg.Model = v
			}
			if v, ok := tmp["llm_api_key"].(string); ok && cfg.APIKey == "" {
				cfg.APIKey = v
			}
			if v, ok := tmp["firecrawl"].(string); ok && cfg.FirecrawlKey == "" {
				cfg.FirecrawlKey = v
			}
		}
	}

	apiKey := cfg.APIKey
	if apiKey == "" {
		apiKey = os.Getenv("LLM_API_KEY")
	}

	ag := agent.New(agent.Config{
		Model:              cfg.Model,
		Gateway:            cfg.Gateway,
		APIKey:             apiKey,
		Session:            cfg.Session,
		Yes:                cfg.Yes,
		PermRead:           true,
		PermWrite:          true,
		PermInternet:       cfg.PermInternet,
		PermExec:           cfg.PermExec,
		Verbose:            cfg.Verbose,
		InsecureSkipVerify: cfg.InsecureSkipVerify,
		FirecrawlKey:       cfg.FirecrawlKey,
		OnTelegramMsg:      telegramMsgFn(),
		RemindersContext:   reminderContextForAgent,
		RemindersTool:      reminderToolForAgent,
	})

	if cfg.Interactive || cfg.Terminal {
		if cfg.Terminal {
			return ag.Terminal()
		}
		return ag.Interactive()
	}

	task := cfg.Execute
	if cfg.ExecuteFile != "" {
		data, err := os.ReadFile(cfg.ExecuteFile)
		if err != nil {
			return fmt.Errorf("error reading file: %w", err)
		}
		task = string(data)
	}

	return ag.Execute(task, false)
}

func killExistingEvaOnPort(port string) {
	// Verifica se a porta está em uso
	conn, err := net.DialTimeout("tcp", "localhost:"+port, time.Second)
	if err != nil {
		return // porta livre
	}
	conn.Close()

	fmt.Printf("Porta %s em uso — encerrando processo anterior...\n", port)

	// Tenta fuser primeiro (disponível na maioria das distros Linux)
	if out, err := exec.Command("fuser", port+"/tcp").Output(); err == nil {
		pid := strings.TrimSpace(string(out))
		if pid != "" {
			exec.Command("fuser", "-k", port+"/tcp").Run()
			waitPortFree(port)
			return
		}
	}

	// Fallback: lsof
	if out, err := exec.Command("sh", "-c", fmt.Sprintf("lsof -ti tcp:%s -sTCP:LISTEN", port)).Output(); err == nil {
		for _, pid := range strings.Fields(string(out)) {
			exec.Command("kill", pid).Run()
		}
		waitPortFree(port)
		return
	}

	// Fallback: ss
	if out, err := exec.Command("sh", "-c", fmt.Sprintf(`ss -tlnp "sport = :%s" | awk 'NR>1{print $0}' | grep -oP 'pid=\K[0-9]+'`, port)).Output(); err == nil {
		for _, pid := range strings.Fields(string(out)) {
			exec.Command("kill", pid).Run()
		}
		waitPortFree(port)
	}
}

// waitPortFree aguarda até 5s a porta ficar disponível.
func waitPortFree(port string) {
	for i := 0; i < 50; i++ {
		time.Sleep(100 * time.Millisecond)
		conn, err := net.DialTimeout("tcp", "localhost:"+port, 200*time.Millisecond)
		if err != nil {
			return // livre
		}
		conn.Close()
	}
}

func isAllowedPath(absPath string, allowedDirs []string) bool {
	for _, dir := range allowedDirs {
		absDir, _ := filepath.Abs(dir)
		if absPath == absDir || strings.HasPrefix(absPath, absDir+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

type conversationEnvelope struct {
	WorkspaceID   string          `json:"workspace_id,omitempty"`
	WorkspaceName string          `json:"workspace_name,omitempty"`
	Messages      []agent.Message `json:"messages"`
}

func saveConversation(sessionID, workspaceID, workspaceName string, ag *agent.Agent) {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".eva", "conversations")
	if err := os.MkdirAll(dir, 0755); err != nil {
		log.Printf("saveConversation mkdir: %v", err)
		return
	}
	path := filepath.Join(dir, sessionID+".json")
	env := conversationEnvelope{
		WorkspaceID:   workspaceID,
		WorkspaceName: workspaceName,
		Messages:      ag.GetMessages(),
	}
	data, err := json.Marshal(env)
	if err != nil {
		log.Printf("saveConversation marshal: %v", err)
		return
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		log.Printf("saveConversation write: %v", err)
	}
}

func runWeb(port string, lan bool, webFS embed.FS) error {
	return runWebWithConfig(port, lan, false, webFS, false, "11333")
}

// deriveGatewayURL maps a model name to the correct API endpoint URL.
// Used when gateway_mode is "direct" (user selected API direta).
func deriveGatewayURL(model string) string {
	m := strings.ToLower(model)
	switch {
	case strings.HasPrefix(m, "deepseek"):
		return "https://api.deepseek.com/v1/chat/completions"
	case strings.HasPrefix(m, "gpt-4o"):
		return "https://api.openai.com/v1/chat/completions"
	case strings.HasPrefix(m, "gpt-4"):
		return "https://api.openai.com/v1/chat/completions"
	case strings.HasPrefix(m, "gpt-3.5"):
		return "https://api.openai.com/v1/chat/completions"
	case strings.HasPrefix(m, "gpt"):
		return "https://api.openai.com/v1/chat/completions"
	case strings.HasPrefix(m, "o1") || strings.HasPrefix(m, "o3"):
		return "https://api.openai.com/v1/chat/completions"
	case strings.HasPrefix(m, "claude"):
		return "https://api.anthropic.com/v1/messages"
	case strings.HasPrefix(m, "gemini"):
		return "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions"
	case strings.HasPrefix(m, "minimax"):
		return "https://api.minimax.chat/v1/text/chatcompletion_v2"
	default:
		return "http://localhost:1313/v1/chat/completions"
	}
}

// gatewayLogsURL derives the /logs endpoint from a full gateway chat URL.
// e.g. "http://localhost:1313/v1/chat/completions" → "http://localhost:1313/logs"
func gatewayLogsURL(gatewayURL string) string {
	if gatewayURL == "" {
		return "http://localhost:1313/logs"
	}
	u, err := url.Parse(gatewayURL)
	if err != nil {
		return "http://localhost:1313/logs"
	}
	u.Path = "/logs"
	u.RawQuery = ""
	return u.String()
}

// ── Acesso restrito: apenas rede local ou Tailscale ────────────────────────
// O eva não tem autenticação; quando exposto com -lan, qualquer host da rede
// alcançava o painel (inclusive via IPv6 global). Este middleware só libera
// clientes de loopback, da rede local (RFC1918/ULA) ou da Tailscale (CGNAT).

func restrictedHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isAllowedClient(r.RemoteAddr) {
			log.Printf("[NET] bloqueado acesso remoto de %s", r.RemoteAddr)
			http.Error(w, "403 Forbidden — Eva é acessível apenas na rede local ou via Tailscale", http.StatusForbidden)
			return
		}
		http.DefaultServeMux.ServeHTTP(w, r)
	})
}

// isAllowedClient libera apenas origens locais/privadas. Retorna false para
// endereços públicos (ex: IPv6 global, IPv4 público).
func isAllowedClient(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() ||
		ip.IsPrivate() || // RFC1918 (10/8, 172.16/12, 192.168/16) e IPv6 ULA (fc00::/7, inclui Tailscale)
		ip.IsLinkLocalUnicast() ||
		isCGNAT(ip) // 100.64.0.0/10 — Tailscale IPv4
}

// isCGNAT reporta 100.64.0.0/10 (carrier-grade NAT), faixa usada pela Tailscale.
func isCGNAT(ip net.IP) bool {
	ip4 := ip.To4()
	return ip4 != nil && ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127
}

// listenScoped abre os listeners da porta. Com host vazio (-lan) escuta em todas
// as interfaces, dual-stack. Com host "localhost" escuta no loopback IPv4 E IPv6:
// o navegador pode resolver "localhost" para ::1 e, se só houver IPv4 no ar, a
// conexão é recusada (ERR_CONNECTION_REFUSED) mesmo com o eva rodando.
func listenScoped(host, port string) ([]net.Listener, error) {
	if host == "" {
		ln, err := net.Listen("tcp", ":"+port)
		if err != nil {
			return nil, err
		}
		return []net.Listener{ln}, nil
	}
	if host != "localhost" {
		ln, err := net.Listen("tcp", host+":"+port)
		if err != nil {
			return nil, err
		}
		return []net.Listener{ln}, nil
	}

	v4, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		return nil, err
	}
	v6, err6 := net.Listen("tcp", "[::1]:"+port)
	if err6 != nil {
		log.Printf("[NET] loopback IPv6 indisponível (%v); seguindo só com IPv4", err6)
		return []net.Listener{v4}, nil
	}
	return []net.Listener{v4, v6}, nil
}

func runWebWithConfig(port string, lan bool, enableTerminal bool, webFS embed.FS, https bool, httpsPort string) error {
	terminalEnabled = enableTerminal
	killExistingEvaOnPort(port)

	// Hot-reload de ~/.eva/config.json
	home, _ := os.UserHomeDir()
	cfgPath := filepath.Join(home, ".eva", "config.json")
	applyLiveConfig(cfgPath, true) // aplica imediatamente (terminal_enabled sobrescreve flag se já carregado)
	if enableTerminal {
		// flag CLI tem precedência — garantir que não seja revertida pelo config
		terminalEnabled = true
	}
	go watchConfig(cfgPath)
	startEvaGateway()

	logFile, err := os.OpenFile("/tmp/eva.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err == nil {
		log.SetOutput(logFile)
	}

	http.HandleFunc("/favicon.svg", func(w http.ResponseWriter, r *http.Request) {
		data, _ := webFS.ReadFile("web/favicon.svg")
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Write(data)
	})

	http.HandleFunc("/xterm.min.js", func(w http.ResponseWriter, r *http.Request) {
		data, _ := webFS.ReadFile("web/xterm.min.js")
		w.Header().Set("Content-Type", "application/javascript")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Write(data)
	})
	http.HandleFunc("/xterm.css", func(w http.ResponseWriter, r *http.Request) {
		data, _ := webFS.ReadFile("web/xterm.css")
		w.Header().Set("Content-Type", "text/css")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Write(data)
	})
	http.HandleFunc("/xterm-addon-fit.min.js", func(w http.ResponseWriter, r *http.Request) {
		data, _ := webFS.ReadFile("web/xterm-addon-fit.min.js")
		w.Header().Set("Content-Type", "application/javascript")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Write(data)
	})

	http.HandleFunc("/marked.min.js", func(w http.ResponseWriter, r *http.Request) {
		data, _ := webFS.ReadFile("web/marked.min.js")
		w.Header().Set("Content-Type", "application/javascript")
		w.Write(data)
	})

	http.HandleFunc("/config", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		home, _ := os.UserHomeDir()
		data, err := os.ReadFile(filepath.Join(home, ".eva", "config.json"))
		if err != nil {
			json.NewEncoder(w).Encode(map[string]any{"tts_enabled": true})
			return
		}
		var cfg map[string]any
		json.Unmarshal(data, &cfg)
		if _, ok := cfg["tts_enabled"]; !ok {
			cfg["tts_enabled"] = true
		}
		if key, ok := cfg["llm_api_key"].(string); ok && key != "" {
			cfg["llm_api_key_masked"] = telegram.MaskToken(key)
			delete(cfg, "llm_api_key")
		}
		if key, ok := cfg["firecrawl"].(string); ok && key != "" {
			cfg["firecrawl_masked"] = telegram.MaskToken(key)
		}
		json.NewEncoder(w).Encode(cfg)
	})

	http.HandleFunc("/config/save", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			log.Println("[CONFIG-SAVE] Método não é POST")
			return
		}

		log.Println("[CONFIG-SAVE] Recebendo save de config")
		home, _ := os.UserHomeDir()
		cfgDir := filepath.Join(home, ".eva")
		os.MkdirAll(cfgDir, 0755)
		cfgPath := filepath.Join(cfgDir, "config.json")

		// Carrega configuração existente
		cfg := map[string]any{}
		if existing, err := os.ReadFile(cfgPath); err == nil {
			json.Unmarshal(existing, &cfg)
			log.Printf("[CONFIG-SAVE] Config existente carregada: %v", cfg)
		}

		// Atualiza com novos valores do request
		contentType := r.Header.Get("Content-Type")
		log.Printf("[CONFIG-SAVE] Content-Type: %s", contentType)

		if strings.Contains(contentType, "application/json") {
			var updates map[string]any
			if err := json.NewDecoder(r.Body).Decode(&updates); err != nil {
				log.Printf("[CONFIG-SAVE] Erro ao decodificar JSON: %v", err)
				http.Error(w, "bad request", 400)
				return
			}
			log.Printf("[CONFIG-SAVE] JSON recebido: %v", updates)
			for k, v := range updates {
				if s, ok := v.(string); ok && s == "" {
					continue // não sobrescrever com vazio (preserva campo oculto)
				}
				cfg[k] = v
			}
		} else {
			r.ParseForm()
			log.Printf("[CONFIG-SAVE] Form recebido: %v", r.Form)
			if v := r.FormValue("model"); v != "" {
				cfg["model"] = v
			}
			if v := r.FormValue("gateway"); v != "" {
				cfg["gateway"] = v
			}
			if v := r.FormValue("firecrawl"); v != "" {
				cfg["firecrawl"] = v
			}
			if v := r.FormValue("llm_api_key"); v != "" {
				cfg["llm_api_key"] = v
			}
			cfg["perm_internet"] = r.FormValue("perm_internet") == "true"
			cfg["perm_read"] = r.FormValue("perm_read") == "true"
			cfg["perm_write"] = r.FormValue("perm_write") == "true"
			cfg["perm_delete"] = r.FormValue("perm_delete") == "true"
			cfg["perm_exec"] = r.FormValue("perm_exec") == "true"
			cfg["perm_root"] = r.FormValue("perm_root") == "true"
			cfg["verbose"] = r.FormValue("verbose") == "true"
			cfg["insecure_skip_verify"] = r.FormValue("insecure_skip_verify") == "true"
			if v := r.FormValue("tts_provider"); v != "" {
				cfg["tts_provider"] = v
			}
			if v := r.FormValue("supertonic_voice"); v != "" {
				cfg["supertonic_voice"] = v
			}
			cfg["tts_enabled"] = r.FormValue("tts_enabled") == "true"
		}

		log.Printf("[CONFIG-SAVE] Config final: %v", cfg)
		data, _ := json.MarshalIndent(cfg, "", "  ")
		os.WriteFile(cfgPath, data, 0644)
		log.Printf("[CONFIG-SAVE] Config salva em %s", cfgPath)
		w.Write([]byte(`{"ok":true}`))
	})

	http.HandleFunc("/api/tts", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method not allowed", 405)
			return
		}
		var req TTSRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad request", 400)
			return
		}
		if req.Text == "" {
			http.Error(w, "text is required", 400)
			return
		}
		if req.Provider == "" {
			req.Provider = string(TTSHTGo)
		}

		data, contentType, err := Synthesize(req)
		if err != nil {
			log.Printf("[TTS] Error: %v", err)
			http.Error(w, err.Error(), 500)
			return
		}

		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
		w.Write(data)
	})

	http.HandleFunc("/conversations", func(w http.ResponseWriter, r *http.Request) {
		home, _ := os.UserHomeDir()
		dir := filepath.Join(home, ".eva", "conversations")
		os.MkdirAll(dir, 0755)

		if r.Method == "DELETE" {
			id := r.URL.Query().Get("id")
			if id == "" || strings.ContainsAny(id, "/\\..") {
				http.Error(w, "invalid id", 400)
				return
			}
			os.Remove(filepath.Join(dir, id+".json"))
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"ok":true}`))
			return
		}

		filterWS := r.URL.Query().Get("workspace_id")

		entries, err := os.ReadDir(dir)
		if err != nil {
			json.NewEncoder(w).Encode([]map[string]any{})
			return
		}
		var convs []map[string]any
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") && e.Name() != "scheduler.json" {
				id := strings.TrimSuffix(e.Name(), ".json")
				info, _ := e.Info()
				title := id[:min(16, len(id))] + "..."
				wsID := ""
				wsName := ""

				if data, err := os.ReadFile(filepath.Join(dir, e.Name())); err == nil {
					// Try envelope format first, fallback to bare array
					var env conversationEnvelope
					if json.Unmarshal(data, &env) == nil && env.Messages != nil {
						wsID = env.WorkspaceID
						wsName = env.WorkspaceName
						for _, m := range env.Messages {
							if m.Role == "user" {
								if c := strings.TrimSpace(m.Content); c != "" {
									title = c
									break
								}
							}
						}
					} else {
						var msgs []map[string]any
						if json.Unmarshal(data, &msgs) == nil {
							for _, m := range msgs {
								if m["role"] == "user" {
									if c, ok := m["content"].(string); ok && c != "" {
										title = c
										break
									}
								}
							}
						}
					}
				}
				if len(title) > 50 {
					title = title[:50] + "..."
				}

				if filterWS != "" && wsID != filterWS {
					continue
				}

				convs = append(convs, map[string]any{
					"id":             id,
					"time":           info.ModTime().Format("02/01 15:04"),
					"title":          title,
					"workspace_id":   wsID,
					"workspace_name": wsName,
				})
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(convs)
	})

	http.HandleFunc("/conversation", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		id := r.URL.Query().Get("id")
		if id == "" {
			json.NewEncoder(w).Encode(map[string]any{
				"messages":   []agent.Message{},
				"max_tokens": defaultMaxTokens,
			})
			return
		}
		home, _ := os.UserHomeDir()
		path := filepath.Join(home, ".eva", "conversations", id+".json")
		data, err := os.ReadFile(path)
		if err != nil {
			json.NewEncoder(w).Encode(map[string]any{
				"messages":   []agent.Message{},
				"max_tokens": defaultMaxTokens,
			})
			return
		}
		// Load config to get current max_context_tokens
		cfgPath := filepath.Join(home, ".eva", "config.json")
		var maxTokens int
		if cfgData, err := os.ReadFile(cfgPath); err == nil {
			var savedCfg map[string]any
			if json.Unmarshal(cfgData, &savedCfg) == nil {
				if v, ok := savedCfg["max_context_tokens"].(float64); ok && v > 0 {
					maxTokens = int(v)
				}
			}
		}
		if maxTokens <= 0 {
			maxTokens = defaultMaxTokens
		}
		// Try envelope format first
		var env conversationEnvelope
		if json.Unmarshal(data, &env) == nil && env.Messages != nil {
			json.NewEncoder(w).Encode(map[string]any{
				"messages":   env.Messages,
				"max_tokens": maxTokens,
			})
			return
		}
		// Fallback to bare array
		var msgs []agent.Message
		json.Unmarshal(data, &msgs)
		json.NewEncoder(w).Encode(map[string]any{
			"messages":   msgs,
			"max_tokens": maxTokens,
		})
	})

	http.HandleFunc("/conversation/save", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if id == "" {
			http.Error(w, "missing id", 400)
			return
		}
		var msgs []agent.Message
		json.NewDecoder(r.Body).Decode(&msgs)
		home, _ := os.UserHomeDir()
		dir := filepath.Join(home, ".eva", "conversations")
		os.MkdirAll(dir, 0755)
		// Preserve workspace metadata from existing envelope if present
		env := conversationEnvelope{Messages: msgs}
		if existing, err := os.ReadFile(filepath.Join(dir, id+".json")); err == nil {
			var old conversationEnvelope
			if json.Unmarshal(existing, &old) == nil && old.Messages != nil {
				env.WorkspaceID = old.WorkspaceID
				env.WorkspaceName = old.WorkspaceName
			}
		}
		data, _ := json.Marshal(env)
		os.WriteFile(filepath.Join(dir, id+".json"), data, 0644)
		w.Write([]byte(`{"ok":true}`))
	})

	http.HandleFunc("/system-prompt-size", func(w http.ResponseWriter, r *http.Request) {
		cfg := agent.Config{}
		configureReminderAccess(&cfg)
		ag := agent.New(cfg)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]int{"bytes": ag.SystemPromptBytes()})
	})

	// GET/PUT /default/file?file=memory.md|kanban.md|requirements.md
	http.HandleFunc("/default/file", func(w http.ResponseWriter, r *http.Request) {
		file := r.URL.Query().Get("file")
		allowed := map[string]bool{"memory.md": true, "kanban.md": true, "requirements.md": true}
		if !allowed[file] {
			http.Error(w, "invalid file", 400)
			return
		}
		home, _ := os.UserHomeDir()
		dir := filepath.Join(home, ".eva", "default")
		os.MkdirAll(dir, 0755)
		path := filepath.Join(dir, file)

		if r.Method == "GET" {
			data, _ := os.ReadFile(path)
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Write(data)
			return
		}
		if r.Method == "PUT" || r.Method == "POST" {
			var body struct {
				Content string `json:"content"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			os.WriteFile(path, []byte(body.Content), 0644)
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"ok":true}`))
			return
		}
		http.Error(w, "method not allowed", 405)
	})

	http.HandleFunc("/logs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-cache")
		data, err := os.ReadFile("/tmp/eva.log")
		if err != nil {
			json.NewEncoder(w).Encode(map[string]any{"entries": []any{}})
			return
		}
		lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
		var entries []string
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				entries = append(entries, l)
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"entries": entries})
	})

	http.HandleFunc("/gwlogs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-cache")

		// Check gateway mode — skip logs for direct API connections
		cfg := map[string]any{}
		if home, _ := os.UserHomeDir(); home != "" {
			if d, err := os.ReadFile(filepath.Join(home, ".eva", "config.json")); err == nil {
				json.Unmarshal(d, &cfg)
			}
		}
		if mode, _ := cfg["gateway_mode"].(string); mode == "direct" {
			json.NewEncoder(w).Encode(map[string]any{"logs": []any{}, "mode": "direct"})
			return
		}

		// Derive base URL from configured gateway (strip path, append /logs)
		gwURL := r.URL.Query().Get("gateway")
		if gwURL == "" {
			gwURL = agent.GatewayURL
		}
		logsURL := gatewayLogsURL(gwURL)

		resp, err := http.Get(logsURL)
		if err == nil && resp.StatusCode == 200 {
			defer resp.Body.Close()
			data, _ := io.ReadAll(resp.Body)

			// Strip common anti-JSON prefixes like )]}',\n
			data = bytes.TrimPrefix(data, []byte(")]}'\n"))

			// If initial response is JSON that contains a logs endpoint, follow it
			var probe map[string]any
			if json.Unmarshal(data, &probe) == nil {
				// Accept multiple possible keys
				if v, ok := probe["logs_endpoint"]; ok {
					if s, ok2 := v.(string); ok2 && s != "" {
						if r2, e2 := http.Get(s); e2 == nil && r2.StatusCode == 200 {
							b2, _ := io.ReadAll(r2.Body)
							r2.Body.Close()
							data = b2
						}
					}
				} else if v, ok := probe["logs_url"]; ok {
					if s, ok2 := v.(string); ok2 && s != "" {
						if r2, e2 := http.Get(s); e2 == nil && r2.StatusCode == 200 {
							b2, _ := io.ReadAll(r2.Body)
							r2.Body.Close()
							data = b2
						}
					}
				} else if v, ok := probe["endpoint"]; ok {
					if s, ok2 := v.(string); ok2 && s != "" {
						if r2, e2 := http.Get(s); e2 == nil && r2.StatusCode == 200 {
							b2, _ := io.ReadAll(r2.Body)
							r2.Body.Close()
							data = b2
						}
					}
				}
			}

			// If valid JSON, pass through
			if json.Valid(data) {
				w.Write(data)
				return
			}

			// Try NDJSON: split lines and parse each line as JSON
			lines := bytes.Split(bytes.TrimSpace(data), []byte("\n"))
			var arr []any
			ok := true
			for _, L := range lines {
				L = bytes.TrimSpace(L)
				if len(L) == 0 {
					continue
				}
				var v any
				if json.Unmarshal(L, &v) != nil {
					ok = false
					break
				}
				arr = append(arr, v)
			}
			if ok && len(arr) > 0 {
				json.NewEncoder(w).Encode(map[string]any{"logs": arr, "source": "ndjson"})
				return
			}

			// Not JSON — return raw text as lines (similar to journalctl fallback)
			rawLines := strings.Split(strings.TrimSpace(string(data)), "\n")
			json.NewEncoder(w).Encode(map[string]any{"logs": []any{}, "raw": rawLines, "source": "http"})
			return
		}
		if resp != nil {
			resp.Body.Close()
		}

		// Fallback: read via journalctl when HTTP endpoint unavailable (service mode)
		out, jErr := exec.Command("journalctl", "-u", "aigatiator", "-n", "200", "--no-pager", "--output=short-iso").Output()
		if jErr != nil {
			errMsg := "http error"
			if err != nil {
				errMsg = err.Error()
			}
			if jErr != nil {
				errMsg += "; journalctl: " + jErr.Error()
			}
			json.NewEncoder(w).Encode(map[string]any{"logs": []any{}, "error": errMsg, "source": "error"})
			return
		}
		// Return as plain log entries list for the frontend
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		json.NewEncoder(w).Encode(map[string]any{"logs": []any{}, "raw": lines, "source": "journalctl"})
	})

	registerWorkspaceHandlers()
	registerTelegramHandlers()
	registerAlexaHandlers()
	registerGatewayHandlers()
	go startTelegramBotWithRetry()
	registerSchedulerHandlers()
	registerVoiceHandlers()
	registerFileTransferHandlers()
	registerCompactHandler()
	registerTerminalHandlers()

	// Auto-start scheduler
	globalScheduler = NewScheduler()
	globalScheduler.OnTaskResult = func(name, result string, err error) {
		status := "✅"
		redacted := redactSensitive(result)
		var msg string
		if err != nil {
			status = "❌"
			msg = fmt.Sprintf("❌ Agendamento: %s\n\nErro: %v", name, err)
		} else {
			msg = fmt.Sprintf("✅ Agendamento: %s\n\n%s", name, redacted)
		}
		log.Printf("[SCHEDULER] %s %s", status, name)

		// Append to scheduler conversation (full result)
		home, _ := os.UserHomeDir()
		dir := filepath.Join(home, ".eva", "conversations")
		os.MkdirAll(dir, 0755)
		convPath := filepath.Join(dir, "scheduler.json")
		var msgs []agent.Message
		if data, err := os.ReadFile(convPath); err == nil {
			json.Unmarshal(data, &msgs)
		}
		msgs = append(msgs, agent.Message{
			Role:    "system",
			Content: fmt.Sprintf("**[%s]** %s: %s", time.Now().Format("2006-01-02 15:04"), name, redacted),
		})
		data, _ := json.Marshal(msgs)
		os.WriteFile(convPath, data, 0644)

		// Send via Telegram if running
		if tgBot != nil && tgBot.IsRunning() {
			cfg := loadTelegramConfig()
			for _, uid := range cfg.AllowedUsers {
				if sendErr := tgBot.SendMessage(uid, msg); sendErr != nil {
					log.Printf("[SCHEDULER] Telegram send error to %d: %v", uid, sendErr)
				}
			}
		}
	}
	globalScheduler.Start()

	// Ouvido do EVA: wake word + VAD + STT → agente → resposta falada.
	// Ligado por padrão; desative com "voice_enabled": false no config.json.
	go startVoice()

	// Pedido de ajuda ao filho pelo Matrix (config em ~/.eva/matrix.json).
	registerHelpHandlers()
	go startHelp()
	go startDeviceAlert()

	http.HandleFunc("/files/", func(w http.ResponseWriter, r *http.Request) {
		home, _ := os.UserHomeDir()
		allowedDirs := []string{home, "."}

		// Restrict to workspace path if workspace_id provided and allow_outside=false
		if wsID := r.URL.Query().Get("workspace_id"); wsID != "" {
			if ws, err := loadWorkspace(wsID); err == nil && ws.Path != "" && !ws.AllowOutsideWorkspace {
				allowedDirs = []string{ws.Path}
			}
		}

		if r.Method == "GET" {
			path := r.URL.Query().Get("path")
			if path == "" {
				path = "."
			}
			absPath, err := filepath.Abs(path)
			if err != nil {
				http.Error(w, "invalid path", 400)
				return
			}
			if !isAllowedPath(absPath, allowedDirs) {
				http.Error(w, "access denied: path outside allowed directories", 403)
				return
			}
			data, err := os.ReadFile(absPath)
			if err == nil {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				w.Write(data)
				return
			}
			entries, err := os.ReadDir(absPath)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			var files []map[string]any
			for _, e := range entries {
				info, _ := e.Info()
				files = append(files, map[string]any{
					"name":  e.Name(),
					"isDir": e.IsDir(),
					"size":  info.Size(),
				})
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(files)
			return
		}

		if r.Method == "PUT" || r.Method == "POST" {
			path := r.FormValue("path")
			content := r.FormValue("content")
			absPath, err := filepath.Abs(path)
			if err != nil {
				http.Error(w, "invalid path", 400)
				return
			}
			if !isAllowedPath(absPath, allowedDirs) {
				http.Error(w, "access denied: path outside allowed directories", 403)
				return
			}
			err = os.WriteFile(absPath, []byte(content), 0644)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
		}
	})

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			data, _ := webFS.ReadFile("web/index.html")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			w.Write(data)
			return
		}
		if r.Method != "POST" {
			return
		}

		cmd := r.FormValue("command")

		// Pedido de socorro escrito: avisa o filho na hora, sem passar pelo agente.
		if reply, handled := helpTextHook(cmd); handled {
			log.Printf("[HELP] pedido escrito no chat")
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"output": reply, "session_id": r.FormValue("session_id")})
			return
		}

		// Carrega configurações salvas do arquivo
		savedCfg := map[string]any{}
		home, _ := os.UserHomeDir()
		if cfgData, err := os.ReadFile(filepath.Join(home, ".eva", "config.json")); err == nil {
			json.Unmarshal(cfgData, &savedCfg)
		}

		// Usa valor do formulário se presente, senão usa arquivo salvo
		getVal := func(key string) string {
			if v := r.FormValue(key); v != "" {
				return v
			}
			if v, ok := savedCfg[key].(string); ok {
				return v
			}
			// Default values
			if key == "gateway" {
				return "http://localhost:1313/v1/chat/completions"
			}
			if key == "model" {
				return "llama3"
			}
			return ""
		}

		getBool := func(key string) bool {
			if r.FormValue("perm_"+key) == "true" {
				return true
			}
			if v, ok := savedCfg["perm_"+key].(bool); ok {
				return v
			}
			return false
		}

		getInt := func(key string, defaultVal int) int {
			if v := r.FormValue(key); v != "" {
				if n, err := strconv.Atoi(v); err == nil && n > 0 {
					return n
				}
			}
			if v, ok := savedCfg[key].(float64); ok && v > 0 {
				return int(v)
			}
			return defaultVal
		}

		onlyGoalAi := false
		if v, ok := savedCfg["only_goal_on_aigatiator"].(bool); ok {
			onlyGoalAi = v
		}

		model := getVal("model")
		gateway := getVal("gateway")

		// When gateway_mode is "direct", derive API URL from model name
		// instead of using the saved gateway value
		gatewayMode, _ := savedCfg["gateway_mode"].(string)
		if gatewayMode == "direct" {
			gateway = deriveGatewayURL(model)
		} else {
			gateway = effectiveGatewayURL(savedCfg, gateway, "gateway")
		}

		firecrawl := getVal("firecrawl")
		llmKey := getVal("llm_api_key")
		insecure := getBool("insecure_skip_verify")
		permInternet := getBool("internet")
		permRead := getBool("read")
		permWrite := getBool("write")
		permDelete := getBool("delete")
		permExec := getBool("exec")
		permRoot := getBool("root")
		verbose := getBool("verbose")

		sessionID := r.FormValue("session_id")
		if sessionID == "" {
			sessionID = fmt.Sprintf("%d", time.Now().UnixNano())
		}

		agCfg := agent.Config{
			Yes:                  true,
			PermInternet:         permInternet,
			Verbose:              verbose,
			InsecureSkipVerify:   insecure,
			OnTelegramMsg:        telegramMsgFn(),
			OnlyGoalOnAiGatiator: onlyGoalAi,
		}
		if model != "" {
			agCfg.Model = model
		}
		if gateway != "" {
			agCfg.Gateway = gateway
		}
		if firecrawl != "" {
			agCfg.FirecrawlKey = firecrawl
		}
		if llmKey != "" {
			agCfg.APIKey = llmKey
		}
		agCfg.MaxContextTokens = getInt("max_context_tokens", 0)
		agCfg.PermRead = permRead
		agCfg.PermWrite = permWrite
		agCfg.PermDelete = permDelete
		agCfg.PermExec = permExec
		agCfg.PermRoot = permRoot
		configureReminderAccess(&agCfg)

		// Apply workspace context if provided
		wsName := ""
		if wsID := r.FormValue("workspace_id"); wsID != "" {
			if ws, err := loadWorkspace(wsID); err == nil {
				wsName = ws.Name
				if ws.Path != "" {
					agCfg.WorkspacePath = ws.Path
				}
				home, _ := os.UserHomeDir()
				agCfg.WorkspaceEvaDir = filepath.Join(home, ".eva", "workspaces", wsID)
				if mem, err := os.ReadFile(filepath.Join(agCfg.WorkspaceEvaDir, "memory.md")); err == nil {
					agCfg.WorkspaceMemory = string(mem)
				}
			}
		}

		// Notify Telegram when harness blocks a command
		agCfg.OnBlockedCmd = func(blockedCmd, reason string) {
			if tgBot == nil || !tgBot.IsRunning() {
				return
			}
			cfg := loadTelegramConfig()
			msg := fmt.Sprintf("🚫 <b>Comando bloqueado pelo harness</b>\n\n"+
				"<b>Motivo:</b> %s\n\n"+
				"<b>Comando:</b>\n<pre>%s</pre>\n\n"+
				"Execute manualmente se necessário.",
				reason, blockedCmd)
			for _, uid := range cfg.AllowedUsers {
				tgBot.SendMessage(uid, msg)
			}
		}

		sessionMutex.Lock()
		ag := agent.New(agCfg)
		home2, _ := os.UserHomeDir()
		convPath := filepath.Join(home2, ".eva", "conversations", sessionID+".json")
		if convData, err := os.ReadFile(convPath); err == nil {
			var prevMsgs []agent.Message
			if json.Unmarshal(convData, &prevMsgs) == nil {
				ag.SetMessages(prevMsgs)
			} else {
				var env conversationEnvelope
				if json.Unmarshal(convData, &env) == nil && env.Messages != nil {
					ag.SetMessages(env.Messages)
				}
			}
		}
		sessions[sessionID] = ag
		sessionMutex.Unlock()

		// Checkpoint: salva estado atual antes de executar
		// para evitar perda caso o usuário recarregue durante a execução
		saveConversation(sessionID, r.FormValue("workspace_id"), wsName, ag)

		goalMode := false
		if strings.HasPrefix(cmd, "/goal ") {
			goalMode = true
			cmd = strings.TrimPrefix(cmd, "/goal ")
		}

		execErr := ag.Execute(cmd, goalMode)
		var out string
		if execErr != nil {
			out = execErr.Error()
		} else {
			out = ag.GetOutput()
		}

		// Save final state com a resposta da IA
		saveConversation(sessionID, r.FormValue("workspace_id"), wsName, ag)

		w.Header().Set("Content-Type", "application/json")
		maxTokens := agCfg.MaxContextTokens
		if maxTokens <= 0 {
			maxTokens = getMaxTokens(model)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"output":              out,
			"session_id":          sessionID,
			"messages":            ag.GetMessages(),
			"system_prompt_bytes": ag.SystemPromptBytes(),
			"max_tokens":          maxTokens,
		})
	})

	// ── Serve binary for remote install ────────────────────────────────────
	binary, err := os.Executable()
	if err == nil {
		http.HandleFunc("/install/eva", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Disposition", "attachment; filename=eva")
			http.ServeFile(w, r, binary)
		})
	}

	host := "localhost"
	if lan {
		host = ""
	}

	// ── Detect wireless IP and print one-liner for install ────────────────
	if host == "" && binary != "" {
		ip := wirelessIP()
		if ip == "" {
			ip = firstNonLoopbackIP()
		}
		if ip != "" {
			if info, err := os.Stat(binary); err == nil {
				scheme := "http"
				installPort := port
				insecure := ""
				if https {
					scheme = "https"
					installPort = httpsPort
					insecure = "-sk "
				}
				fmt.Println()
				fmt.Println("── Remote Install ───────────────────────────────────")
				fmt.Printf("  Binary: %s (%d bytes)\n", binary, info.Size())
				fmt.Printf("  curl -sL%s%s://%s:%s/install/eva -o /tmp/eva && chmod +x /tmp/eva && sudo /tmp/eva -install\n", insecure, scheme, ip, installPort)
				fmt.Println("─────────────────────────────────────────────────────")
				fmt.Println()
			}
		}
	}

	// Diagnóstico endpoint
	http.HandleFunc("/diag", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		result := map[string]any{}

		// Load config
		home, _ := os.UserHomeDir()
		cfgPath := filepath.Join(home, ".eva", "config.json")
		cfg := map[string]any{}
		if data, err := os.ReadFile(cfgPath); err == nil {
			json.Unmarshal(data, &cfg)
		}

		// Helper to safely get bool from config
		getBool := func(key string) bool {
			v, ok := cfg[key]
			if !ok {
				return false
			}
			switch b := v.(type) {
			case bool:
				return b
			case string:
				return b == "true" || b == "1"
			case float64:
				return b != 0
			default:
				return false
			}
		}

		// Test internet (try a simple HTTP request)
		if getBool("perm_internet") {
			client := &http.Client{Timeout: 5 * time.Second}
			resp, err := client.Get("https://www.google.com")
			if err == nil && resp.StatusCode == 200 {
				result["internet"] = true
				result["internet_detail"] = "Google acessível"
				resp.Body.Close()
			} else {
				result["internet"] = false
				if err != nil {
					result["internet_detail"] = "Erro: " + err.Error()
				} else {
					result["internet_detail"] = "HTTP " + fmt.Sprintf("%d", resp.StatusCode)
				}
			}
		} else {
			result["internet"] = false
			result["internet_detail"] = "Permissão negada"
		}

		// Test Firecrawl
		if fc, ok := cfg["firecrawl"].(string); ok && fc != "" {
			result["firecrawl"] = true
			result["firecrawl_detail"] = "Chave configurada: " + telegram.MaskToken(fc)
		} else {
			result["firecrawl"] = false
			result["firecrawl_detail"] = "Chave não configurada"
		}

		// Test shell execution
		if getBool("perm_exec") {
			result["shell"] = true
			result["shell_detail"] = "Permitido"
		} else {
			result["shell"] = false
			result["shell_detail"] = "Permissão negada"
		}

		// Test file read
		if getBool("perm_read") {
			result["read"] = true
			result["read_detail"] = "Permitido"
		} else {
			result["read"] = false
			result["read_detail"] = "Permissão negada"
		}

		// Test file write
		if getBool("perm_write") {
			result["write"] = true
			result["write_detail"] = "Permitido"
		} else {
			result["write"] = false
			result["write_detail"] = "Permissão negada"
		}

		// Test root access
		if getBool("perm_root") {
			result["root"] = true
			result["root_detail"] = "Permitido"
		} else {
			result["root"] = false
			result["root_detail"] = "Permissão negada"
		}

		// Test gateway
		gateway := "http://localhost:1313/v1/chat/completions"
		if g, ok := cfg["gateway"].(string); ok && g != "" {
			gateway = g
		}
		// When gateway_mode is "direct", derive URL from model
		gatewayMode, _ := cfg["gateway_mode"].(string)
		if gatewayMode == "direct" {
			modelName, _ := cfg["model"].(string)
			gateway = deriveGatewayURL(modelName)
		} else {
			gateway = effectiveGatewayURL(cfg, gateway, "gateway")
		}
		client := &http.Client{Timeout: 5 * time.Second}
		resp, err := client.Get(strings.TrimSuffix(gateway, "/chat/completions"))
		if err == nil {
			result["gateway"] = true
			result["gateway_detail"] = "Acessível: " + gateway
			resp.Body.Close()
		} else {
			result["gateway"] = false
			result["gateway_detail"] = "Erro: " + err.Error()
		}

		json.NewEncoder(w).Encode(result)
	})

	if https {
		// Generate self-signed certificate
		home, _ := os.UserHomeDir()
		certDir := filepath.Join(home, ".eva", "ssl")
		os.MkdirAll(certDir, 0755)
		certPath := filepath.Join(certDir, "cert.pem")
		keyPath := filepath.Join(certDir, "key.pem")

		if err := generateSelfSignedCert(certPath, keyPath); err != nil {
			return fmt.Errorf("erro gerando certificado: %v", err)
		}

		cert, err := tls.LoadX509KeyPair(certPath, keyPath)
		if err != nil {
			return fmt.Errorf("erro carregando certificado: %v", err)
		}

		listeners, err := listenScoped(host, httpsPort)
		if err != nil {
			return fmt.Errorf("erro ouvindo porta %s: %v", httpsPort, err)
		}

		tsCert := loadTailscaleCert(certDir)
		tlsConfig := &tls.Config{
			Certificates: []tls.Certificate{cert},
			GetCertificate: func(hi *tls.ClientHelloInfo) (*tls.Certificate, error) {
				if tsCert != nil && strings.HasSuffix(hi.ServerName, ".ts.net") {
					return tsCert, nil
				}
				return &cert, nil
			},
		}
		tlsLn := func(ln net.Listener) net.Listener {
			return &tlsAwareListener{Listener: ln, tlsConfig: tlsConfig}
		}

		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isAllowedClient(r.RemoteAddr) {
				log.Printf("[NET] bloqueado acesso remoto de %s", r.RemoteAddr)
				http.Error(w, "403 Forbidden — Eva é acessível apenas na rede local ou via Tailscale", http.StatusForbidden)
				return
			}
			if r.TLS == nil && isLoopbackRequest(r) {
				// http://localhost é contexto seguro (mic funciona) e dispensa certificado.
				http.DefaultServeMux.ServeHTTP(w, r)
				return
			}
			if r.TLS == nil {
				http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), http.StatusMovedPermanently)
				return
			}
			http.DefaultServeMux.ServeHTTP(w, r)
		})

		log.Printf("EVA Web HTTPS on https://localhost:%s , HTTP->HTTPS redirect on http://localhost:%s", httpsPort, httpsPort)
		for _, ln := range listeners[:len(listeners)-1] {
			go http.Serve(tlsLn(ln), handler)
		}
		return http.Serve(tlsLn(listeners[len(listeners)-1]), handler)
	}

	log.Printf("EVA Web http://localhost:%s", port)
	listeners, err := listenScoped(host, port)
	if err != nil {
		return fmt.Errorf("erro ouvindo porta %s: %v", port, err)
	}
	handler := restrictedHandler()
	for _, ln := range listeners[:len(listeners)-1] {
		go http.Serve(ln, handler)
	}
	return http.Serve(listeners[len(listeners)-1], handler)
}

// generateSelfSignedCert creates a self-signed certificate if it doesn't exist
func generateSelfSignedCert(certPath, keyPath string) error {
	if _, err := os.Stat(certPath); err == nil {
		return nil // cert already exists
	}

	log.Println("[HTTPS] Gerando certificado auto-assinado...")

	// Generate private key
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return fmt.Errorf("erro gerando chave RSA: %v", err)
	}

	// Prepare certificate template
	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			Organization: []string{"EVA"},
			CommonName:   "localhost",
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}

	// Get local IPs
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok && !ipNet.IP.IsLoopback() {
				if ipNet.IP.To4() != nil || ipNet.IP.To16() != nil {
					template.IPAddresses = append(template.IPAddresses, ipNet.IP)
				}
			}
		}
	}

	// Create certificate
	certDER, err := x509.CreateCertificate(rand.Reader, &template, &template, &priv.PublicKey, priv)
	if err != nil {
		return fmt.Errorf("erro criando certificado: %v", err)
	}

	// Save certificate
	certOut, err := os.Create(certPath)
	if err != nil {
		return fmt.Errorf("erro criando arquivo de certificado: %v", err)
	}
	pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	certOut.Close()

	// Save private key
	keyOut, err := os.Create(keyPath)
	if err != nil {
		return fmt.Errorf("erro criando arquivo de chave: %v", err)
	}
	pem.Encode(keyOut, &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})
	keyOut.Close()

	log.Printf("[HTTPS] Certificado gerado: %s", certPath)
	return nil
}

// bufferedConn wraps net.Conn to replay a previously-read byte.
type bufferedConn struct {
	net.Conn
	buf []byte
}

func (c *bufferedConn) Read(b []byte) (int, error) {
	if len(c.buf) > 0 {
		n := copy(b, c.buf)
		c.buf = c.buf[n:]
		return n, nil
	}
	return c.Conn.Read(b)
}

// tlsAwareListener detects whether an incoming connection speaks TLS or plain
// HTTP and wraps it accordingly, allowing both protocols on the same TCP port.
type tlsAwareListener struct {
	net.Listener
	tlsConfig *tls.Config
}

func (l *tlsAwareListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}

	buf := make([]byte, 1)
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, err = conn.Read(buf)
	if err != nil {
		conn.Close()
		return nil, err
	}
	conn.SetReadDeadline(time.Time{})

	if buf[0] == 0x16 { // TLS handshake record
		return tls.Server(&bufferedConn{Conn: conn, buf: buf}, l.tlsConfig), nil
	}
	return &bufferedConn{Conn: conn, buf: buf}, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ─── Model context window sizes (tokens) ─────────────────────────────────────

var modelMaxTokens = map[string]int{
	"deepseek-chat":     64000,
	"deepseek-reasoner": 64000,
	"deepseek-v3":       64000,
	"deepseek-r1":       64000,
	"gpt-4o":            128000,
	"gpt-4o-mini":       128000,
	"gpt-4-turbo":       128000,
	"gpt-4":             128000,
	"gpt-3.5":           16000,
	"claude-3-5-sonnet": 200000,
	"claude-3-5-haiku":  200000,
	"claude-3-opus":     200000,
	"claude-3-haiku":    200000,
	"claude-3-sonnet":   200000,
	"llama-3":           128000,
	"llama3":            128000,
	"mistral":           32000,
	"mixtral":           32000,
	"gemini-pro":        128000,
	"gemini-flash":      128000,
	"qwen":              128000,
	"minimax":           245000,
}

const defaultMaxTokens = 64000

func getMaxTokens(model string) int {
	model = strings.ToLower(model)
	for k, v := range modelMaxTokens {
		if strings.Contains(model, k) {
			return v
		}
	}
	return defaultMaxTokens
}

// ─── /compact ─────────────────────────────────────────────────────────────────

func registerCompactHandler() {
	http.HandleFunc("/compact", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method not allowed", 405)
			return
		}
		w.Header().Set("Content-Type", "application/json")

		sessionID := r.URL.Query().Get("session_id")
		model := r.URL.Query().Get("model")
		gateway := r.URL.Query().Get("gateway")
		if sessionID == "" {
			http.Error(w, "missing session_id", 400)
			return
		}

		home, _ := os.UserHomeDir()
		convPath := filepath.Join(home, ".eva", "conversations", sessionID+".json")
		convData, err := os.ReadFile(convPath)
		if err != nil {
			http.Error(w, "conversation not found", 404)
			return
		}
		var msgs []agent.Message
		if err := json.Unmarshal(convData, &msgs); err != nil || len(msgs) == 0 {
			http.Error(w, "empty conversation", 400)
			return
		}

		// Build conversation text for summarization
		var sb strings.Builder
		for _, m := range msgs {
			if m.Content != "" {
				sb.WriteString(m.Role + ": " + m.Content + "\n\n")
			}
		}

		gatewayURL := agent.GatewayURL
		if gateway != "" {
			gatewayURL = gateway
		}
		if model == "" {
			model = "deepseek-chat"
		}
		// Get API Key and Insecure setting from saved config for compact handler
		var apiKey string
		var insecureSkipVerify bool
		if cfgData, err := os.ReadFile(filepath.Join(home, ".eva", "config.json")); err == nil {
			var cfg map[string]any
			if json.Unmarshal(cfgData, &cfg) == nil {
				if v, ok := cfg["llm_api_key"].(string); ok {
					apiKey = v
				}
				if v, ok := cfg["insecure_skip_verify"].(bool); ok {
					insecureSkipVerify = v
				}
				if mode, _ := cfg["gateway_mode"].(string); mode != "direct" {
					gatewayURL = effectiveGatewayURL(cfg, gateway, "gateway")
				}
			}
		}
		if gatewayURL == "" {
			gatewayURL = agent.GatewayURL
		}

		summaryPrompt := []map[string]any{
			{"role": "system", "content": "You are a helpful assistant. Summarize the following conversation into a compact but complete summary that preserves all important facts, decisions, code snippets, file paths, and context. Write in the same language as the conversation. Be thorough but concise."},
			{"role": "user", "content": "Summarize this conversation:\n\n" + sb.String()},
		}

		reqBody, _ := json.Marshal(map[string]any{
			"model":       model,
			"messages":    summaryPrompt,
			"max_tokens":  2000,
			"temperature": 0.3,
			"stream":      false, // alguns gateways (ex: omniroute) assumem streaming se omitido
		})

		httpReq, err := http.NewRequest("POST", gatewayURL, strings.NewReader(string(reqBody)))
		if err != nil {
			http.Error(w, "failed to create request: "+err.Error(), 500)
			return
		}
		httpReq.Header.Set("Content-Type", "application/json")
		if apiKey != "" {
			httpReq.Header.Set("Authorization", "Bearer "+apiKey)
		}

		tr := &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify:       insecureSkipVerify,
				MinVersion:               tls.VersionTLS12,
				PreferServerCipherSuites: true,
			},
		}
		client := &http.Client{Timeout: 60 * time.Second, Transport: tr}
		resp, err := client.Do(httpReq)
		if err != nil {
			http.Error(w, "LLM request failed: "+err.Error(), 502)
			return
		}
		defer resp.Body.Close()

		var llmResp struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&llmResp); err != nil || len(llmResp.Choices) == 0 {
			http.Error(w, "invalid LLM response", 502)
			return
		}
		summary := llmResp.Choices[0].Message.Content

		// Replace conversation with summary
		compacted := []agent.Message{
			{Role: "user", Content: "[Resumo da conversa anterior — contexto compactado]"},
			{Role: "assistant", Content: summary},
		}
		sessionMutex.Lock()
		if ag, ok := sessions[sessionID]; ok {
			ag.SetMessages(compacted)
		}
		sessionMutex.Unlock()

		data, _ := json.Marshal(compacted)
		os.WriteFile(convPath, data, 0644)

		json.NewEncoder(w).Encode(map[string]any{
			"messages": compacted,
			"summary":  summary,
		})
	})
}

// ─── File Transfer ────────────────────────────────────────────────────────────

const maxUploadSize = 50 << 20 // 50 MB

func registerFileTransferHandlers() {
	home, _ := os.UserHomeDir()
	uploadsDir := filepath.Join(home, ".eva", "uploads")
	os.MkdirAll(uploadsDir, 0755)

	// POST /upload — multipart file upload
	http.HandleFunc("/upload", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method not allowed", 405)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
		if err := r.ParseMultipartForm(maxUploadSize); err != nil {
			http.Error(w, "file too large (max 50MB)", 400)
			return
		}

		destDir := r.FormValue("path")
		if destDir == "" {
			destDir = uploadsDir
		}
		absDir, err := filepath.Abs(destDir)
		if err != nil {
			http.Error(w, "invalid path", 400)
			return
		}
		allowedDirs := []string{home, "."}
		if !isAllowedPath(absDir, allowedDirs) {
			http.Error(w, "access denied", 403)
			return
		}
		os.MkdirAll(absDir, 0755)

		file, header, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "missing file field", 400)
			return
		}
		defer file.Close()

		// Sanitize filename
		filename := filepath.Base(header.Filename)
		if filename == "" || filename == "." {
			http.Error(w, "invalid filename", 400)
			return
		}
		destPath := filepath.Join(absDir, filename)

		out, err := os.Create(destPath)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		defer out.Close()
		io.Copy(out, file)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"path": destPath, "name": filename})
	})

	// GET /download?path=... — stream file download
	http.HandleFunc("/download", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Query().Get("path")
		if path == "" {
			http.Error(w, "missing path", 400)
			return
		}
		absPath, err := filepath.Abs(path)
		if err != nil {
			http.Error(w, "invalid path", 400)
			return
		}
		allowedDirs := []string{home, "."}
		if !isAllowedPath(absPath, allowedDirs) {
			http.Error(w, "access denied", 403)
			return
		}
		filename := filepath.Base(absPath)
		w.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeFile(w, r, absPath)
	})
}

// telegramAgentFn creates an agent function that reads saved config for gateway/model/api_key.
func telegramAgentFn() func(chatID int64, sessionID string, text string, goalMode bool) string {
	// ... (savedCfg loading same)
	savedCfg := map[string]any{}
	home, _ := os.UserHomeDir()
	if cfgData, err := os.ReadFile(filepath.Join(home, ".eva", "config.json")); err == nil {
		json.Unmarshal(cfgData, &savedCfg)
	}

	gateway := resolveGatewayURL(savedCfg, "gateway")
	model, _ := savedCfg["model"].(string)
	apiKey, _ := savedCfg["llm_api_key"].(string)
	firecrawl, _ := savedCfg["firecrawl"].(string)
	onlyGoalAi := false
	if v, ok := savedCfg["only_goal_on_aigatiator"].(bool); ok {
		onlyGoalAi = v
	}
	maxCtx := 0
	if v, ok := savedCfg["max_context_tokens"].(float64); ok && v > 0 {
		maxCtx = int(v)
	}

	return func(chatID int64, sessionID string, text string, goalMode bool) string {
		agCfg := agent.Config{
			Yes:                  true,
			PermRead:             true,
			PermWrite:            true,
			PermInternet:         true,
			Gateway:              gateway,
			Model:                model,
			APIKey:               apiKey,
			FirecrawlKey:         firecrawl,
			MaxContextTokens:     maxCtx,
			OnTelegramMsg:        telegramMsgFn(),
			OnlyGoalOnAiGatiator: onlyGoalAi,
			PlainTextOutput:      true,
		}
		configureReminderAccess(&agCfg)
		sessionMutex.Lock()
		ag, ok := sessions[sessionID]
		if !ok {
			ag = agent.New(agCfg)
			sessions[sessionID] = ag
		}
		sessionMutex.Unlock()
		if err := ag.Execute(text, goalMode); err != nil {
			return err.Error()
		}
		return ag.GetOutput()
	}
}

// startTelegramBotWithRetry tenta subir o bot até conseguir: a rede pode
// ainda não estar pronta na partida (ex.: celular, DNS com timeout).
func startTelegramBotWithRetry() {
	if loadTelegramConfig().Token == "" {
		return
	}
	for i := 0; i < 20; i++ {
		if tryStartTelegramBot() {
			return
		}
		time.Sleep(time.Duration(10+5*min(i, 6)) * time.Second)
	}
}

// tryStartTelegramBot auto-starts the Telegram bot if configured.
func tryStartTelegramBot() bool {
	cfg := loadTelegramConfig()
	if cfg.Token == "" {
		return true
	}
	agentFn := telegramAgentFn()
	handler := telegram.NewCommandHandler(nil, cfg.AllowedUsers, agentFn, nil)
	handler.SetSpeakFn(telegramSpeakFn)
	handler.SetVolumeFn(volumeCommand)
	handler.SetLocationFn(telegramLocationFn)
	handler.SetRemindersFn(remindersCommand)
	bot := telegram.New(cfg.Token, handler.Handle)
	bot.SetInterceptor(telegramHelpInterceptor)
	uname, err := bot.TestConnection()
	if err != nil {
		log.Printf("[TELEGRAM] Auto-start failed: %s", strings.ReplaceAll(err.Error(), cfg.Token, "<token>"))
		return false
	}
	if tgBot != nil && tgBot.IsRunning() {
		tgBot.Stop()
	}
	tgBot = bot
	bot.Start()
	log.Printf("[TELEGRAM] Bot @%s started automatically", uname)
	return true
}

type telegramConfig struct {
	Token        string  `json:"token"`
	AllowedUsers []int64 `json:"allowed_users"`
}

func telegramConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".eva", "telegram.json")
}

func loadTelegramConfig() telegramConfig {
	var cfg telegramConfig
	data, err := os.ReadFile(telegramConfigPath())
	if err == nil {
		json.Unmarshal(data, &cfg)
	}
	return cfg
}

func saveTelegramConfig(cfg telegramConfig) error {
	data, _ := json.MarshalIndent(cfg, "", "  ")
	home, _ := os.UserHomeDir()
	os.MkdirAll(filepath.Join(home, ".eva"), 0755)
	return os.WriteFile(telegramConfigPath(), data, 0600)
}

func registerTelegramHandlers() {
	// GET /telegram/config — return masked token + allowed users
	// POST /telegram/config — save token + allowed users
	http.HandleFunc("/telegram/config", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "POST" {
			var body struct {
				Token        string  `json:"token"`
				AllowedUsers []int64 `json:"allowed_users"`
			}
			json.NewDecoder(r.Body).Decode(&body)
			cfg := loadTelegramConfig()
			if body.Token != "" {
				cfg.Token = body.Token
			}
			if body.AllowedUsers != nil {
				cfg.AllowedUsers = body.AllowedUsers
			}
			if err := saveTelegramConfig(cfg); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{
				"ok":            true,
				"token_masked":  telegram.MaskToken(cfg.Token),
				"allowed_users": cfg.AllowedUsers,
			})
			return
		}
		cfg := loadTelegramConfig()
		json.NewEncoder(w).Encode(map[string]any{
			"token_masked":  telegram.MaskToken(cfg.Token),
			"has_token":     cfg.Token != "",
			"allowed_users": cfg.AllowedUsers,
		})
	})

	// GET /telegram/status
	http.HandleFunc("/telegram/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		running := tgBot != nil && tgBot.IsRunning()
		username := ""
		if tgBot != nil {
			username = tgBot.Username()
		}
		json.NewEncoder(w).Encode(map[string]any{
			"running":  running,
			"username": username,
		})
	})

	// POST /telegram/start
	http.HandleFunc("/telegram/start", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "POST" {
			http.Error(w, "method not allowed", 405)
			return
		}
		cfg := loadTelegramConfig()
		if cfg.Token == "" {
			http.Error(w, "token not configured", 400)
			return
		}

		agentFn := telegramAgentFn()
		handler := telegram.NewCommandHandler(nil, cfg.AllowedUsers, agentFn, nil)
		handler.SetSpeakFn(telegramSpeakFn)
		handler.SetVolumeFn(volumeCommand)
		handler.SetLocationFn(telegramLocationFn)
		handler.SetRemindersFn(remindersCommand)
		bot := telegram.New(cfg.Token, handler.Handle)
		bot.SetInterceptor(telegramHelpInterceptor)

		uname, err := bot.TestConnection()
		if err != nil {
			http.Error(w, "bot connection failed: "+err.Error(), 400)
			return
		}
		if tgBot != nil && tgBot.IsRunning() {
			tgBot.Stop()
		}
		tgBot = bot
		bot.Start()
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "username": uname})
	})

	// POST /telegram/stop
	http.HandleFunc("/telegram/stop", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "POST" {
			http.Error(w, "method not allowed", 405)
			return
		}
		if tgBot != nil {
			tgBot.Stop()
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	})

	// POST /telegram/test — send test message to allowed users
	http.HandleFunc("/telegram/test", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "POST" {
			http.Error(w, "method not allowed", 405)
			return
		}
		if tgBot == nil || !tgBot.IsRunning() {
			http.Error(w, "bot not running", 400)
			return
		}
		cfg := loadTelegramConfig()
		errs := []string{}
		for _, uid := range cfg.AllowedUsers {
			if err := tgBot.SendMessage(uid, "🧪 Mensagem de teste do EVA — "+time.Now().Format("15:04:05")); err != nil {
				errs = append(errs, fmt.Sprintf("user %d: %v", uid, err))
			}
		}
		if len(errs) > 0 {
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "errors": errs})
		} else {
			json.NewEncoder(w).Encode(map[string]any{"ok": true})
		}
	})
}

// ─── Allowed users parsing helper ────────────────────────────────────────────

func parseAllowedUsers(s string) []int64 {
	var out []int64
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if n, err := strconv.ParseInt(part, 10, 64); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func wirelessIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if len(iface.Name) >= 2 && iface.Name[:2] == "wl" {
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, addr := range addrs {
				if ipNet, ok := addr.(*net.IPNet); ok {
					if ip := ipNet.IP.To4(); ip != nil && !ip.IsLoopback() {
						return ip.String()
					}
				}
			}
		}
	}
	return ""
}

func firstNonLoopbackIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok {
				if ip := ipNet.IP.To4(); ip != nil && !ip.IsLoopback() {
					return ip.String()
				}
			}
		}
	}
	return ""
}

// isLoopbackRequest informa se a requisição vem do próprio host e usa localhost/127.0.0.1.
func isLoopbackRequest(r *http.Request) bool {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(ip).IsLoopback() {
		return false
	}
	h, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		h = r.Host
	}
	return h == "localhost" || h == "127.0.0.1" || h == "[::1]" || h == "::1"
}

// loadTailscaleCert obtém (via `tailscale cert`) um certificado confiável para o
// domínio .ts.net desta máquina. Retorna nil se o Tailscale não estiver disponível.
func loadTailscaleCert(certDir string) *tls.Certificate {
	out, err := exec.Command("tailscale", "status", "--json").Output()
	if err != nil {
		return nil
	}
	var st struct {
		CertDomains []string
	}
	if json.Unmarshal(out, &st) != nil || len(st.CertDomains) == 0 {
		return nil
	}
	domain := st.CertDomains[0]
	crt := filepath.Join(certDir, "ts.crt")
	key := filepath.Join(certDir, "ts.key")
	if b, err := exec.Command("tailscale", "cert", "--cert-file", crt, "--key-file", key, domain).CombinedOutput(); err != nil {
		log.Printf("[HTTPS] tailscale cert falhou: %v: %s", err, strings.TrimSpace(string(b)))
		return nil
	}
	c, err := tls.LoadX509KeyPair(crt, key)
	if err != nil {
		return nil
	}
	log.Printf("[HTTPS] certificado Tailscale ativo para %s", domain)
	return &c
}
