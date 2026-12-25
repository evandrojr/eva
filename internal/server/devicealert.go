package server

// Alerta do celular: bateria baixa (sem carregar) e celular parado por muitas
// horas durante o dia. Avisa no Telegram, sem pedir nada à dona Zete.
// Configuração opcional em ~/.eva/device_alert.json (600); sem o arquivo, vale o padrão.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/eva/agent/internal/telegram"
)

type deviceAlertConfig struct {
	Enabled          *bool   `json:"enabled,omitempty"`            // padrão: ligado
	LowPct           int     `json:"low_pct,omitempty"`            // 15
	CriticalPct      int     `json:"critical_pct,omitempty"`       // 5
	RearmPct         int     `json:"rearm_pct,omitempty"`          // 20: acima disso (ou carregando) o alerta rearma
	IdleHours        float64 `json:"idle_hours,omitempty"`         // 4
	DayStartHour     int     `json:"day_start_hour,omitempty"`     // 8
	DayEndHour       int     `json:"day_end_hour,omitempty"`       // 21
	MotionThreshold  float64 `json:"motion_threshold,omitempty"`   // 0.8 m/s²
	CheckSec         int     `json:"check_sec,omitempty"`          // 60
	CooldownMin      int     `json:"cooldown_min,omitempty"`       // 60: intervalo mínimo entre dois avisos do mesmo tipo
	SpeakStartHour   int     `json:"speak_start_hour,omitempty"`   // 7: a Eva só fala nesta janela
	SpeakEndHour     int     `json:"speak_end_hour,omitempty"`     // 21
	SpeakCooldownMin int     `json:"speak_cooldown_min,omitempty"` // 30
	SpeakText        string  `json:"speak_text,omitempty"`
	SpeakOff         bool    `json:"speak_off,omitempty"`        // true: só Telegram
	ChatID           int64   `json:"telegram_chat_id,omitempty"` // padrão: primeiro de allowed_users
}

func (c deviceAlertConfig) withDefaults() deviceAlertConfig {
	if c.LowPct <= 0 {
		c.LowPct = 15
	}
	if c.CriticalPct <= 0 {
		c.CriticalPct = 5
	}
	if c.RearmPct <= c.LowPct {
		c.RearmPct = c.LowPct + 5
	}
	if c.IdleHours <= 0 {
		c.IdleHours = 4
	}
	if c.DayEndHour <= 0 || c.DayEndHour > 24 {
		c.DayEndHour = 21
	}
	if c.DayStartHour <= 0 || c.DayStartHour >= c.DayEndHour {
		c.DayStartHour = 8
	}
	if c.MotionThreshold <= 0 {
		c.MotionThreshold = 0.8
	}
	if c.CheckSec <= 0 {
		c.CheckSec = 60
	}
	if c.CooldownMin <= 0 {
		c.CooldownMin = 60
	}
	if c.SpeakStartHour <= 0 || c.SpeakEndHour <= 0 || c.SpeakEndHour > 24 || c.SpeakStartHour >= c.SpeakEndHour {
		c.SpeakStartHour, c.SpeakEndHour = 7, 21
	}
	if c.SpeakCooldownMin <= 0 {
		c.SpeakCooldownMin = 30
	}
	if c.SpeakText == "" {
		c.SpeakText = "Dona Zete, a bateria do celular está acabando. Por favor, coloque o celular para carregar."
	}
	return c
}

func (c deviceAlertConfig) enabled() bool { return c.Enabled == nil || *c.Enabled }

func deviceAlertConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".eva", "device_alert.json")
}

func loadDeviceAlertConfig() deviceAlertConfig {
	var c deviceAlertConfig
	if data, err := os.ReadFile(deviceAlertConfigPath()); err == nil {
		json.Unmarshal(data, &c)
	}
	return c.withDefaults()
}

type batteryInfo struct {
	Pct      int
	Charging bool
}

// readBatteryInfo lê o termux-battery-status. ok=false se indisponível.
func readBatteryInfo(run func(time.Duration, string, ...string) ([]byte, error)) (batteryInfo, bool) {
	if !hasCmd("termux-battery-status") {
		return batteryInfo{}, false
	}
	out, err := run(10*time.Second, "termux-battery-status")
	if err != nil {
		return batteryInfo{}, false
	}
	return parseBatteryStatus(out)
}

