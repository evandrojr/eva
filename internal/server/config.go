package server

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Config holds all CLI configuration.
type Config struct {
	Execute         string
	ExecuteFile     string
	Model           string
	Interactive     bool
	Terminal        bool
	Web             bool
	Lan             bool
	Port            string
	Install         bool
	Session         bool
	Yes             bool
	Setup           bool
	Help            bool
	PermInternet    bool
	Verbose         bool
	PermExec        bool
	TerminalEnabled bool // enable web terminal (not settable via HTTP)
}

func ParseArgs(args []string) (Config, error) {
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
	fs.BoolVar(&cfg.TerminalEnabled, "terminal", false, "Enable web terminal (PTY) — cannot be enabled via HTTP")

	if err := fs.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			cfg.Help = true
			return cfg, nil
		}
		return cfg, err
	}

	return cfg, nil
}

func PrintHelp() {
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

func SetupAPIKeys() error {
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

func InstallService(port string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("service install only supported on Linux")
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
