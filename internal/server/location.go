package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// phoneLocation é um fix de localização devolvido pelo termux-location.
type phoneLocation struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Accuracy  float64 `json:"accuracy"`
	Provider  string  `json:"provider"`
	// Source diz de onde veio o fix: gps, network ou last (último conhecido).
	Source string `json:"-"`
	At     time.Time
}

// locationRunner executa "termux-location args..." com timeout.
type locationRunner func(timeout time.Duration, args ...string) ([]byte, error)

// locationAttempts é a ordem de tentativas: GPS, rede, último local conhecido.
var locationAttempts = []struct {
	source  string
	args    []string
	timeout time.Duration
}{
	{"gps", []string{"-p", "gps", "-r", "once"}, 30 * time.Second},
	{"network", []string{"-p", "network", "-r", "once"}, 15 * time.Second},
	{"last", []string{"-p", "passive", "-r", "last"}, 10 * time.Second},
}

// execLocationRunner roda termux-location localmente. Se EVA_TERMUX_SSH
// estiver definido (args do ssh, ex.: "-p 8022 user@host"), roda no celular
// via ssh; serve para o eva em outra máquina (dev/testes).
func execLocationRunner(timeout time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var cmd *exec.Cmd
	if sshArgs := strings.Fields(os.Getenv("EVA_TERMUX_SSH")); len(sshArgs) > 0 {
		cmd = exec.CommandContext(ctx, "ssh", append(append([]string{"-o", "BatchMode=yes"}, sshArgs...), append([]string{"termux-location"}, args...)...)...)
	} else {
		bin, err := exec.LookPath("termux-location")
		if err != nil {
			return nil, fmt.Errorf("termux-location não encontrado (instale termux-api e o app Termux:API)")
		}
		cmd = exec.CommandContext(ctx, bin, args...)
	}
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("timeout")
	}
	return out, err
}

// getPhoneLocation tenta GPS, depois rede, depois o último local conhecido.
func getPhoneLocation(run locationRunner, now func() time.Time) (*phoneLocation, error) {
	var errs []string
	for _, a := range locationAttempts {
		out, err := run(a.timeout, a.args...)
		if err != nil {
			errs = append(errs, a.source+": "+err.Error())
			continue
		}
		loc, err := parseLocation(out)
		if err != nil {
			errs = append(errs, a.source+": "+err.Error())
			continue
		}
		loc.Source = a.source
		loc.At = now()
		return loc, nil
	}
	return nil, fmt.Errorf("sem localização (%s)", strings.Join(errs, "; "))
}

func parseLocation(out []byte) (*phoneLocation, error) {
	var l phoneLocation
	if err := json.Unmarshal(out, &l); err != nil {
		return nil, fmt.Errorf("resposta inválida")
	}
	if l.Latitude == 0 && l.Longitude == 0 {
		return nil, fmt.Errorf("sem fix")
	}
	if l.Latitude < -90 || l.Latitude > 90 || l.Longitude < -180 || l.Longitude > 180 {
		return nil, fmt.Errorf("coordenadas inválidas")
	}
	return &l, nil
}

func sourceLabel(s string) string {
	switch s {
	case "gps":
		return "GPS"
	case "network":
		return "rede (GPS indisponível)"
	case "last":
		return "último local conhecido (pode estar desatualizado)"
	}
	return s
}

func formatLocation(l *phoneLocation) string {
	return fmt.Sprintf("📍 Localização do celular\nLatitude: %.6f\nLongitude: %.6f\nPrecisão: ±%.0f m\nFonte: %s\nHorário: %s\nMapa: https://www.google.com/maps?q=%.6f,%.6f",
		l.Latitude, l.Longitude, l.Accuracy, sourceLabel(l.Source), l.At.Format("02/01/2006 15:04:05"), l.Latitude, l.Longitude)
}

var botTokenRe = regexp.MustCompile(`bot\d+:[A-Za-z0-9_-]+`)

// telegramLocationFn atende /localizacao e /loc: envia o texto e o pin nativo.
// Devolve só mensagens de erro; em sucesso devolve vazio (já respondeu).
func telegramLocationFn(chatID int64) string {
	loc, err := getPhoneLocation(execLocationRunner, time.Now)
	if err != nil {
		log.Printf("[TELEGRAM] /localizacao: %v", err)
		return "⚠️ Não consegui obter a localização: " + err.Error() +
			"\nVerifique GPS ligado, permissão de localização do Termux:API e o app Termux:API instalado."
	}
	bot := tgBot
	if bot == nil {
		return formatLocation(loc)
	}
	if err := bot.SendMessage(chatID, formatLocation(loc)); err != nil {
		log.Printf("[TELEGRAM] /localizacao: falha ao enviar texto: %s", botTokenRe.ReplaceAllString(err.Error(), "bot<token>"))
	}
	if err := bot.SendLocation(chatID, loc.Latitude, loc.Longitude, loc.Accuracy); err != nil {
		log.Printf("[TELEGRAM] /localizacao: falha no sendLocation: %s", botTokenRe.ReplaceAllString(err.Error(), "bot<token>"))
	}
	return ""
}
