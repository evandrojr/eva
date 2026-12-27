package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/eva/agent/internal/gateway"
)

// The EVA gateway is started together with the EVA server and listens on a
// loopback port of its own (default 127.0.0.1:2213). EVA's channels point their
// LLM calls at it; the gateway routes to OpenGate (default) or HermesGate
// (auto-free / :free / hermesgate/... models), with optional failover.
//
// All settings live in ~/.eva/config.json (flat keys, like the voice_* keys):
//
//	eva_gateway_enabled        bool   (default true)
//	eva_gateway_listen         string (default "127.0.0.1:2213")
//	eva_gateway_token          string (optional Bearer token required from clients)
//	eva_gateway_client         bool   (default true: EVA uses this gateway)
//	eva_gateway_fallback       bool   (default true: try the other upstream on failure)
//	eva_gateway_opengate_url   string (default: the saved "gateway", else 127.0.0.1:2211/v1)
//	eva_gateway_opengate_token string (default: $OPENGATE_TOKEN or saved llm_api_key)
//	eva_gateway_hermesgate_url string (default "http://127.0.0.1:2212/v1")
//	eva_gateway_hermesgate_token string (default: $HERMESGATE_TOKEN)
//	eva_gateway_hermes_model   string (default "auto-free")
const defaultEvaGatewayListen = gateway.DefaultListen

type evaGatewaySettings struct {
	Enabled         bool
	Listen          string
	Token           string
	Client          bool
	Fallback        bool
	OpenGateURL     string
	OpenGateToken   string
	HermesGateURL   string
	HermesGateToken string
	HermesModel     string
}

var (
	evaGatewayMu         sync.RWMutex
	evaGatewayStarted    bool
	evaGatewayActiveURL  string
	evaGatewayActiveInfo evaGatewaySettings
	evaGatewayInstance   *gateway.Gateway
)

func configString(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return strings.TrimSpace(v)
}

func configBoolDefault(m map[string]any, key string, def bool) bool {
	if v, ok := m[key].(bool); ok {
		return v
	}
	return def
}

func envBoolDefault(key string, def bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}

// normalizeOpenAIBase turns a chat-completions URL or base URL into the base
// OpenAI URL (ending in /v1) used by the gateway upstreams.
func normalizeOpenAIBase(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return strings.TrimRight(raw, "/")
	}
	p := strings.TrimRight(u.Path, "/")
	p = strings.TrimSuffix(p, "/chat/completions")
	p = strings.TrimSuffix(p, "/models")
	if p == "" || p == "/" {
		p = "/v1"
	}
	u.Path = p
	u.RawQuery = ""
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/")
}

func listenPort(addr string) string {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return ""
	}
	return port
}

func isSelfGatewayURL(raw, listen string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return false
	}
	lp := listenPort(listen)
	if lp == "" || u.Port() != lp {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "" || host == "localhost" || host == "127.0.0.1" || host == "0.0.0.0" || host == "::1" || host == "::"
}

func loadEvaGatewaySettings(saved map[string]any) evaGatewaySettings {
	s := evaGatewaySettings{
		Enabled:     configBoolDefault(saved, "eva_gateway_enabled", envBoolDefault("EVA_GATEWAY_ENABLED", true)),
		Listen:      configString(saved, "eva_gateway_listen"),
		Token:       configString(saved, "eva_gateway_token"),
		Client:      configBoolDefault(saved, "eva_gateway_client", envBoolDefault("EVA_GATEWAY_CLIENT", true)),
		Fallback:    configBoolDefault(saved, "eva_gateway_fallback", envBoolDefault("EVA_GATEWAY_FALLBACK", true)),
		HermesModel: configString(saved, "eva_gateway_hermes_model"),
	}
	if s.Listen == "" {
		s.Listen = strings.TrimSpace(os.Getenv("EVA_GATEWAY_LISTEN"))
	}
	if s.Listen == "" {
		s.Listen = defaultEvaGatewayListen
	}
	if s.Token == "" {
		s.Token = strings.TrimSpace(os.Getenv("EVA_GATEWAY_TOKEN"))
	}
	if s.HermesModel == "" {
		s.HermesModel = strings.TrimSpace(os.Getenv("EVA_GATEWAY_HERMES_MODEL"))
	}
	if s.HermesModel == "" {
		s.HermesModel = gateway.DefaultFallbackModel
	}

	// OpenGate upstream: explicit override, then the existing "gateway" setting
	// (so existing installs keep working without touching config.json), then
	// the default local OpenGate.
	openGateRaw := configString(saved, "eva_gateway_opengate_url")
	if openGateRaw == "" {
		openGateRaw = strings.TrimSpace(os.Getenv("EVA_GATEWAY_OPENGATE_URL"))
	}
	if openGateRaw == "" {
		savedGateway := configString(saved, "gateway")
		if savedGateway != "" && configString(saved, "gateway_mode") != "direct" && !isSelfGatewayURL(savedGateway, s.Listen) {
			openGateRaw = savedGateway
		}
	}
	if openGateRaw == "" {
		openGateRaw = gateway.DefaultOpenGateURL
	}
	s.OpenGateURL = normalizeOpenAIBase(openGateRaw)

	s.OpenGateToken = configString(saved, "eva_gateway_opengate_token")
	if s.OpenGateToken == "" {
		s.OpenGateToken = strings.TrimSpace(os.Getenv("OPENGATE_TOKEN"))
	}
	if s.OpenGateToken == "" {
		s.OpenGateToken = configString(saved, "llm_api_key")
	}

	s.HermesGateURL = configString(saved, "eva_gateway_hermesgate_url")
	if s.HermesGateURL == "" {
		s.HermesGateURL = strings.TrimSpace(os.Getenv("EVA_GATEWAY_HERMESGATE_URL"))
	}
	if s.HermesGateURL == "" {
		s.HermesGateURL = gateway.DefaultHermesGateURL
	}
	s.HermesGateURL = normalizeOpenAIBase(s.HermesGateURL)

	s.HermesGateToken = configString(saved, "eva_gateway_hermesgate_token")
	if s.HermesGateToken == "" {
		s.HermesGateToken = strings.TrimSpace(os.Getenv("HERMESGATE_TOKEN"))
	}
	return s
}

