package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type fakeUpstream struct {
	srv    *httptest.Server
	mu     sync.Mutex
	paths  []string
	auths  []string
	bodies []map[string]any
	models []model
	status int
	body   string
	sse    bool
}

func newFakeUpstream(t *testing.T, models []model, status int, body string) *fakeUpstream {
	t.Helper()
	f := &fakeUpstream{models: models, status: status, body: body}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.paths = append(f.paths, r.URL.Path)
		f.auths = append(f.auths, r.Header.Get("Authorization"))
		f.mu.Unlock()
		switch r.URL.Path {
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(modelList{Object: "list", Data: f.models})
		case "/v1/chat/completions":
			raw, _ := io.ReadAll(r.Body)
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			f.mu.Lock()
			f.bodies = append(f.bodies, m)
			st, b, sse := f.status, f.body, f.sse
			f.mu.Unlock()
			if sse {
				w.Header().Set("Content-Type", "text/event-stream")
				w.WriteHeader(http.StatusOK)
				fmt.Fprint(w, b)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(st)
			fmt.Fprint(w, b)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeUpstream) set(status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status = status
	f.body = body
}

func (f *fakeUpstream) lastBody() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.bodies) == 0 {
		return nil
	}
	return f.bodies[len(f.bodies)-1]
}

func (f *fakeUpstream) chatCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.bodies)
}

func okChat(model, content string) string {
	return fmt.Sprintf(`{"id":"chatcmpl-1","object":"chat.completion","model":%q,"choices":[{"index":0,"message":{"role":"assistant","content":%q},"finish_reason":"stop"}]}`, model, content)
}

func newTestGateway(t *testing.T, opengate, hermesgate *fakeUpstream) *Gateway {
	t.Helper()
	return New(Config{
		Listen: "127.0.0.1:0",
		OpenGate: Provider{
			Name:  "opengate",
			URL:   opengate.srv.URL + "/v1",
			Token: "opengate-secret",
		},
		HermesGate: Provider{
			Name:  "hermesgate",
			URL:   hermesgate.srv.URL + "/v1",
			Token: "hermes-secret",
		},
		Fallback: true,
	})
}

