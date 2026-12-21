package server

// Acesso do agente aos lembretes do agendador.
//
// O agente recebe, em cada execução, um resumo dos lembretes cadastrados
// (próximo disparo, mensagem, pendências e histórico recente) injetado no
// system prompt, além da ferramenta "reminders" para consultar dados
// atualizados (list/history) e confirmar que o lembrete já foi tomado (ack).

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/eva/agent/internal/agent"
)

// reminderTasksSnapshot devolve uma cópia das tarefas agendadas, mesmo se o
// scheduler global ainda não foi inicializado.
func reminderTasksSnapshot() []ScheduledTask {
	if globalScheduler != nil {
		return getSchedulerTasks()
	}
	return loadSchedulerTasks()
}

// reminderTZOffset escolhe o fuso de referência a partir das tarefas
// (tz_offset no formato do JS getTimezoneOffset: positivo = oeste de UTC).
func reminderTZOffset(tasks []ScheduledTask) int {
	if len(tasks) > 0 {
		return tasks[0].TZOffset
	}
	return 180 // -03:00
}

func tzLabel(tzOffset int) string {
	sign := "-"
	m := tzOffset
	if tzOffset < 0 {
		sign = "+"
		m = -tzOffset
	} else if tzOffset == 0 {
		return "UTC"
	}
	return fmt.Sprintf("%s%02d:%02d", sign, m/60, m%60)
}

func formatReminderTime(rfc3339 string, tzOffset int) string {
	if rfc3339 == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		return rfc3339
	}
	loc := time.FixedZone("local", -tzOffset*60)
	return t.In(loc).Format("02/01/2006 15:04")
}

func humanSchedule(schedule string) string {
	switch {
	case strings.HasPrefix(schedule, "daily@"):
		return "todos os dias às " + strings.TrimPrefix(schedule, "daily@")
	case strings.HasPrefix(schedule, "weekly@"):
		rest := strings.TrimPrefix(schedule, "weekly@")
		if parts := strings.SplitN(rest, "-", 2); len(parts) == 2 {
			return "toda semana (" + parts[0] + ") às " + parts[1]
		}
		return schedule
	case strings.HasPrefix(schedule, "every@"):
		rest := strings.TrimPrefix(schedule, "every@")
		if strings.HasSuffix(rest, "h") {
			return "a cada " + strings.TrimSuffix(rest, "h") + " horas"
		}
		return "a cada " + rest + " minutos"
	}
	return schedule
}

func formatReminderWindow(t ScheduledTask) string {
	if t.StartDate == "" {
		return ""
	}
	d, err := time.Parse("2006-01-02", t.StartDate)
	if err != nil {
		return ""
	}
	if t.Days > 0 {
		end := d.AddDate(0, 0, t.Days-1)
		return fmt.Sprintf("de %s a %s (%d dias)", d.Format("02/01/2006"), end.Format("02/01/2006"), t.Days)
	}
	return "a partir de " + d.Format("02/01/2006")
}

