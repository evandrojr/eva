package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setupReminderAgentTest(t *testing.T) ([]ScheduledTask, func()) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())

	tasks := []ScheduledTask{
		{
			ID: "mae-06h", Name: "Remédio 6h: Meclin e Hyabak",
			Schedule: "daily@06:00", Kind: "reminder", Enabled: true, TZOffset: tz,
			Message: "Zete, bom dia! São 6 horas.",
			NextRun: "2026-12-22T06:00:00-03:00",
		},
		{
			ID: "mae-12h", Name: "Remédio 12h: AAS Protect e Plavix",
			Schedule: "daily@12:00", Kind: "reminder", Enabled: true, TZOffset: tz,
			Message:   "Zete, são 12 horas. Depois do almoço, é o AAS Protect e o Plavix.",
			NextRun:   "2026-12-22T12:00:00-03:00",
			StartDate: "2026-12-21", Days: 5,
		},
	}
	if err := os.MkdirAll(filepath.Dir(schedulerPath()), 0755); err != nil {
		t.Fatal(err)
	}
	if err := saveSchedulerTasks(tasks); err != nil {
		t.Fatal(err)
	}
	entries := []ReminderLogEntry{
		{
			TaskID: "mae-12h", Name: "Remédio 12h: AAS Protect e Plavix",
			Message: "Zete, são 12 horas.",
			SentAt:  "2026-12-21T15:00:00Z", Status: "sem_resposta", Retries: 1,
		},
	}
	data, _ := json.MarshalIndent(entries, "", "  ")
	if err := os.WriteFile(reminderLogPath(), data, 0644); err != nil {
		t.Fatal(err)
	}

	oldScheduler := globalScheduler
	globalScheduler = &Scheduler{tasks: tasks}
	reminderMu.Lock()
	pendingRems = map[string]*pendingReminder{
		"mae-12h": {
			task:    tasks[1],
			text:    "Zete, são 12 horas.",
			due:     time.Date(2026, 12, 21, 12, 10, 0, 0, time.FixedZone("brt", -3*3600)),
			retries: 0,
			sentAt:  "2026-12-21T15:00:00Z",
		},
	}
	reminderMu.Unlock()

	return tasks, func() {
		globalScheduler = oldScheduler
		reminderMu.Lock()
		pendingRems = map[string]*pendingReminder{}
		reminderMu.Unlock()
	}
}

func TestReminderContextForAgent(t *testing.T) {
	_, cleanup := setupReminderAgentTest(t)
	defer cleanup()

	ctx := reminderContextForAgent()
	for _, want := range []string{
		"mae-06h", "Remédio 6h: Meclin e Hyabak",
		"todos os dias às 06:00", "22/12/2026 06:00",
		"Zete, bom dia! São 6 horas.",
		"mae-12h", "janela: de 21/12/2026 a 25/12/2026 (5 dias)",
		"Aguardando confirmação", "Histórico recente",
		"sem resposta", "21/12/2026 12:00",
	} {
		if !strings.Contains(ctx, want) {
			t.Errorf("contexto de lembretes não contém %q:\n%s", want, ctx)
		}
	}
}

func TestReminderToolListAndHistory(t *testing.T) {
	_, cleanup := setupReminderAgentTest(t)
	defer cleanup()

	list, err := reminderToolForAgent(map[string]any{"action": "list"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"mae-06h", "mae-12h", "Aguardando confirmação", "próximo: 22/12/2026 06:00"} {
		if !strings.Contains(list, want) {
			t.Errorf("list não contém %q:\n%s", want, list)
		}
	}

	hist, err := reminderToolForAgent(map[string]any{"action": "history"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(hist, "mae-12h") || !strings.Contains(hist, "sem resposta") {
		t.Errorf("history inesperado:\n%s", hist)
	}
}

func TestReminderToolAck(t *testing.T) {
	_, cleanup := setupReminderAgentTest(t)
	defer cleanup()

	res, err := reminderToolForAgent(map[string]any{"action": "ack", "id": "mae-12h"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res, "confirmado como tomado") {
		t.Errorf("ack inesperado: %q", res)
	}
	entries := loadReminderLog()
	if len(entries) != 1 || entries[0].Status != "tomou" {
		t.Errorf("log após ack: %+v", entries)
	}

	// Id inexistente devolve mensagem útil, sem erro.
	res, err = reminderToolForAgent(map[string]any{"action": "ack", "id": "nao-existe"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res, "IDs conhecidos") || !strings.Contains(res, "mae-06h") {
		t.Errorf("ack inexistente: %q", res)
	}

	if _, err := reminderToolForAgent(map[string]any{"action": "ack"}); err == nil {
		t.Error("esperava erro sem id")
	}
	if _, err := reminderToolForAgent(map[string]any{"action": "voar"}); err == nil {
		t.Error("esperava erro para ação desconhecida")
	}
}
