package server

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const gpsJSON = `{"latitude": -12.992087, "longitude": -38.478162, "accuracy": 20.9, "provider": "gps"}`

func fixedNow() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }

func TestLocationGPS(t *testing.T) {
	run := func(_ time.Duration, args ...string) ([]byte, error) { return []byte(gpsJSON), nil }
	l, err := getPhoneLocation(run, fixedNow)
	if err != nil || l.Source != "gps" || l.Latitude != -12.992087 {
		t.Fatalf("%+v %v", l, err)
	}
	s := formatLocation(l)
	for _, w := range []string{"-12.992087", "-38.478162", "±21 m", "GPS", "02/01/2026 03:04:05", "maps?q=-12.992087,-38.478162"} {
		if !strings.Contains(s, w) {
			t.Errorf("falta %q em %q", w, s)
		}
	}
}

func TestLocationFallback(t *testing.T) {
	var calls []string
	run := func(_ time.Duration, args ...string) ([]byte, error) {
		calls = append(calls, args[1])
		switch args[1] {
		case "gps":
			return nil, fmt.Errorf("timeout")
		case "network":
			return []byte(`{}`), nil // sem fix
		}
		return []byte(`{"latitude":1.5,"longitude":2.5,"accuracy":100}`), nil
	}
	l, err := getPhoneLocation(run, fixedNow)
	if err != nil || l.Source != "last" || strings.Join(calls, ",") != "gps,network,passive" {
		t.Fatalf("%+v %v %v", l, err, calls)
	}
	if !strings.Contains(formatLocation(l), "último local conhecido") {
		t.Error("deveria avisar que é o último local")
	}
}

func TestLocationAllFail(t *testing.T) {
	run := func(time.Duration, ...string) ([]byte, error) { return []byte("garbage"), nil }
	if _, err := getPhoneLocation(run, fixedNow); err == nil {
		t.Fatal("esperava erro")
	}
}

func TestParseLocationInvalid(t *testing.T) {
	for _, in := range []string{`{"latitude":91,"longitude":0}`, `{"latitude":1,"longitude":181}`, `x`} {
		if _, err := parseLocation([]byte(in)); err == nil {
			t.Errorf("%s deveria falhar", in)
		}
	}
}

// Teste real opcional: EVA_TERMUX_SSH="-i key -p 8022 user@host" go test -run Real
func TestLocationRealDevice(t *testing.T) {
	if testing.Short() || (strings.TrimSpace(envOr("EVA_TERMUX_SSH")) == "" && !hasTermux()) {
		t.Skip("sem aparelho (defina EVA_TERMUX_SSH)")
	}
	l, err := getPhoneLocation(execLocationRunner, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("fonte=%s acc=%.0f m", l.Source, l.Accuracy)
}

func envOr(k string) string { return os.Getenv(k) }

func hasTermux() bool { _, err := exec.LookPath("termux-location"); return err == nil }