func formatReminderTask(t ScheduledTask) string {
	var b strings.Builder
	label := t.Name
	if label == "" {
		label = t.ID
	}
	kind := "lembrete"
	if t.Kind != "reminder" {
		kind = "tarefa agendada"
	}
	status := "ativo"
	if !t.Enabled {
		status = "desativado"
	}
	fmt.Fprintf(&b, "- [%s] %s (%s) | %s | %s", t.ID, label, kind, humanSchedule(t.Schedule), status)
	if t.NextRun != "" {
		fmt.Fprintf(&b, " | próximo: %s (%s)", formatReminderTime(t.NextRun, t.TZOffset), tzLabel(t.TZOffset))
	} else if t.Enabled {
		b.WriteString(" | sem próximo disparo")
	}
	if w := formatReminderWindow(t); w != "" {
		fmt.Fprintf(&b, " | janela: %s", w)
	}
	b.WriteString("\n")
	if t.Kind == "reminder" {
		if t.Message != "" {
			fmt.Fprintf(&b, "  mensagem: %s\n", t.Message)
		}
		if t.MessageBefore != "" {
			fmt.Fprintf(&b, "  antes da janela: %s\n", t.MessageBefore)
		}
		if t.MessageAfter != "" {
			fmt.Fprintf(&b, "  depois da janela: %s\n", t.MessageAfter)
		}
	} else if t.Task != "" {
		fmt.Fprintf(&b, "  tarefa: %s\n", t.Task)
	}
	if t.LastRun != "" {
		fmt.Fprintf(&b, "  último disparo: %s", formatReminderTime(t.LastRun, t.TZOffset))
		if t.LastError != "" {
			fmt.Fprintf(&b, " (erro: %s)", t.LastError)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func pendingReminderSnapshots() []pendingReminder {
	reminderMu.Lock()
	defer reminderMu.Unlock()
	out := make([]pendingReminder, 0, len(pendingRems))
	for _, p := range pendingRems {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].due.Before(out[j].due) })
	return out
}

func pendingReminderText(tzOffset int) string {
	ps := pendingReminderSnapshots()
	if len(ps) == 0 {
		return ""
	}
	var b strings.Builder
	for _, p := range ps {
		name := p.task.Name
		if name == "" {
			name = p.task.ID
		}
		fmt.Fprintf(&b, "- [%s] %s | enviado: %s | nova cobrança: %s | repetições: %d | texto: %s\n",
			p.task.ID, name,
			formatReminderTime(p.sentAt, tzOffset),
			formatReminderTime(p.due.Format(time.RFC3339), tzOffset),
			p.retries, p.text)
	}
	return b.String()
}

func reminderStatusText(status, ackedAt string, tzOffset int) string {
	switch status {
	case "tomou":
		if ackedAt != "" {
			return "confirmado como tomado em " + formatReminderTime(ackedAt, tzOffset)
		}
		return "confirmado como tomado"
	case "sem_resposta":
		return "sem resposta (não confirmado)"
	case "enviado":
		return "enviado, aguardando confirmação"
	default:
		if status == "" {
			return "registrado"
		}
		return status
	}
}

func reminderHistoryText(limit int, tasks []ScheduledTask) string {
	entries := loadReminderLog()
	if len(entries) == 0 {
		return "Nenhum registro no histórico de lembretes."
	}
	tzByID := map[string]int{}
	for _, t := range tasks {
		tzByID[t.ID] = t.TZOffset
	}
	defaultOffset := reminderTZOffset(tasks)
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if len(entries) > limit {
		entries = entries[len(entries)-limit:]
	}
	var b strings.Builder
	for _, e := range entries {
		off, ok := tzByID[e.TaskID]
		if !ok {
			off = defaultOffset
		}
		name := e.Name
		if name == "" {
			name = e.TaskID
		}
		fmt.Fprintf(&b, "- %s | [%s] %s | status: %s",
			formatReminderTime(e.SentAt, off), e.TaskID, name,
			reminderStatusText(e.Status, e.AckedAt, off))
		if e.Retries > 0 {
			fmt.Fprintf(&b, " | repetições: %d", e.Retries)
		}
		b.WriteString("\n")
		if e.Message != "" {
			fmt.Fprintf(&b, "  mensagem: %s\n", e.Message)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// reminderContextForAgent monta o resumo injetado no system prompt do agente.
func reminderContextForAgent() string {
	tasks := reminderTasksSnapshot()
	offset := reminderTZOffset(tasks)
	loc := time.FixedZone("local", -offset*60)

	var b strings.Builder
	fmt.Fprintf(&b, "Agora: %s (%s)\n\n", time.Now().In(loc).Format("02/01/2006 15:04"), tzLabel(offset))

	if len(tasks) == 0 {
		b.WriteString("## Lembretes cadastrados\nNenhum lembrete cadastrado no agendador.\n")
	} else {
		b.WriteString("## Lembretes e tarefas agendadas\n")
		for _, t := range tasks {
			b.WriteString(formatReminderTask(t))
		}
	}

	if pending := pendingReminderText(offset); pending != "" {
		b.WriteString("\n## Aguardando confirmação (\"já tomei\")\n")
		b.WriteString(pending)
	}

	history := reminderHistoryText(8, tasks)
	if history != "" {
		b.WriteString("\n## Histórico recente de lembretes\n")
		b.WriteString(history)
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// reminderToolForAgent executa a ferramenta "reminders" do agente.
func reminderToolForAgent(args map[string]any) (string, error) {
	action := "list"
	if v, ok := args["action"].(string); ok && strings.TrimSpace(v) != "" {
		action = strings.ToLower(strings.TrimSpace(v))
	}
	id := ""
	if v, ok := args["id"].(string); ok {
		id = strings.TrimSpace(v)
	}

	switch action {
	case "list":
		tasks := reminderTasksSnapshot()
		offset := reminderTZOffset(tasks)
		var b strings.Builder
		fmt.Fprintf(&b, "Lembretes do agendador (agora: %s, %s):\n",
			time.Now().In(time.FixedZone("local", -offset*60)).Format("02/01/2006 15:04"), tzLabel(offset))
		if len(tasks) == 0 {
			b.WriteString("Nenhum lembrete cadastrado.\n")
		} else {
			for _, t := range tasks {
				b.WriteString(formatReminderTask(t))
			}
		}
		if pending := pendingReminderText(offset); pending != "" {
			b.WriteString("\nAguardando confirmação (\"já tomei\"):\n")
			b.WriteString(pending)
		}
		return strings.TrimRight(b.String(), "\n"), nil

	case "history":
		limit := 20
		switch v := args["limit"].(type) {
		case float64:
			if v > 0 {
				limit = int(v)
			}
		case int:
			if v > 0 {
				limit = v
			}
		case string:
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 {
				limit = n
			}
		}
		return reminderHistoryText(limit, reminderTasksSnapshot()), nil

	case "ack", "taken", "tomei":
		if id == "" {
			return "", fmt.Errorf("id do lembrete é obrigatório para action=ack")
		}
		if AckReminder(id) {
			return fmt.Sprintf("Lembrete %s confirmado como tomado.", id), nil
		}
		// Lista os ids disponíveis para ajudar o agente a corrigir.
		var ids []string
		seen := map[string]bool{}
		for _, t := range reminderTasksSnapshot() {
			if t.Kind == "reminder" && !seen[t.ID] {
				ids = append(ids, t.ID)
				seen[t.ID] = true
			}
		}
		for _, e := range loadReminderLog() {
			if !seen[e.TaskID] {
				ids = append(ids, e.TaskID)
				seen[e.TaskID] = true
			}
		}
		return fmt.Sprintf("Não há lembrete pendente ou sem resposta com id %q para confirmar. IDs conhecidos: %s",
			id, strings.Join(ids, ", ")), nil

	default:
		return "", fmt.Errorf("ação desconhecida %q (use list, history ou ack)", action)
	}
}

// configureReminderAccess liga o resumo e a ferramenta de lembretes a uma
// configuração de agente do servidor.
func configureReminderAccess(cfg *agent.Config) {
	cfg.RemindersContext = reminderContextForAgent
	cfg.RemindersTool = reminderToolForAgent
}
