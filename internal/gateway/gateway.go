// Package gateway implements EVA's own OpenAI-compatible gateway.
//
// The gateway sits between EVA (and any other OpenAI-compatible client) and the
// local CLI proxies:
//
//	EVA / client ──► EVA gateway (:2213) ──► OpenGate (:2211)  (main models)
//	                                      └──► HermesGate (:2212) (auto-free / :free / fallback)
//
// It exposes the same OpenAI routes used by OpenGate and HermesGate
// (GET /v1/models and POST /v1/chat/completions) and forwards Bearer
// authentication, streaming responses and model names. It is intentionally
// small: routing is decided from the requested model name and, when the
// primary upstream fails with a retryable error, the other upstream is tried
// as a fallback.
package gateway

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	// DefaultListen is the loopback address of EVA's gateway. OpenGate uses
	// 2211 and HermesGate uses 2212, so 2213 keeps the three side by side.
	DefaultListen = "127.0.0.1:2213"
	// DefaultOpenGateURL is the OpenGate OpenAI-compatible base URL.
	DefaultOpenGateURL = "http://127.0.0.1:2211/v1"
	// DefaultHermesGateURL is the HermesGate OpenAI-compatible base URL.
	DefaultHermesGateURL = "http://127.0.0.1:2212/v1"
	// DefaultFallbackModel is the HermesGate alias that picks a :free model.
	DefaultFallbackModel = "auto-free"

	maxBodyBytes = 20 << 20 // 20 MiB, enough for EVA's agent requests
)

// Provider describes one OpenAI-compatible upstream.
type Provider struct {
	Name  string // "opengate" or "hermesgate"
	URL   string // base URL ending in /v1
	Token string // optional Bearer token for the upstream
}

// Config configures the EVA gateway.
type Config struct {
	Listen        string
	Token         string // optional Bearer token required from clients
	OpenGate      Provider
	HermesGate    Provider
	Fallback      bool   // try the other upstream when the primary fails
	FallbackModel string // model used when falling back to HermesGate
	Client        *http.Client
}

// Gateway is an OpenAI-compatible reverse proxy with model-based routing.
type Gateway struct {
	cfg    Config
	client *http.Client
	mux    *http.ServeMux
}

// New builds a gateway with sane defaults for empty fields.
func New(cfg Config) *Gateway {
	if strings.TrimSpace(cfg.Listen) == "" {
		cfg.Listen = DefaultListen
	}
	cfg.OpenGate = normalizeProvider(cfg.OpenGate, "opengate", DefaultOpenGateURL)
	cfg.HermesGate = normalizeProvider(cfg.HermesGate, "hermesgate", DefaultHermesGateURL)
	if strings.TrimSpace(cfg.FallbackModel) == "" {
		cfg.FallbackModel = DefaultFallbackModel
	}
	if cfg.Client == nil {
		cfg.Client = &http.Client{Timeout: 0} // per-request timeouts are inherited from the client context
	}
	g := &Gateway{cfg: cfg, client: cfg.Client, mux: http.NewServeMux()}
	g.mux.HandleFunc("/v1/models", g.withAuth(g.handleModels))
	g.mux.HandleFunc("/v1/chat/completions", g.withAuth(g.handleChat))
	g.mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed", "invalid_request_error")
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintln(w, "ok")
	})
	return g
}

func normalizeProvider(p Provider, name, defaultURL string) Provider {
	if strings.TrimSpace(p.Name) == "" {
		p.Name = name
	}
	if strings.TrimSpace(p.URL) == "" {
		p.URL = defaultURL
	}
	p.URL = strings.TrimRight(strings.TrimSpace(p.URL), "/")
	return p
}

// Handler returns the HTTP handler for the gateway.
func (g *Gateway) Handler() http.Handler { return g.mux }

// ListenAddr returns the configured listen address.
func (g *Gateway) ListenAddr() string { return g.cfg.Listen }

// Start binds the configured address and serves in the background. It returns
// the actual listening address (useful when Listen uses port 0).
func (g *Gateway) Start() (string, error) {
	ln, err := net.Listen("tcp", g.cfg.Listen)
	if err != nil {
		return "", err
	}
	addr := ln.Addr().String()
	srv := &http.Server{
		Handler:           g.mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("[GATEWAY] servidor encerrado: %v", err)
		}
	}()
	return addr, nil
}

func (g *Gateway) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.cfg.Token != "" {
			want := "Bearer " + g.cfg.Token
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte(want)) != 1 {
				w.Header().Set("WWW-Authenticate", `Bearer realm="eva-gateway"`)
				writeError(w, http.StatusUnauthorized, "invalid or missing bearer token", "authentication_error")
				return
			}
		}
		next(w, r)
	}
}

type model struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

type modelList struct {
	Object string  `json:"object"`
	Data   []model `json:"data"`
}

