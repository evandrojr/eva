package server

// Interruptor global dos lembretes (comandos /lembretes-off e /lembretes-on
// do Telegram). O estado fica em ~/.eva/config.json na chave
// "reminders_enabled" (padrão: ligado) e é lido a cada verificação do
// agendador, valendo imediatamente sem reiniciar o EVA.

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

const remindersEnabledKey = "reminders_enabled"

func remindersConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".eva", "config.json")
}

// remindersEnabled informa se os avisos automáticos de lembrete estão ligados.
// Ausência da chave (ou config ilegível) mantém o comportamento padrão: ligado.
func remindersEnabled() bool {
	data, err := os.ReadFile(remindersConfigPath())
	if err != nil {
		return true
	}
	var cfg map[string]any
	if json.Unmarshal(data, &cfg) != nil {
		return true
	}
	if v, ok := cfg[remindersEnabledKey].(bool); ok {
		return v
	}
	return true
}

// setRemindersEnabled grava a chave no config.json preservando as demais.
func setRemindersEnabled(enabled bool) error {
	path := remindersConfigPath()
	cfg := map[string]any{}
	data, err := os.ReadFile(path)
	if err == nil {
		if json.Unmarshal(data, &cfg) != nil {
			return fmt.Errorf("config.json inválido")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	cfg[remindersEnabledKey] = enabled

	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	mode := os.FileMode(0644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if tmpName != "" {
			os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(out); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	tmpName = ""
	return nil
}

// remindersCommand atende /lembretes-on e /lembretes-off no Telegram.
func remindersCommand(on bool) string {
	if err := setRemindersEnabled(on); err != nil {
		log.Printf("[REMINDER] falha ao alternar lembretes: %v", err)
		return "❌ Não consegui alterar os lembretes: " + err.Error()
	}
	if on {
		// Recalcula o próximo disparo para não despejar lembretes atrasados
		// que venceram enquanto estavam desligados.
		rescheduleReminderNextRuns(time.Now())
		log.Printf("[REMINDER] /lembretes-on: lembretes ligados")
		return "🔔 Lembretes ligados. Os avisos voltam nos horários agendados."
	}
	log.Printf("[REMINDER] /lembretes-off: lembretes desligados")
	return "🔕 Lembretes desligados. Nenhum aviso será enviado até você mandar /lembretes-on."
}

// rescheduleReminderNextRuns recalcula next_run das tarefas de lembrete.
func rescheduleReminderNextRuns(now time.Time) {
	if globalScheduler != nil {
		globalScheduler.mu.Lock()
		tasks := make([]ScheduledTask, len(globalScheduler.tasks))
		copy(tasks, globalScheduler.tasks)
		changed := rescheduleReminderTasks(tasks, now)
		if changed {
			globalScheduler.tasks = tasks
		}
		globalScheduler.mu.Unlock()
		if changed {
			saveSchedulerTasks(tasks)
		}
		return
	}
	tasks := loadSchedulerTasks()
	if rescheduleReminderTasks(tasks, now) {
		saveSchedulerTasks(tasks)
	}
}

func rescheduleReminderTasks(tasks []ScheduledTask, now time.Time) bool {
	changed := false
	for i := range tasks {
		if tasks[i].Kind != "reminder" {
			continue
		}
		next := ""
		if tasks[i].Enabled {
			next = taskNextRun(tasks[i], now)
		}
		if tasks[i].NextRun != next {
			tasks[i].NextRun = next
			changed = true
		}
	}
	return changed
}
