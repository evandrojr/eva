package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/eva/agent/internal/agent"
)

type ScheduledTask struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Schedule    string `json:"schedule"` // daily@HH:MM, weekly@DDD-HH:MM, every@N, every@Nh
	Task        string `json:"task"`     // prompt to send to Eva
	Enabled     bool   `json:"enabled"`
	WorkspaceID string `json:"workspace_id,omitempty"`
	TZOffset    int    `json:"tz_offset"` // minutes from UTC (same as JS getTimezoneOffset)
	LastRun     string `json:"last_run,omitempty"`
	NextRun     string `json:"next_run,omitempty"`
	LastResult  string `json:"last_result,omitempty"`
	LastError   string `json:"last_error,omitempty"`

	// Lembretes (kind="reminder"): sem LLM; notificação + som + voz.
	Kind          string `json:"kind,omitempty"`           // "" (agente) ou "reminder"
	Message       string `json:"message,omitempty"`        // texto do lembrete
	MessageBefore string `json:"message_before,omitempty"` // texto antes de start_date (vazio = só começa em start_date)
	MessageAfter  string `json:"message_after,omitempty"`  // texto depois da janela (vazio = para)
	StartDate     string `json:"start_date,omitempty"`     // AAAA-MM-DD, primeiro dia
	Days          int    `json:"days,omitempty"`           // dias de duração a partir de start_date (0 = sem fim)
	RetryMinutes  int    `json:"retry_minutes,omitempty"`  // compatibilidade (não usado: sem repetição)
	MaxRetries    int    `json:"max_retries,omitempty"`    // compatibilidade (não usado: sem repetição)
}

type Scheduler struct {
	mu           sync.Mutex
	tasks        []ScheduledTask
	ticker       *time.Ticker
	stopCh       chan struct{}
	running      bool
	OnTaskResult func(name, result string, err error)
	lastResult   *SchedulerResult
}

type SchedulerResult struct {
	Name      string `json:"name"`
	Result    string `json:"result"`
	Error     string `json:"error,omitempty"`
	Timestamp string `json:"timestamp"`
}

var globalScheduler *Scheduler

func schedulerPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".eva", "scheduler.json")
}

func historyPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".eva", "scheduler_history.json")
}

func loadSchedulerTasks() []ScheduledTask {
	data, err := os.ReadFile(schedulerPath())
	if err != nil {
		return nil
	}
	var tasks []ScheduledTask
	if json.Unmarshal(data, &tasks) != nil {
		return nil
	}
	now := time.Now()
	for i := range tasks {
		if tasks[i].Enabled {
			tasks[i].NextRun = taskNextRun(tasks[i], now)
		} else {
			tasks[i].NextRun = ""
		}
	}
	return tasks
}

func saveSchedulerTasks(tasks []ScheduledTask) error {
	data, _ := json.MarshalIndent(tasks, "", "  ")
	return os.WriteFile(schedulerPath(), data, 0644)
}

// calcNextRun computes the next run timestamp from a schedule expression.
// tzOffset is minutes from UTC (same sign as JS getTimezoneOffset: positive = west).
func calcNextRun(schedule string, tzOffset int, now time.Time) string {
	loc := time.FixedZone("local", -tzOffset*60)
	nowInLoc := now.In(loc)

	switch {
	case strings.HasPrefix(schedule, "daily@"):
		parts := strings.SplitN(strings.TrimPrefix(schedule, "daily@"), ":", 2)
		if len(parts) == 2 {
			h := parseInt(parts[0])
			m := parseInt(parts[1])
			next := time.Date(nowInLoc.Year(), nowInLoc.Month(), nowInLoc.Day(), h, m, 0, 0, loc)
			if !next.After(now) {
				next = next.Add(24 * time.Hour)
			}
			return next.Format(time.RFC3339)
		}

	case strings.HasPrefix(schedule, "weekly@"):
		rest := strings.TrimPrefix(schedule, "weekly@")
		parts := strings.SplitN(rest, "-", 2)
		if len(parts) == 2 {
			dayName := strings.ToLower(parts[0])
			timeParts := strings.SplitN(parts[1], ":", 2)
			if len(timeParts) == 2 {
				h := parseInt(timeParts[0])
				m := parseInt(timeParts[1])
				weekday := parseWeekday(dayName)
				if weekday >= 0 {
					daysUntil := (int(weekday) - int(nowInLoc.Weekday()) + 7) % 7
					next := time.Date(nowInLoc.Year(), nowInLoc.Month(), nowInLoc.Day(), h, m, 0, 0, loc)
					if daysUntil == 0 && !next.After(now) {
						daysUntil = 7
					}
					next = next.Add(time.Duration(daysUntil) * 24 * time.Hour)
					return next.Format(time.RFC3339)
				}
			}
		}

	case strings.HasPrefix(schedule, "every@"):
		rest := strings.TrimPrefix(schedule, "every@")
		if strings.HasSuffix(rest, "h") {
			n := parseInt(strings.TrimSuffix(rest, "h"))
			if n > 0 {
				return now.Add(time.Duration(n) * time.Hour).Format(time.RFC3339)
			}
		} else {
			n := parseInt(rest)
			if n > 0 {
				return now.Add(time.Duration(n) * time.Minute).Format(time.RFC3339)
			}
		}
	}
	return ""
}