func (g *Gateway) handleModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", "invalid_request_error")
		return
	}

	type result struct {
		provider string
		models   []model
		err      error
	}
	ch := make(chan result, 2)
	go func() {
		ms, err := g.fetchModels(r.Context(), g.cfg.OpenGate, r.Header.Get("Authorization"))
		ch <- result{g.cfg.OpenGate.Name, ms, err}
	}()
	go func() {
		ms, err := g.fetchModels(r.Context(), g.cfg.HermesGate, r.Header.Get("Authorization"))
		ch <- result{g.cfg.HermesGate.Name, ms, err}
	}()

	res := make(map[string][]model, 2)
	errs := make(map[string]error, 2)
	for i := 0; i < 2; i++ {
		item := <-ch
		if item.err != nil {
			log.Printf("[GATEWAY] /v1/models %s indisponível: %v", item.provider, item.err)
			errs[item.provider] = item.err
			continue
		}
		res[item.provider] = item.models
	}
	if len(res) == 0 {
		var parts []string
		for name, err := range errs {
			parts = append(parts, name+": "+err.Error())
		}
		writeError(w, http.StatusBadGateway, "upstreams unavailable: "+strings.Join(parts, "; "), "upstream_error")
		return
	}

	seen := map[string]bool{}
	out := make([]model, 0)
	appendUnique := func(ms []model) {
		for _, m := range ms {
			m.ID = strings.TrimSpace(m.ID)
			if m.ID == "" || seen[m.ID] {
				continue
			}
			seen[m.ID] = true
			if m.Object == "" {
				m.Object = "model"
			}
			out = append(out, m)
		}
	}
	appendUnique(res[g.cfg.OpenGate.Name])
	appendUnique(res[g.cfg.HermesGate.Name])
	if _, ok := res[g.cfg.HermesGate.Name]; ok && !seen[DefaultFallbackModel] {
		out = append(out, model{
			ID:      DefaultFallbackModel,
			Object:  "model",
			Created: time.Now().Unix(),
			OwnedBy: "hermesgate",
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(modelList{Object: "list", Data: out})
}

// ProviderHealth is the diagnostic view of one upstream returned by Check.
type ProviderHealth struct {
	URL    string `json:"url"`
	OK     bool   `json:"ok"`
	Models int    `json:"models,omitempty"`
	Error  string `json:"error,omitempty"`
}

// Check probes both upstreams and reports their reachability. It is used by
// EVA's /gateway/status diagnostic endpoint and never exposes tokens.
func (g *Gateway) Check(ctx context.Context) map[string]ProviderHealth {
	type result struct {
		name string
		h    ProviderHealth
	}
	ch := make(chan result, 2)
	probe := func(p Provider) {
		ms, err := g.fetchModels(ctx, p, "")
		h := ProviderHealth{URL: p.URL}
		if err != nil {
			h.Error = err.Error()
		} else {
			h.OK = true
			h.Models = len(ms)
		}
		ch <- result{p.Name, h}
	}
	go probe(g.cfg.OpenGate)
	go probe(g.cfg.HermesGate)
	out := make(map[string]ProviderHealth, 2)
	for i := 0; i < 2; i++ {
		r := <-ch
		out[r.name] = r.h
	}
	return out
}

func (g *Gateway) fetchModels(ctx context.Context, p Provider, incomingAuth string) ([]model, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL+"/models", nil)
	if err != nil {
		return nil, err
	}
	if p.Token != "" {
		req.Header.Set("Authorization", "Bearer "+p.Token)
	} else if incomingAuth != "" {
		req.Header.Set("Authorization", incomingAuth)
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var list modelList
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("resposta inválida: %w", err)
	}
	return list.Data, nil
}

type attempt struct {
	provider Provider
	// model is the model value to send. nil keeps the client's original value;
	// "" removes the model field so the upstream uses its default model.
	model *string
}

func strPtr(s string) *string { return &s }

// plan returns the ordered upstream attempts for a requested model.
func (g *Gateway) plan(requested string) []attempt {
	requested = strings.TrimSpace(requested)
	lower := strings.ToLower(requested)

	var primary attempt
	switch {
	case strings.HasPrefix(lower, "hermesgate/") || strings.HasPrefix(lower, "hermes/"):
		prefixLen := len("hermesgate/")
		if strings.HasPrefix(lower, "hermes/") {
			prefixLen = len("hermes/")
		}
		primary = attempt{provider: g.cfg.HermesGate, model: strPtr(strings.TrimSpace(requested[prefixLen:]))}
	case strings.HasPrefix(lower, "opengate/"):
		// OpenGate knows how to strip its own configured modelPrefix.
		primary = attempt{provider: g.cfg.OpenGate, model: nil}
	case requested == DefaultFallbackModel || strings.HasSuffix(lower, ":free"):
		primary = attempt{provider: g.cfg.HermesGate, model: nil}
	default:
		primary = attempt{provider: g.cfg.OpenGate, model: nil}
	}

	plan := []attempt{primary}
	if !g.cfg.Fallback {
		return plan
	}
	if primary.provider.Name == g.cfg.OpenGate.Name {
		plan = append(plan, attempt{provider: g.cfg.HermesGate, model: strPtr(g.cfg.FallbackModel)})
	} else {
		plan = append(plan, attempt{provider: g.cfg.OpenGate, model: strPtr("")})
	}
	return plan
}

func isRetryableStatus(status int) bool {
	return status == http.StatusTooManyRequests || status >= 500
}

func (g *Gateway) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", "invalid_request_error")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "erro lendo corpo: "+err.Error(), "invalid_request_error")
		return
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(body, &obj); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error(), "invalid_request_error")
		return
	}
	var requestedModel string
	if raw, ok := obj["model"]; ok {
		_ = json.Unmarshal(raw, &requestedModel)
	}
	requestedModel = strings.TrimSpace(requestedModel)

	plan := g.plan(requestedModel)
	var errs []string
	for i, at := range plan {
		payload := body
		if at.model != nil {
			payload, err = rewriteModel(obj, *at.model)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "erro montando requisição: "+err.Error(), "server_error")
				return
			}
		}

		start := time.Now()
		resp, err := g.forwardChat(r, at.provider, payload)
		if err != nil {
			errs = append(errs, at.provider.Name+": "+err.Error())
			log.Printf("[GATEWAY] %s falhou (%s): %v", at.provider.Name, time.Since(start).Round(time.Millisecond), err)
			if r.Context().Err() != nil {
				return
			}
			continue
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			log.Printf("[GATEWAY] POST /v1/chat/completions model=%q provider=%s fallback=%v status=%d (%s)",
				requestedModel, at.provider.Name, i > 0, resp.StatusCode, time.Since(start).Round(time.Millisecond))
			g.writeUpstreamResponse(w, resp, at.provider.Name, i > 0)
			return
		}

		// Non-2xx: only fall back on retryable upstream failures; otherwise the
		// client asked for something invalid and getting another model's answer
		// would hide the real problem.
		if isRetryableStatus(resp.StatusCode) && (i < len(plan)-1 || len(plan) > 1) {
			errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			errs = append(errs, fmt.Sprintf("%s: HTTP %d %s", at.provider.Name, resp.StatusCode, strings.TrimSpace(string(errBody))))
			if i < len(plan)-1 {
				log.Printf("[GATEWAY] %s retornou HTTP %d; tentando próximo upstream", at.provider.Name, resp.StatusCode)
			}
			continue
		}
		log.Printf("[GATEWAY] POST /v1/chat/completions model=%q provider=%s status=%d (%s)",
			requestedModel, at.provider.Name, resp.StatusCode, time.Since(start).Round(time.Millisecond))
		g.writeUpstreamResponse(w, resp, at.provider.Name, i > 0)
		return
	}

	if requestModelEmpty(requestedModel) {
		requestedModel = "(padrão)"
	}
	msg := "todos os upstreams falharam"
	if len(errs) > 0 {
		msg += ": " + strings.Join(errs, "; ")
	}
	writeError(w, http.StatusBadGateway, msg, "upstream_error")
}