func doReq(h http.Handler, method, path, body, auth string) *httptest.ResponseRecorder {
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestPlanRoutesByModel(t *testing.T) {
	og := &fakeUpstream{srv: httptest.NewServer(http.NotFoundHandler())}
	hg := &fakeUpstream{srv: httptest.NewServer(http.NotFoundHandler())}
	g := newTestGateway(t, og, hg)
	cases := []struct {
		model       string
		first       string
		firstModel  string
		wantModel   bool // whether first attempt rewrites model
		second      string
		secondModel string
	}{
		{"", "opengate", "", false, "hermesgate", "auto-free"},
		{"qwen3.8-max", "opengate", "", false, "hermesgate", "auto-free"},
		{"opengate/bailian-cli/qwen3.8-max", "opengate", "", false, "hermesgate", "auto-free"},
		{"auto-free", "hermesgate", "", false, "opengate", ""},
		{"hermesgate/auto-free", "hermesgate", "auto-free", true, "opengate", ""},
		{"hermes/upstage/solar-mini-4-5:free", "hermesgate", "upstage/solar-mini-4-5:free", true, "opengate", ""},
		{"upstage/solar-mini-4-5:free", "hermesgate", "", false, "opengate", ""},
	}
	for _, tc := range cases {
		plan := g.plan(tc.model)
		if len(plan) != 2 {
			t.Fatalf("model %q: plan len = %d", tc.model, len(plan))
		}
		if plan[0].provider.Name != tc.first || plan[1].provider.Name != tc.second {
			t.Errorf("model %q: providers = %s/%s, want %s/%s", tc.model, plan[0].provider.Name, plan[1].provider.Name, tc.first, tc.second)
		}
		if (plan[0].model != nil) != tc.wantModel {
			t.Errorf("model %q: first rewrite = %v, want %v", tc.model, plan[0].model != nil, tc.wantModel)
		}
		if plan[0].model != nil && *plan[0].model != tc.firstModel {
			t.Errorf("model %q: first model = %q, want %q", tc.model, *plan[0].model, tc.firstModel)
		}
		if plan[1].model == nil || *plan[1].model != tc.secondModel {
			t.Errorf("model %q: second model = %v, want %q", tc.model, plan[1].model, tc.secondModel)
		}
	}
	if q := g.plan("auto-free"); q[0].model != nil {
		t.Fatalf("auto-free sem prefixo deve ser encaminhado como veio")
	}
}

func TestHandleModelsAggregatesBothProviders(t *testing.T) {
	og := newFakeUpstream(t, []model{{ID: "qwen3.8-max", Object: "model", OwnedBy: "opengate"}, {ID: "opencode/big-pickle"}}, 200, "")
	hg := newFakeUpstream(t, []model{{ID: "upstage/solar-mini-4-5:free", Object: "model", OwnedBy: "hermes"}}, 200, "")
	g := newTestGateway(t, og, hg)

	w := doReq(g.Handler(), http.MethodGet, "/v1/models", "", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	var got modelList
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, m := range got.Data {
		ids = append(ids, m.ID)
	}
	joined := strings.Join(ids, ",")
	for _, want := range []string{"qwen3.8-max", "opencode/big-pickle", "upstage/solar-mini-4-5:free", "auto-free"} {
		if !strings.Contains(joined, want) {
			t.Errorf("models = %v, falta %s", ids, want)
		}
	}
	if og.auths[0] != "Bearer opengate-secret" {
		t.Errorf("auth opengate = %q", og.auths[0])
	}
	if hg.auths[0] != "Bearer hermes-secret" {
		t.Errorf("auth hermesgate = %q", hg.auths[0])
	}
}

func TestHandleModelsSurvivesOneDown(t *testing.T) {
	og := newFakeUpstream(t, []model{{ID: "qwen3.8-max"}}, 200, "")
	hg := newFakeUpstream(t, nil, 503, `{"error":{"message":"down"}}`)
	g := newTestGateway(t, og, hg)

	w := doReq(g.Handler(), http.MethodGet, "/v1/models", "", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "qwen3.8-max") {
		t.Fatalf("body = %s", w.Body.String())
	}
}

func TestChatRoutesDefaultModelToOpenGate(t *testing.T) {
	og := newFakeUpstream(t, nil, 200, okChat("qwen3.8-max", "olá do opengate"))
	hg := newFakeUpstream(t, nil, 200, okChat("auto-free", "não deveria"))
	g := newTestGateway(t, og, hg)

	body := `{"model":"qwen3.8-max","messages":[{"role":"user","content":"oi"}],"tools":[{"type":"function"}]}`
	w := doReq(g.Handler(), http.MethodPost, "/v1/chat/completions", body, "Bearer client-key")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "olá do opengate") {
		t.Fatalf("body = %s", w.Body.String())
	}
	if got := w.Header().Get("X-Eva-Gateway-Provider"); got != "opengate" {
		t.Errorf("provider header = %q", got)
	}
	if hg.chatCalls() != 0 {
		t.Errorf("hermesgate não deveria ser chamado")
	}
	if got := og.auths[len(og.auths)-1]; got != "Bearer opengate-secret" {
		t.Errorf("opengate auth = %q", got)
	}
	last := og.lastBody()
	if last["model"] != "qwen3.8-max" {
		t.Errorf("model enviado = %v", last["model"])
	}
	if _, ok := last["tools"]; !ok {
		t.Errorf("campos extras deveriam ser preservados: %v", last)
	}
}

func TestChatRoutesFreeAndPrefixedModelsToHermesGate(t *testing.T) {
	og := newFakeUpstream(t, nil, 200, okChat("x", "opengate"))
	hg := newFakeUpstream(t, nil, 200, okChat("auto-free", "olá do hermes"))
	g := newTestGateway(t, og, hg)

	cases := []struct {
		model     string
		wantModel string
	}{
		{"auto-free", "auto-free"},
		{"upspace/model:free", "upspace/model:free"},
		{"hermesgate/auto-free", "auto-free"},
		{"hermes/hermes-3:free", "hermes-3:free"},
	}
	for _, tc := range cases {
		body := fmt.Sprintf(`{"model":%q,"messages":[{"role":"user","content":"oi"}]}`, tc.model)
		w := doReq(g.Handler(), http.MethodPost, "/v1/chat/completions", body, "")
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status = %d body=%s", tc.model, w.Code, w.Body.String())
		}
		if got := w.Header().Get("X-Eva-Gateway-Provider"); got != "hermesgate" {
			t.Errorf("%s: provider = %q", tc.model, got)
		}
		if got := hg.lastBody()["model"]; got != tc.wantModel {
			t.Errorf("%s: model enviado = %v, want %s", tc.model, got, tc.wantModel)
		}
	}
	if og.chatCalls() != 0 {
		t.Errorf("opengate não deveria ser chamado para modelos hermes")
	}
}

