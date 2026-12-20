package server

import (
	"sync"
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

func TestReminderRetryAndAck(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var mu sync.Mutex
	var sent []string
	old := deliverFn
	deliverFn = func(_ ScheduledTask, text string) { mu.Lock(); sent = append(sent, text); mu.Unlock() }
	defer func() { deliverFn = old; pendingRems = map[string]*pendingReminder{} }()
	pendingRems = map[string]*pendingReminder{}

	s := &Scheduler{}
	task := ScheduledTask{ID: "r1", Name: "8h", TZOffset: tz, Message: "Zete, são 8 horas."}
	now := at(2026, 12, 21, 8, 0)
	s.fireReminder(task, now)

	// Antes dos 10 min: nada.
	s.checkReminderRetries(now.Add(9 * time.Minute))
	// Aos 10 min: repete uma vez e marca sem_resposta (max_retries padrão = 1).
	s.checkReminderRetries(now.Add(10 * time.Minute))
	s.checkReminderRetries(now.Add(30 * time.Minute))
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	n := len(sent)
	mu.Unlock()
	if n != 2 {
		t.Fatalf("esperava 2 envios (original + 1 repetição), veio %d", n)
	}
	if es := loadReminderLog(); len(es) != 1 || es[0].Status != "sem_resposta" || es[0].Retries != 1 {
		t.Fatalf("log: %+v", es)
	}
	// Confirmação tardia ainda é registrada.
	if !AckReminder("r1") {
		t.Fatal("ack tardio falhou")
	}
	if es := loadReminderLog(); es[0].Status != "tomou" {
		t.Fatalf("log: %+v", es)
	}

	// Confirmação dentro do prazo cancela a repetição.
	s.fireReminder(task, now.Add(time.Hour))
	if !AckReminder("r1") {
		t.Fatal("ack falhou")
	}
	s.checkReminderRetries(now.Add(3 * time.Hour))
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	n = len(sent)
	mu.Unlock()
	if n != 3 {
		t.Fatalf("esperava 3 envios no total, veio %d", n)
	}
	if es := loadReminderLog(); len(es) != 2 || es[1].Status != "tomou" || es[1].Retries != 0 {
		t.Fatalf("log: %+v", es)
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