func requestModelEmpty(s string) bool { return strings.TrimSpace(s) == "" }

func rewriteModel(obj map[string]json.RawMessage, model string) ([]byte, error) {
	clone := make(map[string]json.RawMessage, len(obj))
	for k, v := range obj {
		clone[k] = v
	}
	if model == "" {
		delete(clone, "model")
	} else {
		raw, err := json.Marshal(model)
		if err != nil {
			return nil, err
		}
		clone["model"] = raw
	}
	return json.Marshal(clone)
}

func (g *Gateway) forwardChat(r *http.Request, p Provider, payload []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, p.URL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for _, h := range []string{"Accept", "X-Session-Id", "X-Auto-Approve"} {
		if v := r.Header.Get(h); v != "" {
			req.Header.Set(h, v)
		}
	}
	if p.Token != "" {
		req.Header.Set("Authorization", "Bearer "+p.Token)
	} else if auth := r.Header.Get("Authorization"); auth != "" {
		req.Header.Set("Authorization", auth)
	}
	return g.client.Do(req)
}

func (g *Gateway) writeUpstreamResponse(w http.ResponseWriter, resp *http.Response, provider string, fallback bool) {
	defer resp.Body.Close()
	for k, vals := range resp.Header {
		if isHopByHop(k) || strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.Header().Set("X-Eva-Gateway-Provider", provider)
	if fallback {
		w.Header().Set("X-Eva-Gateway-Fallback", "true")
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(&flushWriter{w: w}, resp.Body)
}

func isHopByHop(h string) bool {
	switch strings.ToLower(h) {
	case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
		"te", "trailers", "transfer-encoding", "upgrade":
		return true
	}
	return false
}

type flushWriter struct{ w http.ResponseWriter }

func (f *flushWriter) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if fl, ok := f.w.(http.Flusher); ok {
		fl.Flush()
	}
	return n, err
}

func writeError(w http.ResponseWriter, status int, message, typ string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{
			"message": message,
			"type":    typ,
			"code":    fmt.Sprint(status),
		},
	})
}
