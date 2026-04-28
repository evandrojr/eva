// EVA CLI with Web UI
package main

import (
	"bufio"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/eva/agent/internal/agent"
)

//go:embed web/index.html web/marked.min.js
var webFiles embed.FS

var sessions = make(map[string]*agent.Agent)
var sessionMutex sync.Mutex

type Config struct {
	Execute     string
	ExecuteFile string
	Model       string
	Interactive bool
	Terminal    bool
	Web         bool
	Lan         bool
	Port        string
	Install     bool
	Session     bool
	Yes         bool
	Setup       bool
	Help        bool
	PermInternet bool
	Verbose     bool
	PermExec    bool
}

func parseArgs(args []string) (Config, error) {
	cfg := Config{Port: "11313", PermInternet: true}

	for _, arg := range args[1:] {
		if arg == "-h" || arg == "--help" {
			cfg.Help = true
			return cfg, nil
		}
	}

	fs := flag.NewFlagSet("eva", flag.ContinueOnError)
	fs.SetOutput(os.Stdout)

	fs.StringVar(&cfg.Execute, "e", "", "Execute task as string")
	fs.StringVar(&cfg.ExecuteFile, "ef", "", "Execute task from file")
	fs.StringVar(&cfg.Model, "m", "", "Model to use")
	fs.BoolVar(&cfg.Interactive, "i", false, "Interactive REPL mode")
	fs.BoolVar(&cfg.Terminal, "basic_term", false, "Terminal compatibility mode (SSH/WSL)")
	fs.BoolVar(&cfg.Web, "web", false, "Web UI mode")
	fs.StringVar(&cfg.Port, "port", "11313", "Web UI port")
	fs.BoolVar(&cfg.Lan, "lan", false, "Serve on all interfaces")
	fs.BoolVar(&cfg.Install, "install", false, "Install as systemd service")
	fs.BoolVar(&cfg.Session, "session", false, "Enable session file")
	fs.BoolVar(&cfg.Yes, "y", false, "Skip confirmation prompt")
	fs.BoolVar(&cfg.PermInternet, "internet", true, "Allow internet access (web search)")
	fs.BoolVar(&cfg.Verbose, "verbose", false, "Enable verbose output")
	fs.BoolVar(&cfg.Help, "h", false, "Show this help")
	fs.BoolVar(&cfg.Setup, "setup", false, "Setup API keys")

	if err := fs.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			cfg.Help = true
			return cfg, nil
		}
		return cfg, err
	}

	return cfg, nil
}

func Run(args []string) error {
	cfg, err := parseArgs(args)
	if err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}

	if cfg.Help || cfg.Setup {
		printHelp()
		if cfg.Setup {
			fmt.Println("\n--- Setup ---")
			return setupAPIKeys()
		}
		return nil
	}

	if cfg.Execute == "" && cfg.ExecuteFile == "" && !cfg.Interactive && !cfg.Terminal && !cfg.Web && !cfg.Install {
		return runWeb(cfg.Port, cfg.Lan)
	}

	if cfg.Web {
		return runWeb(cfg.Port, cfg.Lan)
	}

	if cfg.Install {
		return installService(cfg.Port)
	}

	// Carrega config local
	home, _ := os.UserHomeDir()
	cfgPath := filepath.Join(home, ".eva", "config.json")
	localCfg := map[string]bool{}
	if data, err := os.ReadFile(cfgPath); err == nil {
		var tmp map[string]any
		if json.Unmarshal(data, &tmp) == nil {
			if v, ok := tmp["perm_internet"].(bool); ok {
				cfg.PermInternet = v
			}
			if v, ok := tmp["perm_read"].(bool); ok {
				localCfg["perm_read"] = v
			}
			if v, ok := tmp["perm_write"].(bool); ok {
				localCfg["perm_write"] = v
			}
			if v, ok := tmp["perm_delete"].(bool); ok {
				localCfg["perm_delete"] = v
			}
			if v, ok := tmp["perm_exec"].(bool); ok {
				cfg.PermExec = v
			}
			if v, ok := tmp["perm_root"].(bool); ok {
				localCfg["perm_root"] = v
			}
			if v, ok := tmp["verbose"].(bool); ok {
				cfg.Verbose = v
			}
		}
	}

	ag := agent.New(agent.Config{
		Model:   cfg.Model,
		Session: cfg.Session,
		Yes:     cfg.Yes,
		PermInternet: cfg.PermInternet,
		PermExec:    cfg.PermExec,
		Verbose:     cfg.Verbose,
		FirecrawlKey: os.Getenv("FIRECRAWL_API_KEY"),
	})

	if cfg.Interactive || cfg.Terminal {
		if cfg.Terminal {
			return ag.Terminal()
		}
		return ag.Interactive()
	}

	task := cfg.Execute
	if cfg.ExecuteFile != "" {
		data, err := os.ReadFile(cfg.ExecuteFile)
		if err != nil {
			return fmt.Errorf("error reading file: %w", err)
		}
		task = string(data)
	}

	return ag.Execute(task, false)
}

