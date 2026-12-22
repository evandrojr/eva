package server

// Lembretes determinísticos do agendador.
//
// Uma tarefa com "kind":"reminder" não chama o LLM: ao chegar a hora, o EVA
// mostra uma notificação (termux-notification no Termux, notify-send no
// desktop), toca um aviso sonoro e fala o texto (TTS do EVA, se a voz estiver
// ligada). O lembrete é enviado uma única vez: não pede confirmação nem
// repete. O histórico fica em ~/.eva/reminders_log.json.
//
// Janela de datas: start_date (AAAA-MM-DD) + days. O lembrete só dispara de
// start_date até start_date+days-1 (inclusive). Depois disso usa message_after
// (se houver) ou para sozinho. Antes da janela, message_before (se houver) é usado;
// sem ele o lembrete só começa em start_date.

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	reminderLogMax = 500
)

// reminderWindow devolve o início do primeiro dia (00:00) e o instante em que
// a janela termina (00:00 do dia seguinte ao último dia). ok=false sem janela.
func reminderWindow(t ScheduledTask, loc *time.Location) (start, endExcl time.Time, hasEnd, ok bool) {
	if t.StartDate == "" {
		return
	}
	d, err := time.ParseInLocation("2006-01-02", t.StartDate, loc)
	if err != nil {
		return
	}
	start, ok = d, true
	if t.Days > 0 {
		endExcl, hasEnd = d.AddDate(0, 0, t.Days), true
	}
	return
}

// taskNextRun calcula o próximo disparo respeitando start_date/days.
// Dentro da janela vale o schedule normal; antes dela, o primeiro disparo é
// no start_date; depois dela, só continua se houver message_after.
func taskNextRun(t ScheduledTask, now time.Time) string {
	loc := time.FixedZone("local", -t.TZOffset*60)
	start, endExcl, hasEnd, ok := reminderWindow(t, loc)
	if !ok {
		return calcNextRun(t.Schedule, t.TZOffset, now)
	}
	base := now
	if now.Before(start) && t.MessageBefore == "" {
		base = start.Add(-time.Second)
	}
	s := calcNextRun(t.Schedule, t.TZOffset, base)
	if s == "" || !hasEnd || t.MessageAfter != "" {
		return s
	}
	next, err := time.Parse(time.RFC3339, s)
	if err != nil || !next.Before(endExcl) {
		return ""
	}
	return s
}

// reminderText escolhe o texto conforme a janela de datas.
func reminderText(t ScheduledTask, at time.Time) string {
	loc := time.FixedZone("local", -t.TZOffset*60)
	if start, _, _, ok := reminderWindow(t, loc); ok && at.Before(start) && t.MessageBefore != "" {
		return t.MessageBefore
	}
	if _, endExcl, hasEnd, ok := reminderWindow(t, loc); ok && hasEnd && !at.Before(endExcl) && t.MessageAfter != "" {
		return t.MessageAfter
	}
	return t.Message
}

// Nenhum lembrete dispara a partir deste horário local (não incomodar à noite).
const reminderCutoffHour = 21

// scheduleHour devolve a hora de um schedule "daily@HH:MM" ou "weekly@dia-HH:MM".
func scheduleHour(schedule string) (int, bool) {
	var rest string
	switch {
	case strings.HasPrefix(schedule, "daily@"):
		rest = strings.TrimPrefix(schedule, "daily@")
	case strings.HasPrefix(schedule, "weekly@"):
		parts := strings.SplitN(strings.TrimPrefix(schedule, "weekly@"), "-", 2)
		if len(parts) != 2 {
			return 0, false
		}
		rest = parts[1]
	default:
		return 0, false
	}
	parts := strings.SplitN(rest, ":", 2)
	if len(parts) != 2 {
		return 0, false
	}
	return parseInt(parts[0]), true
}

// reminderScheduleAllowed diz se o horário do schedule respeita o limite das 21:00.
func reminderScheduleAllowed(t ScheduledTask) bool {
	h, ok := scheduleHour(t.Schedule)
	return !ok || h < reminderCutoffHour
}

