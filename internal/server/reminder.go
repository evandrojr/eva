package server

// Lembretes determinísticos do agendador.
//
// Uma tarefa com "kind":"reminder" não chama o LLM: ao chegar a hora, o EVA
// mostra uma notificação (termux-notification no Termux, notify-send no
// desktop), toca um aviso sonoro e fala o texto (TTS do EVA, se a voz estiver
// ligada). Sem confirmação em retry_minutes, repete até max_retries vezes.
// A confirmação ("já tomei") chega por POST /scheduler/ack?id=<id da tarefa>
// (botão da notificação) e fica registrada em ~/.eva/reminders_log.json.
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
	defaultRetryMinutes = 10
	defaultMaxRetries   = 1
	reminderLogMax      = 500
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

type pendingReminder struct {
	task    ScheduledTask
	text    string
	due     time.Time // próximo reenvio
	retries int
	sentAt  string
}

var (
	reminderMu  sync.Mutex
	pendingRems = map[string]*pendingReminder{}
	// webPort é a porta HTTP local do EVA (usada pelo botão "Já tomei").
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

// setLogStatus atualiza a última entrada da tarefa que está "enviado".
func setLogStatus(taskID, sentAt, status string, retries int, acked string) {
	updateReminderLog(func(es []ReminderLogEntry) []ReminderLogEntry {
		for i := len(es) - 1; i >= 0; i-- {
			if es[i].TaskID == taskID && es[i].SentAt == sentAt {
				es[i].Status = status
				es[i].Retries = retries
				es[i].AckedAt = acked
				break
			}
		}
		return es
	})
}

// ── Disparo, repetição e confirmação ────────────────────────────────────────

// fireReminder dispara o lembrete de uma tarefa (primeira vez) e agenda o reenvio.
func (t ScheduledTask) retryMinutes() int {
	if t.RetryMinutes > 0 {
		return t.RetryMinutes
	}
	return defaultRetryMinutes
}

func (t ScheduledTask) maxRetries() int {
	if t.MaxRetries != 0 {
		if t.MaxRetries < 0 {
			return 0
		}
		return t.MaxRetries
	}
	return defaultMaxRetries
}

func (s *Scheduler) fireReminder(t ScheduledTask, now time.Time) string {
	text := reminderText(t, now)
	sentAt := now.Format(time.RFC3339)

	reminderMu.Lock()
	if old, ok := pendingRems[t.ID]; ok { // ocorrência anterior nunca confirmada
		setLogStatus(t.ID, old.sentAt, "sem_resposta", old.retries, "")
	}
	delete(pendingRems, t.ID)
	updateReminderLog(func(es []ReminderLogEntry) []ReminderLogEntry {
		return append(es, ReminderLogEntry{TaskID: t.ID, Name: t.Name, Message: text, SentAt: sentAt, Status: "enviado"})
	})
	if t.maxRetries() > 0 {
		pendingRems[t.ID] = &pendingReminder{task: t, text: text, sentAt: sentAt,
			due: now.Add(time.Duration(t.retryMinutes()) * time.Minute)}
	}
	reminderMu.Unlock()

	go deliverFn(t, text)
	return text
}

// checkReminderRetries reenvia lembretes sem confirmação cujo prazo venceu.
func (s *Scheduler) checkReminderRetries(now time.Time) {
	reminderMu.Lock()
	var again []*pendingReminder
	for id, p := range pendingRems {
		if now.Before(p.due) {
			continue
		}
		p.retries++
		setLogStatus(id, p.sentAt, "enviado", p.retries, "")
		if p.retries >= p.task.maxRetries() {
			setLogStatus(id, p.sentAt, "sem_resposta", p.retries, "")
			delete(pendingRems, id)
		} else {
			p.due = now.Add(time.Duration(p.task.retryMinutes()) * time.Minute)
		}
		cp := *p
		again = append(again, &cp)
	}
	reminderMu.Unlock()
	for _, p := range again {
		go deliverFn(p.task, "Zete, só lembrando, ainda não vi que você tomou. "+p.text)
	}
}

// AckReminder registra que o lembrete foi atendido. Aceita o id da tarefa.
func AckReminder(id string) bool {
	reminderMu.Lock()
	defer reminderMu.Unlock()
	p, ok := pendingRems[id]
	acked := time.Now().Format(time.RFC3339)
	if ok {
		setLogStatus(id, p.sentAt, "tomou", p.retries, acked)
		delete(pendingRems, id)
		clearReminderNotification(p.task)
		return true
	}
	// Retries esgotados (sem_resposta) ou já confirmado: ainda aceita a
	// confirmação tardia da ocorrência mais recente.
	found := false
	updateReminderLog(func(es []ReminderLogEntry) []ReminderLogEntry {
		for i := len(es) - 1; i >= 0; i-- {
			if es[i].TaskID == id {
				if es[i].Status == "sem_resposta" {
					es[i].Status = "tomou"
					es[i].AckedAt = acked
					found = true
				}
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

func clearReminderNotification(t ScheduledTask) {
	if _, err := exec.LookPath("termux-notification-remove"); err == nil {
		exec.Command("termux-notification-remove", notifID(t)).Run()
	}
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
	ackURL := fmt.Sprintf("http://127.0.0.1:%s/scheduler/ack?id=%s", webPort, t.ID)
	title := "Remédio da Zete"
	delivered := false

	if hasCmd("termux-notification") { // Termux (celular)
		args := []string{
			"--id", notifID(t), "--title", title, "--content", text + " Já tomou?",
			"--priority", "max",
			"--sound", "--vibrate", "800,400,800,400,800",
			"--button1", "Já tomei", "--button1-action", "curl -s -X POST '" + ackURL + "' >/dev/null",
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
		body := text + " Já tomou?"
		if notifySendHasActions() {
			go notifySendWithAction(t, title, body, ackURL)
			delivered = true
		} else if err := runCmd(10*time.Second, "notify-send", "-u", "critical", "-t", "0", "-a", "EVA", title,
			body+" (confirme em http://localhost:"+webPort+"/scheduler/ack?id="+t.ID+")"); err != nil {
			log.Printf("[REMINDER] notify-send: %v", err)
		} else {
			delivered = true
		}
	}
	if !hasCmd("termux-notification") { // no Termux o som vem da notificação
		playReminderChime()
	}
	speakVoice(text+" Já tomou?", loadVoiceSettings())
	if !delivered {
		log.Printf("[REMINDER] %s: nenhuma notificação disponível (só som/voz)", t.Name)
	}
	log.Printf("[REMINDER] %s: %s", t.Name, text)
}

func notifySendHasActions() bool {
	out, err := exec.Command("notify-send", "--help").CombinedOutput()
	return err == nil && strings.Contains(string(out), "--action")
}

// notifySendWithAction mostra a notificação com o botão "Já tomei" e espera o clique.
func notifySendWithAction(t ScheduledTask, title, body, ackURL string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	c := exec.CommandContext(ctx, "notify-send", "-u", "critical", "-a", "EVA", "-t", "0",
		"-A", "tomei=Já tomei", "-w", title, body)
	c.Env = desktopEnviron()
	out, err := c.Output()
	if err == nil && strings.TrimSpace(string(out)) == "tomei" {
		AckReminder(t.ID)
	}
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