// readSavedEvaConfig loads ~/.eva/config.json (empty map on any error).
func readSavedEvaConfig() map[string]any {
	saved := map[string]any{}
	home, _ := os.UserHomeDir()
	if data, err := os.ReadFile(filepath.Join(home, ".eva", "config.json")); err == nil {
		_ = json.Unmarshal(data, &saved)
	}
	return saved
}

// clientURLForListen turns the listening address into the URL EVA's own
// channels use to reach the gateway.
func clientURLForListen(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return ""
	}
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/v1/chat/completions"
}

// startEvaGateway starts the embedded gateway once. If it cannot bind (port in
// use, gateway disabled), it logs and leaves EVA using the configured gateway
// directly so the service keeps working.
func startEvaGateway() {
	evaGatewayMu.Lock()
	defer evaGatewayMu.Unlock()
	if evaGatewayStarted {
		return
	}
	evaGatewayStarted = true

	saved := readSavedEvaConfig()
	s := loadEvaGatewaySettings(saved)
	if !s.Enabled {
		log.Printf("[GATEWAY] desligado (eva_gateway_enabled=false)")
		return
	}
	g := gateway.New(gateway.Config{
		Listen: s.Listen,
		Token:  s.Token,
		OpenGate: gateway.Provider{
			Name:  "opengate",
			URL:   s.OpenGateURL,
			Token: s.OpenGateToken,
		},
		HermesGate: gateway.Provider{
			Name:  "hermesgate",
			URL:   s.HermesGateURL,
			Token: s.HermesGateToken,
		},
		Fallback:      s.Fallback,
		FallbackModel: s.HermesModel,
	})
	addr, err := g.Start()
	if err != nil {
		log.Printf("[GATEWAY] não iniciou em %s (seguindo direto no gateway configurado): %v", s.Listen, err)
		return
	}
	clientURL := clientURLForListen(addr)
	if clientURL == "" {
		clientURL = clientURLForListen(s.Listen)
	}
	evaGatewayInstance = g
	evaGatewayActiveInfo = s
	evaGatewayActiveURL = clientURL
	log.Printf("[GATEWAY] OpenAI-compatible em %s (clientes: %s) opengate=%s hermesgate=%s fallback=%v",
		addr, clientURL, s.OpenGateURL, s.HermesGateURL, s.Fallback)
}

// activeEvaGatewayURL returns the gateway client URL when the embedded gateway
// is running, or "".
func activeEvaGatewayURL() string {
	evaGatewayMu.RLock()
	defer evaGatewayMu.RUnlock()
	return evaGatewayActiveURL
}

// effectiveGatewayURL picks the gateway URL for a channel. submitted is an
// explicit request value (may be empty); saved is the config.json map.
// When the embedded gateway is running, EVA's default gateway is routed
// through it without needing to rewrite config.json. An explicit
// alexa_gateway override and gateway_mode="direct" are respected.
func effectiveGatewayURL(saved map[string]any, submitted, key string) string {
	raw := strings.TrimSpace(submitted)
	if raw == "" && saved != nil {
		raw = configString(saved, key)
	}
	// Canais com gateway próprio (ex.: modelo rápido da Alexa no host)
	// continuam usando o override explícito.
	if key == "alexa_gateway" && saved != nil && configString(saved, "alexa_gateway") != "" {
		return configString(saved, "alexa_gateway")
	}
	active := activeEvaGatewayURL()
	if active == "" {
		return raw
	}
	if saved != nil {
		if mode, _ := saved["gateway_mode"].(string); mode == "direct" {
			return raw
		}
		if !configBoolDefault(saved, "eva_gateway_client", envBoolDefault("EVA_GATEWAY_CLIENT", true)) {
			return raw
		}
	}
	return active
}

// resolveGatewayURL returns the effective gateway URL from config.json.
func resolveGatewayURL(saved map[string]any, key string) string {
	return effectiveGatewayURL(saved, "", key)
}

// registerGatewayHandlers exposes EVA's gateway diagnostics on the main web
// server. The gateway itself listens on its own loopback port.
func registerGatewayHandlers() {
	http.HandleFunc("/gateway/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		evaGatewayMu.RLock()
		active := evaGatewayActiveURL != ""
		urlNow := evaGatewayActiveURL
		info := evaGatewayActiveInfo
		instance := evaGatewayInstance
		evaGatewayMu.RUnlock()

		body := map[string]any{
			"enabled":      active,
			"client_url":   urlNow,
			"listen":       info.Listen,
			"opengate":     info.OpenGateURL,
			"hermesgate":   info.HermesGateURL,
			"fallback":     info.Fallback,
			"hermes_model": info.HermesModel,
		}
		if instance != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			body["providers"] = instance.Check(ctx)
			cancel()
		}
		json.NewEncoder(w).Encode(body)
	})
}

// gatewayStatusSummary is used by tests to format a compact status string.
func gatewayStatusSummary() string {
	evaGatewayMu.RLock()
	defer evaGatewayMu.RUnlock()
	if evaGatewayActiveURL == "" {
		return "off"
	}
	return fmt.Sprintf("%s opengate=%s hermesgate=%s", evaGatewayActiveURL, evaGatewayActiveInfo.OpenGateURL, evaGatewayActiveInfo.HermesGateURL)
}
