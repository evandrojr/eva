package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeOpenAIBase(t *testing.T) {
	cases := map[string]string{
		"": "",
		"http://127.0.0.1:2211/v1/chat/completions": "http://127.0.0.1:2211/v1",
		"http://localhost:1313/v1/chat/completions": "http://localhost:1313/v1",
		"http://127.0.0.1:2212/v1":                  "http://127.0.0.1:2212/v1",
		"http://127.0.0.1:2211/v1/":                 "http://127.0.0.1:2211/v1",
		"http://127.0.0.1:2211":                     "http://127.0.0.1:2211/v1",
		"http://127.0.0.1:2211/v1/models":           "http://127.0.0.1:2211/v1",
	}
	for in, want := range cases {
		if got := normalizeOpenAIBase(in); got != want {
			t.Errorf("normalizeOpenAIBase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLoadEvaGatewaySettingsDefaultsAndDerivation(t *testing.T) {
	t.Setenv("EVA_GATEWAY_ENABLED", "")
	t.Setenv("EVA_GATEWAY_CLIENT", "")
	t.Setenv("EVA_GATEWAY_FALLBACK", "")
	t.Setenv("EVA_GATEWAY_LISTEN", "")
	t.Setenv("EVA_GATEWAY_TOKEN", "")
	t.Setenv("EVA_GATEWAY_OPENGATE_URL", "")
	t.Setenv("EVA_GATEWAY_HERMESGATE_URL", "")
	t.Setenv("EVA_GATEWAY_HERMES_MODEL", "")
	t.Setenv("OPENGATE_TOKEN", "")
	t.Setenv("HERMESGATE_TOKEN", "")

	s := loadEvaGatewaySettings(map[string]any{})
	if !s.Enabled || !s.Client || !s.Fallback {
		t.Fatalf("defaults devem ser enabled/client/fallback: %+v", s)
	}
	if s.Listen != "127.0.0.1:2213" {
		t.Errorf("listen = %q", s.Listen)
	}
	if s.OpenGateURL != "http://127.0.0.1:2211/v1" {
		t.Errorf("opengate = %q", s.OpenGateURL)
	}
	if s.HermesGateURL != "http://127.0.0.1:2212/v1" {
		t.Errorf("hermesgate = %q", s.HermesGateURL)
	}
	if s.HermesModel != "auto-free" {
		t.Errorf("hermes model = %q", s.HermesModel)
	}

	// Existing installs keep config.json untouched: the saved gateway becomes
	// the OpenGate upstream and llm_api_key its token.
	s = loadEvaGatewaySettings(map[string]any{
		"gateway":     "http://100.84.89.38:2211/v1/chat/completions",
		"model":       "qwen3.8-max",
		"llm_api_key": "segredo-opengate",
	})
	if s.OpenGateURL != "http://100.84.89.38:2211/v1" {
		t.Errorf("opengate derivado = %q", s.OpenGateURL)
	}
	if s.OpenGateToken != "segredo-opengate" {
		t.Errorf("token derivado = %q", s.OpenGateToken)
	}

	s = loadEvaGatewaySettings(map[string]any{
		"eva_gateway_listen":            "0.0.0.0:2299",
		"eva_gateway_enabled":           false,
		"eva_gateway_fallback":          false,
		"eva_gateway_client":            false,
		"eva_gateway_token":             "tok-cliente",
		"eva_gateway_opengate_url":      "http://10.0.0.1:2211/v1/chat/completions",
		"eva_gateway_opengate_token":    "tok-og",
		"eva_gateway_hermesgate_url":    "http://10.0.0.2:2212/v1/",
		"eva_gateway_hermesgate_token":  "tok-hg",
		"eva_gateway_hermes_model":      "outro:free",
		"eva_gateway_opengate_url_typo": true,
	})
	if s.Enabled || s.Client || s.Fallback || s.Listen != "0.0.0.0:2299" || s.Token != "tok-cliente" {
		t.Errorf("overrides = %+v", s)
	}
	if s.OpenGateURL != "http://10.0.0.1:2211/v1" || s.OpenGateToken != "tok-og" {
		t.Errorf("opengate override = %q / %q", s.OpenGateURL, s.OpenGateToken)
	}
	if s.HermesGateURL != "http://10.0.0.2:2212/v1" || s.HermesGateToken != "tok-hg" || s.HermesModel != "outro:free" {
		t.Errorf("hermes override = %+v", s)
	}

	// A gateway pointing to itself must not become the OpenGate upstream.
	s = loadEvaGatewaySettings(map[string]any{
		"gateway":            "http://127.0.0.1:2213/v1/chat/completions",
		"eva_gateway_listen": "127.0.0.1:2213",
	})
	if s.OpenGateURL != "http://127.0.0.1:2211/v1" {
		t.Errorf("self gateway virou upstream: %q", s.OpenGateURL)
	}
}

func TestEffectiveGatewayURL(t *testing.T) {
	t.Cleanup(func() {
		evaGatewayMu.Lock()
		evaGatewayActiveURL = ""
		evaGatewayMu.Unlock()
	})
	setActive := func(u string) {
		evaGatewayMu.Lock()
		evaGatewayActiveURL = u
		evaGatewayMu.Unlock()
	}

	saved := map[string]any{
		"gateway":      "http://127.0.0.1:2211/v1/chat/completions",
		"gateway_mode": "gateway",
	}
	setActive("")
	if got := resolveGatewayURL(saved, "gateway"); got != "http://127.0.0.1:2211/v1/chat/completions" {
		t.Fatalf("sem gateway ativo = %q", got)
	}

	setActive("http://127.0.0.1:2213/v1/chat/completions")
	if got := resolveGatewayURL(saved, "gateway"); got != "http://127.0.0.1:2213/v1/chat/completions" {
		t.Fatalf("com gateway ativo = %q", got)
	}
	if got := effectiveGatewayURL(saved, "http://127.0.0.1:2211/v1/chat/completions", "gateway"); got != "http://127.0.0.1:2213/v1/chat/completions" {
		t.Fatalf("form com gateway ativo = %q", got)
	}

	direct := map[string]any{"gateway": "https://api.deepseek.com/v1/chat/completions", "gateway_mode": "direct"}
	if got := resolveGatewayURL(direct, "gateway"); got != "https://api.deepseek.com/v1/chat/completions" {
		t.Fatalf("direct = %q", got)
	}

	disabled := map[string]any{"gateway": "http://127.0.0.1:2211/v1/chat/completions", "eva_gateway_client": false}
	if got := resolveGatewayURL(disabled, "gateway"); got != "http://127.0.0.1:2211/v1/chat/completions" {
		t.Fatalf("client=false = %q", got)
	}

	alexaOverride := map[string]any{
		"gateway":       "http://127.0.0.1:2211/v1/chat/completions",
		"alexa_gateway": "http://100.84.89.38:2211/v1/chat/completions",
	}
	if got := resolveGatewayURL(alexaOverride, "alexa_gateway"); got != "http://100.84.89.38:2211/v1/chat/completions" {
		t.Fatalf("alexa override = %q", got)
	}
	if got := resolveGatewayURL(saved, "alexa_gateway"); got != "http://127.0.0.1:2213/v1/chat/completions" {
		t.Fatalf("alexa sem override deveria usar o gateway da Eva: %q", got)
	}
}

func TestClientURLForListen(t *testing.T) {
	cases := map[string]string{
		"127.0.0.1:2213":    "http://127.0.0.1:2213/v1/chat/completions",
		"0.0.0.0:2213":      "http://127.0.0.1:2213/v1/chat/completions",
		":2213":             "http://127.0.0.1:2213/v1/chat/completions",
		"100.84.89.38:2213": "http://100.84.89.38:2213/v1/chat/completions",
	}
	for in, want := range cases {
		if got := clientURLForListen(in); got != want {
			t.Errorf("clientURLForListen(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStartEvaGatewayRegistersAndRoutes(t *testing.T) {
	og := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/chat/completions" {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"id":"1","object":"chat.completion","model":"qwen3.8-max","choices":[{"index":0,"message":{"role":"assistant","content":"ok do opengate"}}]}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"object":"list","data":[{"id":"qwen3.8-max","object":"model","owned_by":"opengate"}]}`)
	}))
	defer og.Close()
	hg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/chat/completions" {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"id":"2","object":"chat.completion","model":"auto-free","choices":[{"index":0,"message":{"role":"assistant","content":"ok do hermes"}}]}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"object":"list","data":[{"id":"upstage/solar-mini-4-5:free","object":"model","owned_by":"hermes"}]}`)
	}))
	defer hg.Close()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("EVA_GATEWAY_ENABLED", "")
	t.Setenv("EVA_GATEWAY_CLIENT", "")
	t.Setenv("EVA_GATEWAY_FALLBACK", "")
	t.Setenv("EVA_GATEWAY_LISTEN", "")
	t.Setenv("EVA_GATEWAY_TOKEN", "")
	t.Setenv("EVA_GATEWAY_OPENGATE_URL", "")
	t.Setenv("EVA_GATEWAY_HERMESGATE_URL", "")
	t.Setenv("EVA_GATEWAY_HERMES_MODEL", "")
	t.Setenv("OPENGATE_TOKEN", "")
	t.Setenv("HERMESGATE_TOKEN", "")
	os.MkdirAll(filepath.Join(home, ".eva"), 0700)
	cfg := map[string]any{
		"gateway":                    "http://127.0.0.1:2211/v1/chat/completions",
		"gateway_mode":               "gateway",
		"model":                      "qwen3.8-max",
		"eva_gateway_listen":         "127.0.0.1:0",
		"eva_gateway_opengate_url":   og.URL + "/v1",
		"eva_gateway_hermesgate_url": hg.URL + "/v1",
	}
	data, _ := json.Marshal(cfg)
	os.WriteFile(filepath.Join(home, ".eva", "config.json"), data, 0600)

	evaGatewayMu.Lock()
	evaGatewayStarted = false
	evaGatewayActiveURL = ""
	evaGatewayInstance = nil
	evaGatewayMu.Unlock()
	t.Cleanup(func() {
		evaGatewayMu.Lock()
		evaGatewayStarted = false
		evaGatewayActiveURL = ""
		evaGatewayInstance = nil
		evaGatewayActiveInfo = evaGatewaySettings{}
		evaGatewayMu.Unlock()
	})

	startEvaGateway()
	active := activeEvaGatewayURL()
	if active == "" {
		t.Fatal("gateway não iniciou")
	}
	if !strings.HasPrefix(active, "http://127.0.0.1:") || !strings.HasSuffix(active, "/v1/chat/completions") {
		t.Fatalf("client URL = %q", active)
	}
	if got := resolveGatewayURL(cfg, "gateway"); got != active {
		t.Fatalf("EVA deveria usar o gateway: %q != %q", got, active)
	}

	// Ponto de entrada OpenAI do gateway: pergunta chega ao gateway e ao opengate.
	body := `{"model":"qwen3.8-max","messages":[{"role":"user","content":"oi"}]}`
	resp, err := http.Post(active, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(out), "ok do opengate") {
		t.Fatalf("status=%d body=%s", resp.StatusCode, out)
	}
	if resp.Header.Get("X-Eva-Gateway-Provider") != "opengate" {
		t.Fatalf("provider = %q", resp.Header.Get("X-Eva-Gateway-Provider"))
	}

	// Modelo auto-free vai para o HermesGate pelo mesmo gateway.
	body = `{"model":"auto-free","messages":[{"role":"user","content":"oi"}]}`
	resp2, err := http.Post(active, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	out2, _ := io.ReadAll(resp2.Body)
	if resp2.StatusCode != 200 || !strings.Contains(string(out2), "ok do hermes") {
		t.Fatalf("hermes: status=%d body=%s", resp2.StatusCode, out2)
	}
	if resp2.Header.Get("X-Eva-Gateway-Provider") != "hermesgate" {
		t.Fatalf("hermes provider = %q", resp2.Header.Get("X-Eva-Gateway-Provider"))
	}

	// Modelos agregados dos dois upstreams.
	mresp, err := http.Get(strings.TrimSuffix(active, "/chat/completions") + "/models")
	if err != nil {
		t.Fatal(err)
	}
	defer mresp.Body.Close()
	mout, _ := io.ReadAll(mresp.Body)
	if mresp.StatusCode != 200 || !strings.Contains(string(mout), "qwen3.8-max") || !strings.Contains(string(mout), "upstage/solar-mini-4-5:free") {
		t.Fatalf("models: status=%d body=%s", mresp.StatusCode, mout)
	}

}
