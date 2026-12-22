package server

import (
	"testing"
	"time"
)

// -03:00 como no JS getTimezoneOffset (180).
const tz = 180

var brt = time.FixedZone("brt", -3*3600)

func at(y int, m time.Month, d, h, mi int) time.Time { return time.Date(y, m, d, h, mi, 0, 0, brt) }

func nextOf(t *testing.T, task ScheduledTask, now time.Time) time.Time {
	t.Helper()
	s := taskNextRun(task, now)
	if s == "" {
		return time.Time{}
	}
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v.In(brt)
}

func TestTaskNextRunWindow(t *testing.T) {
	task := ScheduledTask{Schedule: "daily@08:00", TZOffset: tz, Kind: "reminder",
		StartDate: "2026-12-21", Days: 5}
	// Antes da janela: primeiro disparo no start_date, mesmo com hora já passada hoje.
	if got := nextOf(t, task, at(2026, 12, 20, 12, 0)); !got.Equal(at(2026, 12, 21, 8, 0)) {
		t.Errorf("antes da janela: %v", got)
	}
	// Dentro: normal.
	if got := nextOf(t, task, at(2026, 12, 23, 9, 0)); !got.Equal(at(2026, 12, 24, 8, 0)) {
		t.Errorf("dentro: %v", got)
	}
	// Último dia inclusive (25/12 08:00 ainda dispara).
	if got := nextOf(t, task, at(2026, 12, 24, 9, 0)); !got.Equal(at(2026, 12, 25, 8, 0)) {
		t.Errorf("último dia: %v", got)
	}
	// Depois do último dia sem message_after: para sozinho.
	if got := nextOf(t, task, at(2026, 12, 25, 9, 0)); !got.IsZero() {
		t.Errorf("deveria parar, veio %v", got)
	}
	// Com message_after continua depois da janela.
	task.MessageAfter = "só o Nebilet"
	if got := nextOf(t, task, at(2026, 12, 25, 9, 0)); !got.Equal(at(2026, 12, 26, 8, 0)) {
		t.Errorf("com message_after: %v", got)
	}
	// Mudar a data de início desloca a janela inteira.
	task.StartDate, task.MessageAfter = "2026-12-22", ""
	if got := nextOf(t, task, at(2026, 12, 25, 9, 0)); !got.Equal(at(2026, 12, 26, 8, 0)) {
		t.Errorf("novo início: %v", got)
	}
	if got := nextOf(t, task, at(2026, 12, 26, 9, 0)); !got.IsZero() {
		t.Errorf("novo início deveria parar, veio %v", got)
	}
}

func TestTaskNextRunSemJanela(t *testing.T) {
	task := ScheduledTask{Schedule: "daily@06:00", TZOffset: tz}
	if got := nextOf(t, task, at(2026, 12, 20, 12, 0)); !got.Equal(at(2026, 12, 21, 6, 0)) {
		t.Errorf("%v", got)
	}
}

func TestReminderText(t *testing.T) {
	task := ScheduledTask{TZOffset: tz, Message: "completo", MessageAfter: "só um", StartDate: "2026-12-21", Days: 5}
	if got := reminderText(task, at(2026, 12, 25, 20, 0)); got != "completo" {
		t.Errorf("último dia: %q", got)
	}
	if got := reminderText(task, at(2026, 12, 26, 8, 0)); got != "só um" {
		t.Errorf("depois: %q", got)
	}
}

func TestReminderFiresOnceWithoutAskingConfirmation(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	old := deliverFn
	sent := make(chan string, 4)
	deliverFn = func(_ ScheduledTask, text string) { sent <- text }
	defer func() { deliverFn = old }()

	s := &Scheduler{}
	task := ScheduledTask{ID: "r1", Name: "8h", TZOffset: tz, Message: "Zete, são 8 horas.",
		MaxRetries: 3, RetryMinutes: 1}
	now := at(2026, 12, 21, 8, 0)
	s.fireReminder(task, now)

	select {
	case got := <-sent:
		if got != "Zete, são 8 horas." {
			t.Fatalf("texto inesperado: %q", got)
		}
	case <-time.After(time.Second):
		t.Fatal("lembrete não entregue")
	}
	// Mesmo com max_retries configurado, não há segunda cobrança.
	select {
	case extra := <-sent:
		t.Fatalf("envio extra inesperado: %q", extra)
	case <-time.After(150 * time.Millisecond):
	}
	if es := loadReminderLog(); len(es) != 1 || es[0].Status != "enviado" || es[0].Retries != 0 {
		t.Fatalf("log: %+v", es)
	}
	// "Já tomei" espontâneo (ferramenta/ack) continua registrável, sem ser pedido.
	if !AckReminder("r1") {
		t.Fatal("ack opcional falhou")
	}
	if es := loadReminderLog(); es[0].Status != "tomou" {
		t.Fatalf("log após ack: %+v", es)
	}
}

func TestMessageBefore(t *testing.T) {
	task := ScheduledTask{Schedule: "daily@20:00", TZOffset: tz, Message: "completo", MessageBefore: "antes",
		MessageAfter: "depois", StartDate: "2026-12-21", Days: 5}
	now := at(2026, 12, 20, 12, 0)
	if got := nextOf(t, task, now); !got.Equal(at(2026, 12, 20, 20, 0)) {
		t.Errorf("com message_before dispara hoje: %v", got)
	}
	if got := reminderText(task, at(2026, 12, 20, 20, 0)); got != "antes" {
		t.Errorf("texto antes: %q", got)
	}
}

func TestReminderCutoff21h(t *testing.T) {
	for sched, want := range map[string]bool{
		"daily@06:00": true, "daily@20:59": true, "daily@21:00": false,
		"daily@22:00": false, "weekly@mon-21:30": false, "weekly@mon-08:00": true, "every@2h": true,
	} {
		if got := reminderScheduleAllowed(ScheduledTask{Schedule: sched}); got != want {
			t.Errorf("%s: permitido=%v, quero %v", sched, got, want)
		}
	}

	t.Setenv("HOME", t.TempDir())
	var sent int
	old := deliverFn
	deliverFn = func(ScheduledTask, string) { sent++ }
	defer func() { deliverFn = old }()
	s := &Scheduler{}
	task := ScheduledTask{ID: "x", TZOffset: tz, Message: "oi"}
	s.fireReminder(task, at(2026, 12, 21, 21, 0))
	s.fireReminder(task, at(2026, 12, 21, 23, 30))
	s.fireReminder(task, at(2026, 12, 22, 0, 30)) // madrugada local também vale como ok
	// 21:00 em UTC-3 = 00:00 UTC: o fuso da tarefa é que conta.
	s.fireReminder(task, time.Date(2026, 12, 21, 23, 0, 0, 0, time.UTC)) // 20:00 local: dispara
	time.Sleep(50 * time.Millisecond)
	if sent != 2 {
		t.Errorf("envios = %d; quero 2 (00:30 e 20:00 locais)", sent)
	}
}