// reminderAfterCutoff diz se o instante (no fuso da tarefa) é 21:00 ou depois.
func reminderAfterCutoff(t ScheduledTask, at time.Time) bool {
	loc := time.FixedZone("local", -t.TZOffset*60)
	return at.In(loc).Hour() >= reminderCutoffHour
}

// ── Estado e log ────────────────────────────────────────────────────────────

type ReminderLogEntry struct {
	TaskID  string `json:"task_id"`
	Name    string `json:"name"`
	Message string `json:"message"`
	SentAt  string `json:"sent_at"`
	Retries int    `json:"retries"`
	Status  string `json:"status"` // enviado | tomou | sem_resposta
	AckedAt string `json:"acked_at,omitempty"`
}

var (
	reminderMu sync.Mutex
	// webPort é a porta HTTP local do EVA.
	webPort = "11333"
	// deliverFn é a entrega real; os testes trocam por um stub.
	deliverFn = deliverReminder
)

func reminderLogPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".eva", "reminders_log.json")
}

func loadReminderLog() []ReminderLogEntry {
	data, err := os.ReadFile(reminderLogPath())
	if err != nil {
		return nil
	}
	var e []ReminderLogEntry
	json.Unmarshal(data, &e)
	return e
}

// updateReminderLog altera o log sob lock; fn recebe o log inteiro.
// Chamar com reminderMu já tomado.
func updateReminderLog(fn func([]ReminderLogEntry) []ReminderLogEntry) {
	entries := fn(loadReminderLog())
	if len(entries) > reminderLogMax {
		entries = entries[len(entries)-reminderLogMax:]
	}
	data, _ := json.MarshalIndent(entries, "", "  ")
	os.MkdirAll(filepath.Dir(reminderLogPath()), 0755)
	os.WriteFile(reminderLogPath(), data, 0644)
}

// ── Disparo ─────────────────────────────────────────────────────────────────

// fireReminder dispara o lembrete de uma tarefa uma única vez.
func (s *Scheduler) fireReminder(t ScheduledTask, now time.Time) string {
	if reminderAfterCutoff(t, now) {
		return fmt.Sprintf("ignorado: depois das %02d:00", reminderCutoffHour)
	}
	text := reminderText(t, now)
	sentAt := now.Format(time.RFC3339)

	reminderMu.Lock()
	updateReminderLog(func(es []ReminderLogEntry) []ReminderLogEntry {
		return append(es, ReminderLogEntry{TaskID: t.ID, Name: t.Name, Message: text, SentAt: sentAt, Status: "enviado"})
	})
	reminderMu.Unlock()

	go deliverFn(t, text)
	return text
}

// AckReminder registra manualmente que um lembrete foi atendido (opcional;
// não é pedido ao usuário). Aceita o id da tarefa.
func AckReminder(id string) bool {
	reminderMu.Lock()
	defer reminderMu.Unlock()
	acked := time.Now().Format(time.RFC3339)
	found := false
	updateReminderLog(func(es []ReminderLogEntry) []ReminderLogEntry {
		for i := len(es) - 1; i >= 0; i-- {
			if es[i].TaskID == id {
				es[i].Status = "tomou"
				es[i].AckedAt = acked
				found = true
				break
			}
		}
		return es
	})
	return found
}

// ── Entrega (notificação + som + voz) ───────────────────────────────────────

func notifID(t ScheduledTask) string {
	h := 0
	for _, c := range t.ID {
		h = (h*31 + int(c)) % 100000
	}
	return strconv.Itoa(9000 + h)
}

func runCmd(timeout time.Duration, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, name, args...)
	c.Env = desktopEnviron()
	return c.Run()
}