func parseInt(s string) int {
	v := 0
	for _, c := range strings.TrimSpace(s) {
		if c >= '0' && c <= '9' {
			v = v*10 + int(c-'0')
		}
	}
	return v
}

func parseWeekday(name string) time.Weekday {
	switch name {
	case "sun":
		return time.Sunday
	case "mon":
		return time.Monday
	case "tue":
		return time.Tuesday
	case "wed":
		return time.Wednesday
	case "thu":
		return time.Thursday
	case "fri":
		return time.Friday
	case "sat":
		return time.Saturday
	}
	return -1
}

// NewScheduler creates and starts a scheduler.
func NewScheduler() *Scheduler {
	s := &Scheduler{
		tasks:  loadSchedulerTasks(),
		stopCh: make(chan struct{}),
	}
	return s
}

func (s *Scheduler) Start() {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.ticker = time.NewTicker(30 * time.Second)
	s.mu.Unlock()

	go s.loop()
	log.Println("[SCHEDULER] Started")
}

func (s *Scheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return
	}
	s.running = false
	s.ticker.Stop()
	close(s.stopCh)
	log.Println("[SCHEDULER] Stopped")
}

func (s *Scheduler) loop() {
	// Check immediately on start
	s.check()

	for {
		select {
		case <-s.ticker.C:
			s.check()
		case <-s.stopCh:
			return
		}
	}
}

func (s *Scheduler) check() {
	s.mu.Lock()
	tasks := make([]ScheduledTask, len(s.tasks))
	copy(tasks, s.tasks)
	s.mu.Unlock()

	now := time.Now()
	updated := false
	remindersOn := remindersEnabled()

	for i := range tasks {
		if !tasks[i].Enabled || tasks[i].NextRun == "" {
			continue
		}
		next, err := time.Parse(time.RFC3339, tasks[i].NextRun)
		if err != nil || now.Before(next) {
			continue
		}

		if tasks[i].Kind == "reminder" {
			if !remindersOn {
				// Desligado: pula o disparo e mantém o próximo horário no futuro,
				// para não despejar lembretes atrasados ao religar.
				tasks[i].NextRun = taskNextRun(tasks[i], now)
				updated = true
				continue
			}
			tasks[i].LastRun = now.Format(time.RFC3339)
			tasks[i].LastResult = truncate(s.fireReminder(tasks[i], now), 500)
			tasks[i].LastError = ""
			tasks[i].NextRun = taskNextRun(tasks[i], now)
			updated = true
			continue
		}

		// Execute task
		tasks[i].LastRun = now.Format(time.RFC3339)
		result, execErr := s.executeTask(tasks[i])
		if execErr != nil {
			tasks[i].LastError = execErr.Error()
			tasks[i].LastResult = ""
			log.Printf("[SCHEDULER] Task %q failed: %v", tasks[i].Name, execErr)
		} else {
			tasks[i].LastResult = truncate(result, 500)
			tasks[i].LastError = ""
			log.Printf("[SCHEDULER] Task %q completed", tasks[i].Name)
		}
		if s.OnTaskResult != nil {
			s.OnTaskResult(tasks[i].Name, result, execErr)
		}
		s.mu.Lock()
		s.lastResult = &SchedulerResult{
			Name:      tasks[i].Name,
			Result:    truncate(result, 500),
			Timestamp: now.Format(time.RFC3339),
		}
		if execErr != nil {
			s.lastResult.Error = execErr.Error()
		}
		s.mu.Unlock()

		appendSchedulerHistory(*s.lastResult)

		// Calculate next run
		if tasks[i].Enabled {
			tasks[i].NextRun = taskNextRun(tasks[i], now)
		}
		updated = true
	}

	if updated {
		s.mu.Lock()
		s.tasks = tasks
		s.mu.Unlock()
		saveSchedulerTasks(tasks)
	}
}

