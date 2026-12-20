package server

import (
	"encoding/json"
	"fmt"
	"log"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// minSpeakVolume é o volume mínimo (%) garantido antes de falar no celular.
const minSpeakVolume = 80

// volumeStep é o passo de "/volume +" e "/volume -" (em %).
const volumeStep = 10

// getVolume devolve o volume de mídia em %. No Termux usa termux-volume
// (stream "music"); nos demais, o wpctl do PipeWire.
func getVolume() (int, error) {
	if bin, err := exec.LookPath("termux-volume"); err == nil {
		out, err := runTimeout(bin)
		if err != nil {
			return 0, err
		}
		return parseTermuxMusic(out)
	}
	if bin, err := exec.LookPath("wpctl"); err == nil {
		out, err := runTimeout(bin, "get-volume", "@DEFAULT_AUDIO_SINK@")
		if err != nil {
			return 0, err
		}
		return parseWpctl(out)
	}
	return 0, fmt.Errorf("nenhum controle de volume (termux-volume/wpctl) encontrado")
}

// setVolume ajusta o volume de mídia em % (0-100).
func setVolume(pct int) error {
	pct = clampPct(pct)
	if bin, err := exec.LookPath("termux-volume"); err == nil {
		out, err := runTimeout(bin)
		if err != nil {
			return err
		}
		_, max, err := parseTermuxMusicRaw(out)
		if err != nil {
			return err
		}
		_, err = runTimeout(bin, "music", strconv.Itoa((pct*max+50)/100))
		return err
	}
	if bin, err := exec.LookPath("wpctl"); err == nil {
		_, err = runTimeout(bin, "set-volume", "@DEFAULT_AUDIO_SINK@", fmt.Sprintf("%d%%", pct))
		return err
	}
	return fmt.Errorf("nenhum controle de volume (termux-volume/wpctl) encontrado")
}

// ensureSpeakVolume sobe o volume para min% antes de uma fala, se estiver
// abaixo. Só age no celular (termux-volume): no desktop o volume é escolha
// do usuário.
func ensureSpeakVolume(min int) {
	if _, err := exec.LookPath("termux-volume"); err != nil {
		return
	}
	cur, err := getVolume()
	if err != nil {
		log.Printf("[VOLUME] leitura falhou: %v", err)
		return
	}
	if cur >= min {
		return
	}
	if err := setVolume(min); err != nil {
		log.Printf("[VOLUME] ajuste falhou: %v", err)
		return
	}
	log.Printf("[VOLUME] %d%% -> %d%% para falar", cur, min)
}

// volumeCommand implementa /volume: sem argumento mostra o atual; "80"
// ajusta; "+" e "-" mudam um passo.
func volumeCommand(arg string) string {
	arg = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(arg), "%"))
	cur, err := getVolume()
	if err != nil {
		return "Não consegui ler o volume: " + err.Error()
	}
	if arg == "" {
		return fmt.Sprintf("🔊 Volume: %d%%", cur)
	}
	target, ok := parseVolumeArg(arg, cur)
	if !ok {
		return "Use: /volume 0-100, /volume + ou /volume -"
	}
	if err := setVolume(target); err != nil {
		return "Não consegui ajustar o volume: " + err.Error()
	}
	if got, err := getVolume(); err == nil {
		target = got
	}
	return fmt.Sprintf("🔊 Volume: %d%%", target)
}

// parseVolumeArg interpreta "75", "+" ou "-" relativo ao volume atual.
func parseVolumeArg(arg string, cur int) (int, bool) {
	switch arg {
	case "+":
		return clampPct(cur + volumeStep), true
	case "-":
		return clampPct(cur - volumeStep), true
	}
	n, err := strconv.Atoi(arg)
	if err != nil || n < 0 || n > 100 {
		return 0, false
	}
	return n, true
}

func clampPct(p int) int {
	if p < 0 {
		return 0
	}
	if p > 100 {
		return 100
	}
	return p
}

func runTimeout(bin string, args ...string) ([]byte, error) {
	cmd := exec.Command(bin, args...)
	done := make(chan struct{})
	var out []byte
	var err error
	go func() { out, err = cmd.CombinedOutput(); close(done) }()
	select {
	case <-done:
		return out, err
	case <-time.After(10 * time.Second):
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
		return nil, fmt.Errorf("%s: timeout", bin)
	}
}

func parseTermuxMusicRaw(out []byte) (cur, max int, err error) {
	var streams []struct {
		Stream    string `json:"stream"`
		Volume    int    `json:"volume"`
		MaxVolume int    `json:"max_volume"`
	}
	if err := json.Unmarshal(out, &streams); err != nil {
		return 0, 0, fmt.Errorf("termux-volume: %w", err)
	}
	for _, s := range streams {
		if s.Stream == "music" && s.MaxVolume > 0 {
			return s.Volume, s.MaxVolume, nil
		}
	}
	return 0, 0, fmt.Errorf("termux-volume: stream music não encontrado")
}

func parseTermuxMusic(out []byte) (int, error) {
	cur, max, err := parseTermuxMusicRaw(out)
	if err != nil {
		return 0, err
	}
	return (cur*100 + max/2) / max, nil
}

var reWpctl = regexp.MustCompile(`Volume:\s*([0-9.]+)`)

func parseWpctl(out []byte) (int, error) {
	m := reWpctl.FindSubmatch(out)
	if m == nil {
		return 0, fmt.Errorf("wpctl: saída inesperada: %q", strings.TrimSpace(string(out)))
	}
	f, err := strconv.ParseFloat(string(m[1]), 64)
	if err != nil {
		return 0, err
	}
	return int(f*100 + 0.5), nil
}