// desktopEnviron completa o ambiente gráfico/áudio quando o EVA foi iniciado
// fora da sessão (ssh, boot, serviço): sem DISPLAY e DBUS_SESSION_BUS_ADDRESS o
// notify-send e o áudio não alcançam a tela do usuário. Pega os valores de um
// processo da sessão do mesmo usuário (ex.: icewm) e, se não achar, usa padrões.
func desktopEnviron() []string {
	env := os.Environ()
	have := func(k string) bool { return os.Getenv(k) != "" }
	if have("DISPLAY") && have("DBUS_SESSION_BUS_ADDRESS") && have("XDG_RUNTIME_DIR") {
		return env
	}
	want := map[string]string{}
	if ents, err := os.ReadDir("/proc"); err == nil {
		for _, e := range ents {
			if _, err := strconv.Atoi(e.Name()); err != nil {
				continue
			}
			data, err := os.ReadFile("/proc/" + e.Name() + "/environ") // só legível para processos do mesmo usuário
			if err != nil {
				continue
			}
			for _, kv := range strings.Split(string(data), "\x00") {
				for _, k := range []string{"DISPLAY", "XAUTHORITY", "DBUS_SESSION_BUS_ADDRESS", "XDG_RUNTIME_DIR", "WAYLAND_DISPLAY"} {
					if strings.HasPrefix(kv, k+"=") && want[k] == "" {
						want[k] = kv[len(k)+1:]
					}
				}
			}
			if want["DISPLAY"] != "" && want["DBUS_SESSION_BUS_ADDRESS"] != "" {
				break
			}
		}
	}
	for k, v := range want {
		if !have(k) && v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

func hasCmd(name string) bool { _, err := exec.LookPath(name); return err == nil }

func deliverReminder(t ScheduledTask, text string) {
	title := "Lembrete"
	delivered := false

	if hasCmd("termux-notification") { // Termux (celular)
		args := []string{
			"--id", notifID(t), "--title", title, "--content", text,
			"--priority", "max",
			"--sound", "--vibrate", "800,400,800,400,800",
		}
		if err := runCmd(15*time.Second, "termux-notification", args...); err != nil {
			log.Printf("[REMINDER] termux-notification: %v", err)
		} else {
			delivered = true
		}
		if hasCmd("termux-vibrate") {
			runCmd(5*time.Second, "termux-vibrate", "-f", "-d", "1500")
		}
	}
	if !hasCmd("termux-notification") && hasCmd("notify-send") { // desktop
		if err := runCmd(10*time.Second, "notify-send", "-u", "critical", "-t", "0", "-a", "EVA", title, text); err != nil {
			log.Printf("[REMINDER] notify-send: %v", err)
		} else {
			delivered = true
		}
	}
	if !hasCmd("termux-notification") { // no Termux o som vem da notificação
		playReminderChime()
	}
	speakVoice(text, loadVoiceSettings())
	if !delivered {
		log.Printf("[REMINDER] %s: nenhuma notificação disponível (só som/voz)", t.Name)
	}
	log.Printf("[REMINDER] %s: %s", t.Name, text)
}

// playReminderChime toca três bipes (aviso garantido, independe de TTS).
func playReminderChime() {
	wav := earconWAV(880, 250, 0.6)
	if len(wav) == 0 {
		return
	}
	f, err := os.CreateTemp("", "eva-lembrete-*.wav")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	f.Write(wav)
	f.Close()
	for _, p := range [][]string{{"pw-play"}, {"paplay"}, {"aplay", "-q"}} {
		if !hasCmd(p[0]) {
			continue
		}
		for i := 0; i < 3; i++ {
			if runCmd(5*time.Second, p[0], append(p[1:], f.Name())...) != nil {
				return
			}
			time.Sleep(150 * time.Millisecond)
		}
		return
	}
}

// ── HTTP ────────────────────────────────────────────────────────────────────

func registerReminderHandlers() {
	http.HandleFunc("/scheduler/ack", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "POST" && r.Method != "GET" {
			http.Error(w, "method not allowed", 405)
			return
		}
		id := r.URL.Query().Get("id")
		if id == "" {
			http.Error(w, "id obrigatório", 400)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": AckReminder(id)})
	})
	http.HandleFunc("/scheduler/reminders", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		es := loadReminderLog()
		if es == nil {
			es = []ReminderLogEntry{}
		}
		json.NewEncoder(w).Encode(es)
	})
}