func parseBatteryStatus(out []byte) (batteryInfo, bool) {
	var b struct {
		Percentage *int   `json:"percentage"`
		Status     string `json:"status"`
		Plugged    string `json:"plugged"`
	}
	if json.Unmarshal(out, &b) != nil || b.Percentage == nil {
		return batteryInfo{}, false
	}
	charging := b.Status == "CHARGING" || (b.Plugged != "" && b.Plugged != "UNPLUGGED")
	return batteryInfo{Pct: *b.Percentage, Charging: charging}, true
}

// readAccel lê algumas amostras do acelerômetro (termux-sensor).
func readAccel(run func(time.Duration, string, ...string) ([]byte, error)) ([][3]float64, error) {
	out, err := run(20*time.Second, "termux-sensor", "-s", "accelerometer", "-n", "3", "-d", "300")
	if err != nil {
		return nil, err
	}
	return parseAccel(out)
}

func parseAccel(out []byte) ([][3]float64, error) {
	dec := json.NewDecoder(bytes.NewReader(out))
	var res [][3]float64
	for dec.More() {
		var m map[string]struct {
			Values []float64 `json:"values"`
		}
		if err := dec.Decode(&m); err != nil {
			break
		}
		for _, s := range m {
			if len(s.Values) >= 3 {
				res = append(res, [3]float64{s.Values[0], s.Values[1], s.Values[2]})
			}
			break
		}
	}
	if len(res) == 0 {
		return nil, fmt.Errorf("sem amostras do acelerômetro")
	}
	return res, nil
}