func (s *Scheduler) executeTask(task ScheduledTask) (string, error) {
	savedCfg := map[string]any{}
	home, _ := os.UserHomeDir()
	if cfgData, err := os.ReadFile(filepath.Join(home, ".eva", "config.json")); err == nil {
		json.Unmarshal(cfgData, &savedCfg)
	}

	gateway := resolveGatewayURL(savedCfg, "gateway")
	model, _ := savedCfg["model"].(string)
	apiKey, _ := savedCfg["llm_api_key"].(string)
	firecrawl, _ := savedCfg["firecrawl"].(string)
	maxCtx := 0
	if v, ok := savedCfg["max_context_tokens"].(float64); ok && v > 0 {
		maxCtx = int(v)
	}

	agCfg := agent.Config{
		Yes:              true,
		PermRead:         true,
		PermWrite:        true,
		PermDelete:       true,
		PermExec:         true,
		PermInternet:     true,
		Gateway:          gateway,
		Model:            model,
		APIKey:           apiKey,
		FirecrawlKey:     firecrawl,
		MaxContextTokens: maxCtx,
		OnTelegramMsg:    telegramMsgFn(),
	}
	configureReminderAccess(&agCfg)

	if task.WorkspaceID != "" {
		if ws, err := loadWorkspace(task.WorkspaceID); err == nil {
			if ws.Path != "" {
				agCfg.WorkspacePath = ws.Path
			}
			home, _ := os.UserHomeDir()
			agCfg.WorkspaceEvaDir = filepath.Join(home, ".eva", "workspaces", task.WorkspaceID)
			if mem, err := os.ReadFile(filepath.Join(agCfg.WorkspaceEvaDir, "memory.md")); err == nil {
				agCfg.WorkspaceMemory = string(mem)
			}
		}
	}

	ag := agent.New(agCfg)
	if err := ag.Execute(task.Task, false); err != nil {
		return "", fmt.Errorf("execution error: %w", err)
	}
	return ag.GetOutput(), nil
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func loadSchedulerHistory() []SchedulerResult {
	data, err := os.ReadFile(historyPath())
	if err != nil {
		return nil
	}
	var entries []SchedulerResult
	json.Unmarshal(data, &entries)
	return entries
}

func appendSchedulerHistory(entry SchedulerResult) {
	entries := loadSchedulerHistory()
	entries = append(entries, entry)
	if len(entries) > 100 {
		entries = entries[len(entries)-100:]
	}
	data, _ := json.MarshalIndent(entries, "", "  ")
	os.WriteFile(historyPath(), data, 0644)
}

// ─── HTTP Handlers ─────────────────────────────────────────────────────────

func registerSchedulerHandlers() {
	http.HandleFunc("/scheduler/start", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "POST" {
			http.Error(w, "method not allowed", 405)
			return
		}
		if globalScheduler == nil {
			globalScheduler = NewScheduler()
		}
		globalScheduler.Start()
		json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	})

	http.HandleFunc("/scheduler/stop", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "POST" {
			http.Error(w, "method not allowed", 405)
			return
		}
		if globalScheduler != nil {
			globalScheduler.Stop()
		}
		json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	})

	http.HandleFunc("/scheduler/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		running := globalScheduler != nil
		if running {
			globalScheduler.mu.Lock()
			running = globalScheduler.running
			globalScheduler.mu.Unlock()
		}
		json.NewEncoder(w).Encode(map[string]any{
			"running":           running,
			"reminders_enabled": remindersEnabled(),
			"tasks":             getSchedulerTasks(),
		})
	})

	http.HandleFunc("/scheduler/last-result", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if globalScheduler == nil {
			json.NewEncoder(w).Encode(nil)
			return
		}
		globalScheduler.mu.Lock()
		result := globalScheduler.lastResult
		globalScheduler.mu.Unlock()
		json.NewEncoder(w).Encode(result)
	})

	http.HandleFunc("/scheduler/history", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		entries := loadSchedulerHistory()
		if entries == nil {
			json.NewEncoder(w).Encode([]SchedulerResult{})
			return
		}
		json.NewEncoder(w).Encode(entries)
	})

	http.HandleFunc("/scheduler/tasks", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case "GET":
			json.NewEncoder(w).Encode(getSchedulerTasks())

		case "POST":
			var task ScheduledTask
			if err := json.NewDecoder(r.Body).Decode(&task); err != nil {
				http.Error(w, "bad request", 400)
				return
			}
			if globalScheduler == nil {
				globalScheduler = NewScheduler()
			}
			if task.Kind == "reminder" && !reminderScheduleAllowed(task) {
				http.Error(w, fmt.Sprintf("lembretes não podem ser a partir das %02d:00", reminderCutoffHour), 400)
				return
			}
			globalScheduler.mu.Lock()
			now := time.Now()
			task.NextRun = taskNextRun(task, now)
			if task.ID == "" {
				task.ID = fmt.Sprintf("t%d", now.UnixNano())
			}
			// Upsert: um id já existente é substituído (reaplicar lembretes não duplica).
			replaced := false
			for i := range globalScheduler.tasks {
				if globalScheduler.tasks[i].ID == task.ID {
					globalScheduler.tasks[i] = task
					replaced = true
					break
				}
			}
			if !replaced {
				globalScheduler.tasks = append(globalScheduler.tasks, task)
			}
			snapshot := append([]ScheduledTask(nil), globalScheduler.tasks...)
			globalScheduler.mu.Unlock()
			saveSchedulerTasks(snapshot)
			json.NewEncoder(w).Encode(map[string]bool{"ok": true})

		case "PUT":
			var updates []ScheduledTask
			if err := json.NewDecoder(r.Body).Decode(&updates); err != nil {
				http.Error(w, "bad request", 400)
				return
			}
			if globalScheduler == nil {
				globalScheduler = NewScheduler()
			}
			for _, u := range updates {
				if u.Kind == "reminder" && !reminderScheduleAllowed(u) {
					http.Error(w, fmt.Sprintf("lembrete %q: não pode ser a partir das %02d:00", u.ID, reminderCutoffHour), 400)
					return
				}
			}
			now := time.Now()
			for i := range updates {
				if updates[i].Enabled {
					updates[i].NextRun = taskNextRun(updates[i], now)
				} else {
					updates[i].NextRun = ""
				}
			}
			globalScheduler.mu.Lock()
			globalScheduler.tasks = updates
			globalScheduler.mu.Unlock()
			saveSchedulerTasks(updates)
			json.NewEncoder(w).Encode(map[string]bool{"ok": true})

		case "DELETE":
			id := r.URL.Query().Get("id")
			if id == "" {
				http.Error(w, "id obrigatório", 400)
				return
			}
			if globalScheduler == nil {
				globalScheduler = NewScheduler()
			}
			globalScheduler.mu.Lock()
			kept := globalScheduler.tasks[:0:0]
			for _, t := range globalScheduler.tasks {
				if t.ID != id {
					kept = append(kept, t)
				}
			}
			globalScheduler.tasks = kept
			globalScheduler.mu.Unlock()
			saveSchedulerTasks(kept)
			json.NewEncoder(w).Encode(map[string]bool{"ok": true})

		default:
			http.Error(w, "method not allowed", 405)
		}
	})
}

func getSchedulerTasks() []ScheduledTask {
	if globalScheduler == nil {
		return nil
	}
	globalScheduler.mu.Lock()
	defer globalScheduler.mu.Unlock()
	tasks := make([]ScheduledTask, len(globalScheduler.tasks))
	copy(tasks, globalScheduler.tasks)
	return tasks
}