func TestChatFallbackFromOpenGateToHermesGate(t *testing.T) {
	og := newFakeUpstream(t, nil, 503, `{"error":{"message":"sem cota"}}`)
	hg := newFakeUpstream(t, nil, 200, okChat("auto-free", "resposta grátis"))
	g := newTestGateway(t, og, hg)

	body := `{"model":"qwen3.8-max","messages":[{"role":"user","content":"pergunta"}]}`
	w := doReq(g.Handler(), http.MethodPost, "/v1/chat/completions", body, "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("X-Eva-Gateway-Provider"); got != "hermesgate" {
		t.Errorf("provider = %q", got)
	}
	if got := w.Header().Get("X-Eva-Gateway-Fallback"); got != "true" {
		t.Errorf("fallback header = %q", got)
	}
	if !strings.Contains(w.Body.String(), "resposta grátis") {
		t.Fatalf("body = %s", w.Body.String())
	}
	if og.chatCalls() != 1 || hg.chatCalls() != 1 {
		t.Errorf("calls og=%d hg=%d", og.chatCalls(), hg.chatCalls())
	}
	last := hg.lastBody()
	if last["model"] != "auto-free" {
		t.Errorf("fallback model = %v", last["model"])
	}
	msgs, _ := last["messages"].([]any)
	if len(msgs) != 1 {
		t.Errorf("messages não preservadas: %v", last)
	}
}

