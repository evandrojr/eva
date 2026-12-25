package server

import (
	"errors"
	"testing"
	"time"
)

type devFix struct {
	m     *deviceMonitor
	now   time.Time
	bat   batteryInfo
	batOK bool
	acc   [3]float64
	sent  []string
	spoke []string
	cfg   deviceAlertConfig
}

func newDevFix(h, mi int) *devFix {
	f := &devFix{now: at(2026, 12, 25, h, mi), bat: batteryInfo{Pct: 90}, batOK: true, acc: [3]float64{0, 0, 9.8}}
	f.cfg = deviceAlertConfig{}.withDefaults()
	f.m = &deviceMonitor{
		cfg:     func() deviceAlertConfig { return f.cfg },
		now:     func() time.Time { return f.now },
		battery: func() (batteryInfo, bool) { return f.bat, f.batOK },
		accel:   func() ([][3]float64, error) { return [][3]float64{f.acc}, nil },
		send:    func(s string) error { f.sent = append(f.sent, s); return nil },
		speak:   func(s string) { f.spoke = append(f.spoke, s) },
	}
	return f
}

func (f *devFix) step(d time.Duration) { f.now = f.now.Add(d); f.m.tick() }

func TestBatteryAlerts(t *testing.T) {
	f := newDevFix(10, 0)
	f.m.tick()
	f.bat = batteryInfo{Pct: 14}
	f.step(time.Minute)
	f.step(time.Minute) // sem spam
	if len(f.sent) != 1 {
		t.Fatalf("esperava 1 alerta <15%%, veio %d", len(f.sent))
	}
	f.bat = batteryInfo{Pct: 10}
	f.step(time.Minute)
	if len(f.sent) != 1 {
		t.Fatalf("10%% não deve repetir: %d", len(f.sent))
	}
	f.bat = batteryInfo{Pct: 4}
	f.step(time.Minute)
	f.step(time.Minute)
	if len(f.sent) != 2 {
		t.Fatalf("esperava alerta crítico, total %d", len(f.sent))
	}
	// carregou: rearma; nova queda avisa de novo (após cooldown)
	f.bat = batteryInfo{Pct: 30, Charging: true}
	f.step(time.Minute)
	f.bat = batteryInfo{Pct: 14}
	f.step(2 * time.Hour)
	if len(f.sent) != 3 {
		t.Fatalf("nova queda deve avisar: %d", len(f.sent))
	}
}

func TestBatteryChargingNoAlert(t *testing.T) {
	f := newDevFix(10, 0)
	f.bat = batteryInfo{Pct: 3, Charging: true}
	f.step(time.Minute)
	if len(f.sent) != 0 {
		t.Fatal("carregando não alerta")
	}
	f.batOK = false
	f.step(time.Minute)
	if len(f.sent) != 0 {
		t.Fatal("bateria indisponível não alerta")
	}
}

func TestBatteryHysteresis(t *testing.T) {
	f := newDevFix(10, 0)
	f.bat = batteryInfo{Pct: 14}
	f.step(time.Minute)
	f.bat = batteryInfo{Pct: 16} // oscila perto do limite, sem carregar
	f.step(2 * time.Hour)
	f.bat = batteryInfo{Pct: 14}
	f.step(2 * time.Hour)
	if len(f.sent) != 1 {
		t.Fatalf("oscilação 14-16%% não deve repetir: %d", len(f.sent))
	}
}

func TestBatteryCriticalDirect(t *testing.T) {
	f := newDevFix(10, 0)
	f.bat = batteryInfo{Pct: 4}
	f.step(time.Minute)
	f.step(time.Minute)
	if len(f.sent) != 1 {
		t.Fatalf("direto para <5%%: 1 alerta, veio %d", len(f.sent))
	}
}

func TestIdleAlert(t *testing.T) {
	f := newDevFix(8, 0)
	f.m.tick()
	for i := 0; i < 239; i++ {
		f.step(time.Minute)
	}
	if len(f.sent) != 0 {
		t.Fatalf("antes de 4h não alerta: %v", f.sent)
	}
	f.step(2 * time.Minute)
	if len(f.sent) != 1 {
		t.Fatalf("após 4h deve alertar 1x: %d", len(f.sent))
	}
	for i := 0; i < 30; i++ {
		f.step(time.Minute)
	}
	if len(f.sent) != 1 {
		t.Fatalf("sem spam: %d", len(f.sent))
	}
}

func TestIdleResetByMotion(t *testing.T) {
	f := newDevFix(8, 0)
	f.m.tick()
	for i := 0; i < 200; i++ {
		f.step(time.Minute)
	}
	f.acc = [3]float64{3, 2, 9} // pegou o celular
	f.step(time.Minute)
	f.acc = [3]float64{3, 2, 9}
	for i := 0; i < 200; i++ {
		f.step(time.Minute)
	}
	if len(f.sent) != 0 {
		t.Fatalf("movimento zera o contador: %v", f.sent)
	}
}

func TestIdleResetByTouch(t *testing.T) {
	f := newDevFix(8, 0)
	f.m.tick()
	for i := 0; i < 230; i++ {
		f.step(time.Minute)
	}
	f.m.Touch()
	f.step(time.Minute)
	for i := 0; i < 200; i++ {
		f.step(time.Minute)
	}
	if len(f.sent) != 0 {
		t.Fatalf("Touch zera o contador: %v", f.sent)
	}
}

