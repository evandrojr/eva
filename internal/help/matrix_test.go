package help

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoginPorSenhaGravaTokenSemSenha(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		json.NewDecoder(r.Body).Decode(&b)
		if r.URL.Path != "/_matrix/client/v3/login" || b["password"] != "segredo" {
			w.WriteHeader(403)
			return
		}
		io.WriteString(w, `{"access_token":"syt_x","device_id":"DEV1","user_id":"@eva-zete:matrix.org"}`)
	}))
	defer srv.Close()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "matrix.json")
	cfg := Config{Homeserver: srv.URL, UserID: "@eva-zete:matrix.org", Password: "segredo", Recipient: "@j:gitter.im"}
	SaveConfig(cfgPath, cfg)
	c := NewClient(cfg, cfgPath, "")
	if err := c.EnsureLogin(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, _ := LoadConfig(cfgPath)
	if got.AccessToken != "syt_x" || got.Password != "" || got.DeviceID != "DEV1" {
		t.Errorf("config gravada = %+v", got)
	}
	if fi, _ := os.Stat(cfgPath); fi.Mode().Perm() != 0o600 {
		t.Errorf("perm = %v", fi.Mode().Perm())
	}
}

func TestSyncPrimeiraChamadaNaoEntregaHistorico(t *testing.T) {
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/sync") {
			w.WriteHeader(404)
			return
		}
		n++
		if n == 1 {
			if r.URL.Query().Get("since") != "" {
				t.Error("primeira sync sem since")
			}
			io.WriteString(w, `{"next_batch":"s1","rooms":{"join":{"!r:t":{"timeline":{"events":[{"event_id":"$old","type":"m.room.message","sender":"@j:t","content":{"msgtype":"m.text","body":"antigo"}}]}}}}}`)
			return
		}
		if r.URL.Query().Get("since") != "s1" {
			t.Errorf("since = %q", r.URL.Query().Get("since"))
		}
		io.WriteString(w, `{"next_batch":"s2","rooms":{"join":{"!r:t":{"timeline":{"events":[{"event_id":"$new","type":"m.room.message","sender":"@j:t","origin_server_ts":1,"content":{"msgtype":"m.text","body":"oi mãe"}},{"event_id":"$c","type":"m.call.answer","sender":"@j:t","content":{"call_id":"abc"}}]}}}}}`)
	}))
	defer srv.Close()
	dir := t.TempDir()
	c := NewClient(Config{Homeserver: srv.URL, AccessToken: "tok", UserID: "@eva:t", Recipient: "@j:t"}, "", filepath.Join(dir, "st.json"))
	c.roomID = "!r:t"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	evs, err := c.Sync(ctx, 1000)
	if err != nil || len(evs) != 0 {
		t.Fatalf("1ª sync: %v %v", evs, err)
	}
	evs, err = c.Sync(ctx, 1000)
	if err != nil || len(evs) != 2 || evs[0].Body != "oi mãe" || evs[1].CallID != "abc" {
		t.Fatalf("2ª sync: %+v %v", evs, err)
	}
	// o token de sync sobrevive a reinício
	c2 := NewClient(c.cfg, "", filepath.Join(dir, "st.json"))
	if c2.since != "s2" || c2.roomID != "!r:t" {
		t.Errorf("estado = %q %q", c2.since, c2.roomID)
	}
}