func TestChatFallbackFromHermesGateToOpenGate(t *testing.T) {
	og := newFakeUpstream(t, nil, 200, okChat("qwen3.8-max", "ok do opengate"))
	hg := newFakeUpstream(t, nil, 503, `{"error":{"message":"hermes fora"}}`)
	g := newTestGateway(t, og, hg)

	body := `{"model":"auto-free","messages":[{"role":"user","content":"oi"}]}`
	w := doReq(g.Handler(), http.MethodPost, "/v1/chat/completions", body, "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "ok do opengate") {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	last := og.lastBody()
	if _, has := last["model"]; has {
		t.Errorf("fallback para opengate deveria omitir model: %v", last)
	}
}

func TestChatDoesNotFallbackOnBadRequest(t *testing.T) {
	og := newFakeUpstream(t, nil, 400, `{"error":{"message":"bad model"}}`)
	hg := newFakeUpstream(t, nil, 200, okChat("auto-free", "não deveria"))
	g := newTestGateway(t, og, hg)

	body := `{"model":"qwen3.8-max","messages":[{"role":"user","content":"oi"}]}`
	w := doReq(g.Handler(), http.MethodPost, "/v1/chat/completions", body, "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "bad model") {
		t.Fatalf("body = %s", w.Body.String())
	}
	if hg.chatCalls() != 0 {
		t.Errorf("hermesgate não deveria ser chamado em 400")
	}
}

func TestChatAllProvidersFail(t *testing.T) {
	og := newFakeUpstream(t, nil, 503, `{"error":{"message":"og down"}}`)
	hg := newFakeUpstream(t, nil, 503, `{"error":{"message":"hg down"}}`)
	g := newTestGateway(t, og, hg)

	body := `{"model":"qwen3.8-max","messages":[{"role":"user","content":"oi"}]}`
	w := doReq(g.Handler(), http.MethodPost, "/v1/chat/completions", body, "")
	if w.Code != http.StatusBadGateway {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "opengate") || !strings.Contains(w.Body.String(), "hermesgate") {
		t.Errorf("erro deveria citar os dois upstreams: %s", w.Body.String())
	}
}

func TestChatStreamingIsForwarded(t *testing.T) {
	og := newFakeUpstream(t, nil, 200, "data: {\"choices\":[{\"delta\":{\"content\":\"oi\"}}]}\n\ndata: [DONE]\n\n")
	og.sse = true
	hg := newFakeUpstream(t, nil, 200, "")
	g := newTestGateway(t, og, hg)

	body := `{"model":"qwen3.8-max","stream":true,"messages":[{"role":"user","content":"oi"}]}`
	w := doReq(g.Handler(), http.MethodPost, "/v1/chat/completions", body, "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content-type = %q", ct)
	}
	if !strings.Contains(w.Body.String(), "data: [DONE]") {
		t.Fatalf("stream = %q", w.Body.String())
	}
}

func TestAuthAndHealth(t *testing.T) {
	og := newFakeUpstream(t, []model{{ID: "m"}}, 200, "")
	hg := newFakeUpstream(t, nil, 200, "")
	g := newTestGateway(t, og, hg)
	g.cfg.Token = "gateway-secret"
	h := g.Handler()

	if w := doReq(h, http.MethodGet, "/v1/models", "", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("sem token: %d", w.Code)
	}
	if w := doReq(h, http.MethodGet, "/v1/models", "", "Bearer errado"); w.Code != http.StatusUnauthorized {
		t.Fatalf("token errado: %d", w.Code)
	}
	if w := doReq(h, http.MethodGet, "/v1/models", "", "Bearer gateway-secret"); w.Code != http.StatusOK {
		t.Fatalf("token certo: %d %s", w.Code, w.Body.String())
	}
	if w := doReq(h, http.MethodGet, "/healthz", "", ""); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "ok" {
		t.Fatalf("healthz = %d %q", w.Code, w.Body.String())
	}
	if w := doReq(h, http.MethodPost, "/v1/chat/completions", `{`, "Bearer gateway-secret"); w.Code != http.StatusBadRequest {
		t.Fatalf("json inválido: %d", w.Code)
	}
}

func TestStartServes(t *testing.T) {
	og := newFakeUpstream(t, []model{{ID: "m1"}}, 200, "")
	hg := newFakeUpstream(t, nil, 200, "")
	g := newTestGateway(t, og, hg)
	addr, err := g.Start()
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get("http://" + addr + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

func TestFallbackDisabled(t *testing.T) {
	og := newFakeUpstream(t, nil, 503, `{"error":{"message":"down"}}`)
	hg := newFakeUpstream(t, nil, 200, okChat("auto-free", "não"))
	g := newTestGateway(t, og, hg)
	g.cfg.Fallback = false

	body := `{"model":"qwen3.8-max","messages":[{"role":"user","content":"oi"}]}`
	w := doReq(g.Handler(), http.MethodPost, "/v1/chat/completions", body, "")
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
	}
	if hg.chatCalls() != 0 {
		t.Errorf("fallback desligado não deveria chamar hermesgate")
	}
}