func TestIdleOnlyDaytime(t *testing.T) {
	f := newDevFix(21, 0)
	f.m.tick()
	for i := 0; i < 600; i++ { // 21h às 7h
		f.step(time.Minute)
	}
	if len(f.sent) != 0 {
		t.Fatalf("noite não conta: %v", f.sent)
	}
	// 8h do dia seguinte começa do zero
	f.now = at(2026, 12, 26, 8, 0)
	f.m.tick()
	for i := 0; i < 200; i++ {
		f.step(time.Minute)
	}
	if len(f.sent) != 0 {
		t.Fatalf("dia novo começa do zero: %v", f.sent)
	}
}

func TestDisabledAndConfigurable(t *testing.T) {
	f := newDevFix(8, 0)
	off := false
	f.cfg.Enabled = &off
	f.bat = batteryInfo{Pct: 1}
	f.step(time.Minute)
	if len(f.sent) != 0 {
		t.Fatal("desligado não alerta")
	}
	f.cfg.Enabled = nil
	f.cfg.IdleHours = 1
	f.bat = batteryInfo{Pct: 90}
	f.m.tick()
	for i := 0; i < 62; i++ {
		f.step(time.Minute)
	}
	if len(f.sent) != 1 {
		t.Fatalf("idle_hours=1 deve alertar: %d", len(f.sent))
	}
}

func TestSendFailureRetries(t *testing.T) {
	f := newDevFix(10, 0)
	fail := true
	f.m.send = func(s string) error {
		if fail {
			return errors.New("rede")
		}
		f.sent = append(f.sent, s)
		return nil
	}
	f.bat = batteryInfo{Pct: 10}
	f.step(time.Minute)
	fail = false
	f.step(time.Minute)
	if len(f.sent) != 1 {
		t.Fatalf("falha de envio deve tentar de novo: %d", len(f.sent))
	}
}

func TestParsers(t *testing.T) {
	b, ok := parseBatteryStatus([]byte(`{"plugged":"UNPLUGGED","status":"DISCHARGING","percentage":12}`))
	if !ok || b.Pct != 12 || b.Charging {
		t.Fatalf("%v %v", b, ok)
	}
	b, _ = parseBatteryStatus([]byte(`{"plugged":"PLUGGED_AC","status":"NOT_CHARGING","percentage":12}`))
	if !b.Charging {
		t.Fatal("plugado conta como carregando")
	}
	if _, ok := parseBatteryStatus([]byte(`lixo`)); ok {
		t.Fatal("lixo")
	}
	s, err := parseAccel([]byte(`{"A":{"values":[1,2,3]}}
{"A":{"values":[1,2,4]}}`))
	if err != nil || len(s) != 2 || s[1][2] != 4 {
		t.Fatalf("%v %v", s, err)
	}
	if _, err := parseAccel([]byte(``)); err == nil {
		t.Fatal("vazio deve dar erro")
	}
}

func TestSpeakLowBattery(t *testing.T) {
	f := newDevFix(10, 0)
	f.bat = batteryInfo{Pct: 12}
	f.step(time.Minute)
	if len(f.spoke) != 1 || f.spoke[0] == "" {
		t.Fatalf("deve falar 1x: %v", f.spoke)
	}
	f.step(20 * time.Minute)
	if len(f.spoke) != 1 {
		t.Fatalf("cooldown de 30min: %d", len(f.spoke))
	}
	f.step(15 * time.Minute)
	if len(f.spoke) != 2 {
		t.Fatalf("repete após 30min: %d", len(f.spoke))
	}
	f.bat = batteryInfo{Pct: 12, Charging: true}
	f.step(time.Hour)
	if len(f.spoke) != 2 {
		t.Fatalf("carregando não fala: %d", len(f.spoke))
	}
	f.bat = batteryInfo{Pct: 12} // desplugou: fala de novo na hora
	f.step(time.Minute)
	if len(f.spoke) != 3 {
		t.Fatalf("nova queda fala: %d", len(f.spoke))
	}
}

func TestSpeakOnlyInWindow(t *testing.T) {
	f := newDevFix(21, 30)
	f.bat = batteryInfo{Pct: 10}
	f.step(time.Minute)
	if len(f.spoke) != 0 || len(f.sent) != 1 {
		t.Fatalf("21h30: só Telegram: spoke=%d sent=%d", len(f.spoke), len(f.sent))
	}
	f = newDevFix(6, 30)
	f.bat = batteryInfo{Pct: 10}
	f.step(time.Minute)
	if len(f.spoke) != 0 {
		t.Fatal("6h30 não fala")
	}
	f.step(40 * time.Minute) // 7h10
	if len(f.spoke) != 1 {
		t.Fatalf("7h10 fala: %d", len(f.spoke))
	}
}

func TestSpeakConfigurable(t *testing.T) {
	f := newDevFix(10, 0)
	f.cfg.SpeakText = "carrega aí"
	f.cfg.SpeakCooldownMin = 5
	f.cfg = f.cfg.withDefaults()
	f.bat = batteryInfo{Pct: 10}
	f.step(time.Minute)
	f.step(6 * time.Minute)
	if len(f.spoke) != 2 || f.spoke[0] != "carrega aí" {
		t.Fatalf("%v", f.spoke)
	}
	f.cfg.SpeakOff = true
	f.step(time.Hour)
	if len(f.spoke) != 2 {
		t.Fatal("speak_off")
	}
}

func TestNoSpeakAboveLow(t *testing.T) {
	f := newDevFix(10, 0)
	f.bat = batteryInfo{Pct: 17} // entre 15 e rearm 20
	f.step(time.Minute)
	if len(f.spoke) != 0 {
		t.Fatal("17% não fala")
	}
}
