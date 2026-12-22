package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeTestConfig(t *testing.T, content string) {
	t.Helper()
	path := remindersConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func readTestConfig(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(remindersConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestRemindersEnabledDefaultAndPersistence(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	// Sem config.json: ligado por padrão.
	if !remindersEnabled() {
		t.Fatal("padrão deveria ser ligado")
	}
	// Config sem a chave: ligado.
	writeTestConfig(t, `{"voice_enabled": true, "model": "x"}`)
	if !remindersEnabled() {
		t.Fatal("sem chave deveria ser ligado")
	}

	if err := setRemindersEnabled(false); err != nil {
		t.Fatal(err)
	}
	if remindersEnabled() {
		t.Fatal("deveria estar desligado")
	}
	cfg := readTestConfig(t)
	if cfg["reminders_enabled"] != false {
		t.Fatalf("chave gravada: %v", cfg["reminders_enabled"])
	}
	if cfg["voice_enabled"] != true || cfg["model"] != "x" {
		t.Fatalf("outras chaves deveriam ser preservadas: %v", cfg)
	}
	if info, err := os.Stat(remindersConfigPath()); err != nil {
		t.Fatal(err)
	} else if info.Mode().Perm() != 0600 {
		t.Fatalf("permissão alterada: %v", info.Mode().Perm())
	}

	if err := setRemindersEnabled(true); err != nil {
		t.Fatal(err)
	}
	if !remindersEnabled() {
		t.Fatal("deveria estar ligado")
	}
	if cfg := readTestConfig(t); cfg["reminders_enabled"] != true {
		t.Fatalf("chave: %v", cfg["reminders_enabled"])
	}

	// Config inválido não desliga os lembretes nem é sobrescrito.
	writeTestConfig(t, `{invalid`)
	if !remindersEnabled() {
		t.Fatal("config inválido deveria manter ligado")
	}
	if err := setRemindersEnabled(false); err == nil {
		t.Fatal("esperava erro ao gravar sobre config inválido")
	}
}

func TestRemindersCommandMessagesAndReschedule(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	oldScheduler := globalScheduler
	defer func() { globalScheduler = oldScheduler }()

	writeTestConfig(t, `{"voice_enabled": true}`)
	now := time.Now()
	past := now.Add(-2 * time.Hour).Format(time.RFC3339)
	tasks := []ScheduledTask{
		{
			ID: "mae-06h", Name: "Remédio 6h", Schedule: "daily@06:00", Kind: "reminder",
			Enabled: true, TZOffset: tz, Message: "bom dia", NextRun: past,
		},
		{
			ID: "agente", Name: "Tarefa do agente", Schedule: "daily@09:00",
			Enabled: true, TZOffset: tz, Task: "fazer algo", NextRun: past,
		},
	}
	globalScheduler = &Scheduler{tasks: tasks}

	if got := remindersCommand(false); !strings.Contains(got, "desligados") {
		t.Errorf("mensagem off: %q", got)
	}
	if remindersEnabled() {
		t.Fatal("deveria estar desligado")
	}
	if cfg := readTestConfig(t); cfg["voice_enabled"] != true {
		t.Fatalf("config preservado? %v", cfg)
	}

	// Ligar recalcula o next_run dos lembretes (sem despejar atrasados),
	// mas não mexe na tarefa do agente.
	if got := remindersCommand(true); !strings.Contains(got, "ligados") {
		t.Errorf("mensagem on: %q", got)
	}
	if !remindersEnabled() {
		t.Fatal("deveria estar ligado")
	}
	globalScheduler.mu.Lock()
	gotTasks := append([]ScheduledTask(nil), globalScheduler.tasks...)
	globalScheduler.mu.Unlock()
	rem := gotTasks[0]
	next, err := time.Parse(time.RFC3339, rem.NextRun)
	if err != nil {
		t.Fatalf("next_run inválido: %q", rem.NextRun)
	}
	if !next.After(now) {
		t.Fatalf("next_run deveria estar no futuro: %v", next)
	}
	if gotTasks[1].NextRun != past {
		t.Fatalf("tarefa do agente não deveria ser reagendada: %q", gotTasks[1].NextRun)
	}
	// Persistiu a mudança no scheduler.json.
	saved := loadSchedulerTasks()
	if len(saved) != 2 || saved[0].NextRun != rem.NextRun {
		t.Fatalf("scheduler.json não foi atualizado: %+v", saved)
	}
}

func TestSchedulerSkipsRemindersWhenDisabled(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	oldScheduler := globalScheduler
	oldDeliver := deliverFn
	defer func() {
		globalScheduler = oldScheduler
		deliverFn = oldDeliver
	}()
	sent := make(chan ScheduledTask, 4)
	deliverFn = func(task ScheduledTask, _ string) { sent <- task }

	if err := os.MkdirAll(filepath.Dir(schedulerPath()), 0755); err != nil {
		t.Fatal(err)
	}
	if err := setRemindersEnabled(false); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour).Format(time.RFC3339)
	task := ScheduledTask{
		ID: "mae-06h", Name: "Remédio 6h", Schedule: "daily@06:00", Kind: "reminder",
		Enabled: true, TZOffset: tzAtLocalHour(10), Message: "bom dia", NextRun: past,
	}
	s := &Scheduler{tasks: []ScheduledTask{task}}
	globalScheduler = s

	s.check()

	select {
	case got := <-sent:
		t.Fatalf("lembrete disparado com avisos desligados: %+v", got)
	case <-time.After(150 * time.Millisecond):
	}
	s.mu.Lock()
	after := s.tasks[0]
	s.mu.Unlock()
	if after.NextRun == past || after.NextRun == "" {
		t.Fatalf("next_run deveria avançar sem disparar: %q", after.NextRun)
	}
	if next, err := time.Parse(time.RFC3339, after.NextRun); err != nil || !next.After(time.Now()) {
		t.Fatalf("next_run deveria estar no futuro: %q", after.NextRun)
	}
	if entries := loadReminderLog(); len(entries) != 0 {
		t.Fatalf("não deveria registrar envio: %+v", entries)
	}

	// Ao religar e com um next_run vencido, dispara uma única vez.
	if err := setRemindersEnabled(true); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.tasks[0].NextRun = past
	s.mu.Unlock()
	s.check()
	select {
	case got := <-sent:
		if got.ID != "mae-06h" {
			t.Fatalf("tarefa inesperada: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("lembrete não disparado após religar")
	}
	if entries := loadReminderLog(); len(entries) != 1 || entries[0].Status != "enviado" {
		t.Fatalf("log: %+v", entries)
	}
}

// tzAtLocalHour devolve o TZOffset (minutos a oeste de UTC) em que a hora local
// agora é hour:00-hour:59, para o teste não depender do corte das 21:00.
func tzAtLocalHour(hour int) int {
	now := time.Now().UTC()
	return now.Hour()*60 + now.Minute() - hour*60 - 30
}