func accelDist(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

// deviceMonitor guarda o estado entre as checagens. Tudo que toca o mundo é injetável.
type deviceMonitor struct {
	cfg       func() deviceAlertConfig
	now       func() time.Time
	battery   func() (batteryInfo, bool)
	accel     func() ([][3]float64, error)
	send      func(text string) error
	speak     func(text string)
	lastSpoke time.Time

	lastAccel  [3]float64
	haveAccel  bool
	activeAt   time.Time // última atividade (movimento ou Touch)
	idle       time.Duration
	lastTick   time.Time
	idleDay    string
	idleSent   bool
	lowSent    bool
	critSent   bool
	lowAt      time.Time
	critAt     time.Time
	idleAlerts time.Time
}

// Touch registra interação (o Telegram da família, pedido de ajuda...).
func (m *deviceMonitor) Touch() { m.activeAt = m.now() }

func (m *deviceMonitor) deliver(text string) bool {
	if err := m.send(text); err != nil {
		log.Printf("[DEVICE] falha ao enviar alerta: %v", err)
		return false
	}
	log.Printf("[DEVICE] alerta enviado: %s", text)
	return true
}

// tick faz uma checagem completa.
func (m *deviceMonitor) tick() {
	cfg := m.cfg()
	if !cfg.enabled() {
		return
	}
	now := m.now()
	m.checkBattery(cfg, now)
	m.checkIdle(cfg, now)
}

func (m *deviceMonitor) checkBattery(cfg deviceAlertConfig, now time.Time) {
	b, ok := m.battery()
	if !ok {
		return
	}
	cool := time.Duration(cfg.CooldownMin) * time.Minute
	if b.Charging || b.Pct >= cfg.RearmPct {
		m.lowSent, m.critSent = false, false
		m.lastSpoke = time.Time{}
		return
	}
	m.speakLow(cfg, b, now)
	if b.Pct < cfg.CriticalPct && !m.critSent && now.Sub(m.critAt) >= cool {
		if m.deliver(fmt.Sprintf("🪫 EVA: bateria CRÍTICA no celular da dona Zete: %d%% e sem carregar. Precisa ligar na tomada agora.", b.Pct)) {
			m.critSent, m.lowSent, m.critAt = true, true, now
		}
		return
	}
	if b.Pct < cfg.LowPct && b.Pct >= cfg.CriticalPct && !m.lowSent && now.Sub(m.lowAt) >= cool {
		if m.deliver(fmt.Sprintf("🔋 EVA: bateria baixa no celular da dona Zete: %d%% e sem carregar. Vale pedir para ligar na tomada.", b.Pct)) {
			m.lowSent, m.lowAt = true, now
		}
	}
}

// speakLow pede em voz alta para carregar: só na janela, repetindo pelo cooldown.
func (m *deviceMonitor) speakLow(cfg deviceAlertConfig, b batteryInfo, now time.Time) {
	if cfg.SpeakOff || m.speak == nil || b.Pct >= cfg.LowPct {
		return
	}
	if h := now.Hour(); h < cfg.SpeakStartHour || h >= cfg.SpeakEndHour {
		return
	}
	if !m.lastSpoke.IsZero() && now.Sub(m.lastSpoke) < time.Duration(cfg.SpeakCooldownMin)*time.Minute {
		return
	}
	m.lastSpoke = now
	log.Printf("[DEVICE] falando pedido para carregar (%d%%)", b.Pct)
	m.speak(cfg.SpeakText)
}

func (m *deviceMonitor) inDay(cfg deviceAlertConfig, t time.Time) bool {
	return t.Hour() >= cfg.DayStartHour && t.Hour() < cfg.DayEndHour
}

func (m *deviceMonitor) checkIdle(cfg deviceAlertConfig, now time.Time) {
	prevTick := m.lastTick
	m.lastTick = now

	moved := false
	if samples, err := m.accel(); err == nil {
		for _, s := range samples {
			if m.haveAccel && accelDist(s, m.lastAccel) > cfg.MotionThreshold {
				moved = true
			}
			m.lastAccel, m.haveAccel = s, true
		}
	}
	if !m.activeAt.IsZero() && now.Sub(m.activeAt) < time.Duration(cfg.CheckSec)*time.Second*2 {
		moved = true // Touch recente
	}

	day := now.Format("2006-01-02")
	if m.idleDay != day { // novo dia: a noite parada não conta
		m.idleDay, m.idle, m.idleSent = day, 0, false
	}
	if moved {
		m.idle, m.idleSent = 0, false
		return
	}
	if !m.inDay(cfg, now) || prevTick.IsZero() {
		return
	}
	dt := now.Sub(prevTick)
	if dt > 10*time.Minute { // processo ficou parado: não soma o intervalo
		dt = 0
	}
	m.idle += dt
	limit := time.Duration(cfg.IdleHours * float64(time.Hour))
	if m.idle >= limit && !m.idleSent && now.Sub(m.idleAlerts) >= time.Duration(cfg.CooldownMin)*time.Minute {
		h := int(m.idle.Hours())
		if m.deliver(fmt.Sprintf("📵 EVA: o celular da dona Zete está parado há mais de %dh durante o dia (sem movimento nem uso). Vale ligar para ver se está tudo bem.", h)) {
			m.idleSent, m.idleAlerts = true, now
		}
	}
}

var theDevice *deviceMonitor

func newDeviceMonitor() *deviceMonitor {
	run := func(d time.Duration, name string, args ...string) ([]byte, error) { return runOutput(d, name, args...) }
	return &deviceMonitor{
		cfg:     loadDeviceAlertConfig,
		now:     time.Now,
		battery: func() (batteryInfo, bool) { return readBatteryInfo(run) },
		accel: func() ([][3]float64, error) {
			if !hasCmd("termux-sensor") {
				return nil, fmt.Errorf("termux-sensor ausente")
			}
			return readAccel(run)
		},
		send:  sendDeviceAlertTelegram,
		speak: func(text string) { speakVoice(text, loadVoiceSettings()) },
	}
}

func runOutput(d time.Duration, name string, args ...string) ([]byte, error) {
	return runPipe(d, nil, name, args...)
}

func sendDeviceAlertTelegram(text string) error {
	tc := loadTelegramConfig()
	chat := loadDeviceAlertConfig().ChatID
	if chat == 0 && len(tc.AllowedUsers) > 0 {
		chat = tc.AllowedUsers[0]
	}
	if tc.Token == "" || chat == 0 {
		return fmt.Errorf("telegram.json sem token ou chat")
	}
	return telegram.New(tc.Token, nil).SendMessage(chat, text)
}

// startDeviceAlert roda para sempre; chamado em goroutine.
func startDeviceAlert() {
	if theDevice == nil {
		theDevice = newDeviceMonitor()
	}
	for {
		theDevice.tick()
		time.Sleep(time.Duration(theDevice.cfg().CheckSec) * time.Second)
	}
}