func killExistingEvaOnPort(port string) {
	conn, err := net.DialTimeout("tcp", "localhost:"+port, 2*time.Second)
	if err != nil {
		return // porta livre
	}
	conn.Close()

	cmd := exec.Command("sh", "-c", fmt.Sprintf("lsof -ti tcp:%s -sTCP:LISTEN", port))
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return
	}
	pid := strings.TrimSpace(string(out))
	if pid == "" {
		return
	}

	cmd = exec.Command("ps", "-p", pid, "-o", "comm=")
	out, err = cmd.Output()
	if err != nil {
		return
	}
	comm := strings.TrimSpace(string(out))
	if strings.Contains(strings.ToLower(comm), "eva") {
		fmt.Printf("Matando eva anterior (PID %s) na porta %s...\n", pid, port)
		exec.Command("kill", "-9", pid).Run()
		time.Sleep(1 * time.Second)
	}
}

func runWeb(port string, lan bool) error {
	killExistingEvaOnPort(port)

	// Redireciona logs para arquivo
	logFile, err := os.OpenFile("/tmp/eva.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err == nil {
		log.SetOutput(logFile)
	}

	exe, _ := os.Executable()
	_ = exe // binary is self-contained via embed

	http.HandleFunc("/marked.min.js", func(w http.ResponseWriter, r *http.Request) {
		data, _ := webFiles.ReadFile("web/marked.min.js")
		w.Header().Set("Content-Type", "application/javascript")
		w.Write(data)
	})

	// Config endpoints
	http.HandleFunc("/config", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		home, _ := os.UserHomeDir()
		data, err := os.ReadFile(filepath.Join(home, ".eva", "config.json"))
		if err != nil {
			json.NewEncoder(w).Encode(map[string]any{})
			return
		}
		w.Write(data)
	})

	http.HandleFunc("/config/save", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			if err := r.ParseForm(); err != nil {
				http.Error(w, "bad request", 400)
				return
			}
			home, _ := os.UserHomeDir()
			os.MkdirAll(filepath.Join(home, ".eva"), 0755)
			cfg := map[string]any{
				"firecrawl":     r.FormValue("firecrawl"),
				"perm_internet": r.FormValue("perm_internet") == "true",
				"perm_read":     r.FormValue("perm_read") == "true",
				"perm_write":    r.FormValue("perm_write") == "true",
				"perm_delete":   r.FormValue("perm_delete") == "true",
				"perm_exec":     r.FormValue("perm_exec") == "true",
				"perm_root":     r.FormValue("perm_root") == "true",
				"verbose":       r.FormValue("verbose") == "true",
			}
			data, _ := json.Marshal(cfg)
			os.WriteFile(filepath.Join(home, ".eva", "config.json"), data, 0644)
			w.Write([]byte(`{"ok":true}`))
		}
	})

	// Conversations endpoints
	http.HandleFunc("/conversations", func(w http.ResponseWriter, r *http.Request) {
		home, _ := os.UserHomeDir()
		dir := filepath.Join(home, ".eva", "conversations")
		os.MkdirAll(dir, 0755)

		if r.Method == "DELETE" {
			id := r.URL.Query().Get("id")
			if id == "" || strings.ContainsAny(id, "/\\..") {
				http.Error(w, "invalid id", 400)
				return
			}
			os.Remove(filepath.Join(dir, id+".json"))
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"ok":true}`))
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			json.NewEncoder(w).Encode([]map[string]any{})
			return
		}
		var convs []map[string]any
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
				id := strings.TrimSuffix(e.Name(), ".json")
				info, _ := e.Info()
				title := id[:min(16, len(id))] + "..."
				// Extract first user message as title
				if data, err := os.ReadFile(filepath.Join(dir, e.Name())); err == nil {
					var msgs []map[string]any
					if json.Unmarshal(data, &msgs) == nil {
						for _, m := range msgs {
							if m["role"] == "user" {
								if c, ok := m["content"].(string); ok && c != "" {
									if len(c) > 50 {
										title = c[:50] + "..."
									} else {
										title = c
									}
									break
								}
							}
						}
					}
				}
				convs = append(convs, map[string]any{
					"id":    id,
					"time":  info.ModTime().Format("02/01 15:04"),
					"title": title,
				})
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(convs)
	})

	http.HandleFunc("/conversation", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if id == "" {
			http.Error(w, "missing id", 400)
			return
		}
		home, _ := os.UserHomeDir()
		path := filepath.Join(home, ".eva", "conversations", id+".json")
		data, err := os.ReadFile(path)
		if err != nil {
			http.Error(w, "not found", 404)
			return
		}
		var msgs []agent.Message
		json.Unmarshal(data, &msgs)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(msgs)
	})

	http.HandleFunc("/conversation/save", func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		if id == "" {
			http.Error(w, "missing id", 400)
			return
		}
		var msgs []agent.Message
		json.NewDecoder(r.Body).Decode(&msgs)
		home, _ := os.UserHomeDir()
		dir := filepath.Join(home, ".eva", "conversations")
		os.MkdirAll(dir, 0755)
		data, _ := json.Marshal(msgs)
		os.WriteFile(filepath.Join(dir, id+".json"), data, 0644)
		w.Write([]byte(`{"ok":true}`))
	})

	// Main handler
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			data, _ := webFiles.ReadFile("web/index.html")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(data)
			return
		}
		if r.Method == "POST" {
			cmd := r.FormValue("command")
			model := r.FormValue("model")
			gateway := r.FormValue("gateway")
			firecrawl := r.FormValue("firecrawl")
			permInternet := r.FormValue("perm_internet") == "true"
			permRead := r.FormValue("perm_read") == "true"
			permWrite := r.FormValue("perm_write") == "true"
			permDelete := r.FormValue("perm_delete") == "true"
			permExec := r.FormValue("perm_exec") == "true"
			permRoot := r.FormValue("perm_root") == "true"
			verbose := r.FormValue("verbose") == "true"
			sessionID := r.FormValue("session_id")
			if sessionID == "" {
				sessionID = fmt.Sprintf("%d", time.Now().UnixNano())
			}

			cfg := agent.Config{Yes: true, PermInternet: true, Verbose: verbose}
			if model != "" {
				cfg.Model = model
			}
			if gateway != "" {
				cfg.Gateway = gateway
			}
			if firecrawl != "" {
				cfg.FirecrawlKey = firecrawl
			}
			cfg.PermInternet = permInternet
			cfg.PermRead = permRead
			cfg.PermWrite = permWrite
			cfg.PermDelete = permDelete
			cfg.PermExec = permExec
			cfg.PermRoot = permRoot

			sessionMutex.Lock()
			var ag *agent.Agent
			ag = agent.New(cfg)
			// Load existing conversation history
			home2, _ := os.UserHomeDir()
			convPath := filepath.Join(home2, ".eva", "conversations", sessionID+".json")
			if convData, err := os.ReadFile(convPath); err == nil {
				var prevMsgs []agent.Message
				if json.Unmarshal(convData, &prevMsgs) == nil {
					ag.SetMessages(prevMsgs)
				}
			}
			sessions[sessionID] = ag
			sessionMutex.Unlock()

			err := ag.Execute(cmd, false)
			var out string
			if err != nil {
				out = err.Error()
			} else {
				out = ag.GetOutput()
			}

			// Salva conversa após execução
			saveConversation(sessionID, ag)

			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{
				"output":              out,
				"session_id":          sessionID,
				"messages":            ag.GetMessages(),
				"system_prompt_bytes": ag.SystemPromptBytes(),
			})
			return
		}
	})

	// Logs endpoints
	http.HandleFunc("/system-prompt-size", func(w http.ResponseWriter, r *http.Request) {
		ag := agent.New(agent.Config{})
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]int{"bytes": ag.SystemPromptBytes()})
	})

	http.HandleFunc("/logs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-cache")

		data, err := os.ReadFile("/tmp/eva.log")
		if err != nil {
			json.NewEncoder(w).Encode(map[string]any{"entries": []any{}})
			return
		}
		lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
		var entries []string
		for _, l := range lines {
			if strings.TrimSpace(l) != "" {
				entries = append(entries, l)
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"entries": entries})
	})

	http.HandleFunc("/gwlogs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-cache")

		gwURL := "http://localhost:1313/logs"
		resp, err := http.Get(gwURL)
		if err != nil {
			json.NewEncoder(w).Encode(map[string]any{"logs": []any{}, "error": err.Error()})
			return
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		w.Write(data)
	})

	// Files endpoints
	http.HandleFunc("/files/", func(w http.ResponseWriter, r *http.Request) {
		home, _ := os.UserHomeDir()
		allowedDirs := []string{home, "."}

		if r.Method == "GET" {
			path := r.URL.Query().Get("path")
			if path == "" {
				path = "."
			}

			// Sanitize: resolve path absoluto
			absPath, err := filepath.Abs(path)
			if err != nil {
				http.Error(w, "invalid path", 400)
				return
			}

			// Verifica se está dentro de um diretório permitido
			allowed := false
			for _, dir := range allowedDirs {
				absDir, _ := filepath.Abs(dir)
				if absPath == absDir || strings.HasPrefix(absPath, absDir+string(filepath.Separator)) {
					allowed = true
					break
				}
			}
			if !allowed {
				http.Error(w, "access denied: path outside allowed directories", 403)
				return
			}

			data, err := os.ReadFile(absPath)
			if err == nil {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				w.Write(data)
				return
			}
			entries, err := os.ReadDir(absPath)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			var files []map[string]any
			for _, e := range entries {
				info, _ := e.Info()
				files = append(files, map[string]any{
					"name":  e.Name(),
					"isDir": e.IsDir(),
					"size":  info.Size(),
				})
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(files)
			return
		}

		if r.Method == "PUT" || r.Method == "POST" {
			path := r.FormValue("path")
			content := r.FormValue("content")

			// Sanitize: resolve path absoluto
			absPath, err := filepath.Abs(path)
			if err != nil {
				http.Error(w, "invalid path", 400)
				return
			}

			// Verifica se está dentro de um diretório permitido
			allowed := false
			for _, dir := range allowedDirs {
				absDir, _ := filepath.Abs(dir)
				if absPath == absDir || strings.HasPrefix(absPath, absDir+string(filepath.Separator)) {
					allowed = true
					break
				}
			}
			if !allowed {
				http.Error(w, "access denied: path outside allowed directories", 403)
				return
			}

			err = os.WriteFile(absPath, []byte(content), 0644)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
		}
	})

	host := "localhost"
	if lan {
		host = ""
	}
	log.Printf("EVA Web http://localhost:%s", port)
	return http.ListenAndServe(host+":"+port, nil)
}

// Salva conversa em arquivo
func saveConversation(sessionID string, ag *agent.Agent) {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".eva", "conversations")
	os.MkdirAll(dir, 0755)
	path := filepath.Join(dir, sessionID+".json")
	data, _ := json.Marshal(ag.GetMessages())
	os.WriteFile(path, data, 0644)
}

func installService(port string) error {
	if runtime.GOOS != "linux" {
		log.Fatal("A instalação como serviço só é suportada no Linux.")
	}

	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("erro ao obter caminho do executável: %w", err)
	}
	execPath, _ = filepath.Abs(execPath)
	workDir := filepath.Dir(execPath)

	username := os.Getenv("SUDO_USER")
	if username == "" {
		username = "root"
	}

	service := fmt.Sprintf(`[Unit]
Description=EVA AI Agent Web
After=network.target

[Service]
Type=simple
User=%s
WorkingDirectory=%s
ExecStart=%s -web -lan -port %s
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
`, username, workDir, execPath, port)

	path := "/etc/systemd/system/eva.service"
	if err := os.WriteFile(path, []byte(service), 0644); err != nil {
		return fmt.Errorf("write service file: %w", err)
	}

	fmt.Printf("Service installed: %s\n", path)
	return nil
}

func printHelp() {
	fmt.Println(`EVA - AI Agent CLI

Usage:
  eva -e "command"     Execute task
  eva -i              Interactive mode
  eva -term           Terminal mode (SSH/WSL)
  eva -web            Web UI
  eva -setup          Setup API keys

Options:
  -e string    Execute task
  -ef file     Execute from file
  -i           Interactive mode
  -term        Terminal mode
  -web         Web UI
  -lan         Serve on LAN (all interfaces)
  -port        Web port (default 11313)
  -install     Install as systemd service
  -y           Skip confirmation
  -h           Help`)
}

func setupAPIKeys() error {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".eva")
	os.MkdirAll(dir, 0755)
	path := filepath.Join(dir, ".env")

	var existing string
	if data, err := os.ReadFile(path); err == nil {
		existing = string(data)
	}

	fmt.Print("Firecrawl API Key (fc-...): ")
	reader := bufio.NewReader(os.Stdin)
	key, _ := reader.ReadString('\n')
	key = strings.TrimSpace(key)

	if key == "" && existing != "" {
		fmt.Println("Using existing key")
		return nil
	}

	if key == "" {
		return fmt.Errorf("no key provided")
	}

	env := fmt.Sprintf("FIRECRAWL_API_KEY=%s", key)
	if existing != "" && !strings.Contains(existing, "FIRECRAWL_API_KEY") {
		env = existing + "\n" + env
	}

	os.WriteFile(path, []byte(env), 0644)
	fmt.Println("API key saved to", path)
	return nil
}

func main() {
	if err := Run(os.Args); err != nil {
		log.Fatal(err)
	}
}
