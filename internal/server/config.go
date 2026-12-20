package server

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Config holds all CLI configuration.
type Config struct {
	Execute            string
	ExecuteFile        string
	Model              string
	APIKey             string
	Gateway            string
	FirecrawlKey       string
	Interactive        bool
	Terminal           bool
	Web                bool
	Lan                bool
	Port               string
	HTTPS              bool   // enable HTTPS with self-signed certificate
	HTTPSPort          string // HTTPS port (default 11333)
	Install            bool
	Session            bool
	Yes                bool
	Setup              bool
	Help               bool
	PermInternet       bool
	Verbose            bool
	PermExec           bool
	TerminalEnabled    bool // enable web terminal (not settable via HTTP)
	InsecureSkipVerify bool // skip TLS verification
}

func ParseArgs(args []string) (Config, error) {
	cfg := Config{Port: "11313", HTTPSPort: "11333", PermInternet: true}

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
	fs.StringVar(&cfg.Gateway, "gateway", "", "LLM Gateway URL (e.g. https://api.deepseek.com/v1/chat/completions)")
	fs.StringVar(&cfg.APIKey, "k", "", "LLM API Key")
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
	fs.BoolVar(&cfg.InsecureSkipVerify, "insecure", false, "Skip TLS verification")
	fs.BoolVar(&cfg.HTTPS, "https", false, "Enable HTTPS with self-signed certificate")
	fs.StringVar(&cfg.HTTPSPort, "https-port", "11333", "HTTPS port (default 11333)")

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
  -k string    LLM API Key
  -lan         Serve on LAN (all interfaces)
  -port        Web port (default 11313)
  -https       Enable HTTPS with self-signed certificate
  -https-port  HTTPS port (default 11333)
  -install     Install as systemd service (requires root)
  -y           Skip confirmation
  -insecure    Skip TLS verification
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

	reader := bufio.NewReader(os.Stdin)

	fmt.Print("LLM API Key: ")
	llmKey, _ := reader.ReadString('\n')
	llmKey = strings.TrimSpace(llmKey)

	fmt.Print("Firecrawl API Key (fc-...): ")
	fcKey, _ := reader.ReadString('\n')
	fcKey = strings.TrimSpace(fcKey)

	if llmKey == "" && fcKey == "" && existing != "" {
		fmt.Println("Using existing keys")
		return nil
	}

	env := existing
	if llmKey != "" {
		if strings.Contains(env, "LLM_API_KEY") {
			// Replace existing
			re := regexp.MustCompile(`(?m)^LLM_API_KEY=.*$`)
			env = re.ReplaceAllString(env, "LLM_API_KEY="+llmKey)
		} else {
			if env != "" && !strings.HasSuffix(env, "\n") {
				env += "\n"
			}
			env += "LLM_API_KEY=" + llmKey
		}
	}

	if fcKey != "" {
		if strings.Contains(env, "FIRECRAWL_API_KEY") {
			re := regexp.MustCompile(`(?m)^FIRECRAWL_API_KEY=.*$`)
			env = re.ReplaceAllString(env, "FIRECRAWL_API_KEY="+fcKey)
		} else {
			if env != "" && !strings.HasSuffix(env, "\n") {
				env += "\n"
			}
			env += "FIRECRAWL_API_KEY=" + fcKey
		}
	}

	os.WriteFile(path, []byte(env), 0644)
	fmt.Println("API keys saved to", path)
	return nil
}

const evaUser = "eva"
const evaHome = "/var/lib/eva"
const evaBin = "/usr/local/bin/eva"

func InstallService(port string, https bool, httpsPort string) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("service install only supported on Linux")
	}
	if os.Getuid() != 0 {
		return fmt.Errorf("instalaçāo como serviço requer root — execute com sudo")
	}

	// ── 0. Detectar shell do usuário que invocou sudo ─────────────────────────
	userShell := os.Getenv("SHELL")
	if userShell == "" {
		origUser := os.Getenv("SUDO_USER")
		if origUser == "" {
			origUser = os.Getenv("USER")
		}
		if origUser != "" {
			userShell = shellFromPasswd(origUser)
		}
	}
	if userShell == "" {
		userShell = "/bin/bash"
	}
	fmt.Printf("Usando shell: %s\n", userShell)

	// ── 0. Parar serviço se estiver rodando (libera binário e usuário) ────────
	if run("systemctl", "is-active", "--quiet", "eva") == nil {
		fmt.Println("Parando serviço EVA em execução...")
		run("systemctl", "stop", "eva")
	}

	// ── 1. Criar usuário de sistema 'eva' se não existir ─────────────────────
	if err := run("id", "-u", evaUser); err != nil {
		fmt.Printf("Criando usuário de sistema '%s'...\n", evaUser)
		if err := run("useradd",
			"-r",          // system user
			"-M",          // não criar home automaticamente
			"-d", evaHome, // home dir no passwd
			"-s", userShell,
			"-c", "EVA AI Agent",
			evaUser,
		); err != nil {
			return fmt.Errorf("criar usuário %s: %w", evaUser, err)
		}
	} else {
		fmt.Printf("Usuário '%s' já existe — corrigindo home dir e shell...\n", evaUser)
		run("usermod", "-d", evaHome, "-s", userShell, evaUser)
	}

	// ── 2. Criar diretório home e .eva/ do usuário eva ────────────────────────
	evaDataDir := filepath.Join(evaHome, ".eva")
	if err := os.MkdirAll(evaDataDir, 0750); err != nil {
		return fmt.Errorf("criar %s: %w", evaDataDir, err)
	}
	if err := run("chown", "-R", evaUser+":"+evaUser, evaHome); err != nil {
		return fmt.Errorf("chown %s: %w", evaHome, err)
	}
	fmt.Printf("Diretório home: %s\n", evaHome)
	fmt.Printf("Configs em:    %s\n", evaDataDir)

	// ── 3. Copiar binário via rename atômico (evita "text file busy") ─────────
	execPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("obter caminho do executável: %w", err)
	}
	execPath, _ = filepath.Abs(execPath)

	if execPath != evaBin {
		data, err := os.ReadFile(execPath)
		if err != nil {
			return fmt.Errorf("ler binário: %w", err)
		}
		tmp := evaBin + ".new"
		if err := os.WriteFile(tmp, data, 0755); err != nil {
			return fmt.Errorf("escrever binário temporário: %w", err)
		}
		if err := os.Rename(tmp, evaBin); err != nil {
			os.Remove(tmp)
			return fmt.Errorf("instalar binário: %w", err)
		}
		fmt.Printf("Binário instalado: %s\n", evaBin)
	}

	// ── 4. Criar unit systemd ────────────────────────────────────────────────
	httpsFlag := ""
	if https {
		httpsFlag = " -https -https-port " + httpsPort
	}
	unit := fmt.Sprintf(`[Unit]
Description=EVA - Agente de IA
After=network.target

[Service]
Type=simple
User=%s
Group=%s
WorkingDirectory=%s
Environment=HOME=%s
ExecStart=%s -web -lan%s
Restart=always
RestartSec=5
NoNewPrivileges=true

[Install]
WantedBy=multi-user.target
`, evaUser, evaUser, evaHome, evaHome, evaBin, httpsFlag)

	unitPath := "/etc/systemd/system/eva.service"
	if err := os.WriteFile(unitPath, []byte(unit), 0644); err != nil {
		return fmt.Errorf("escrever unit: %w", err)
	}
	fmt.Printf("Unit instalada: %s\n", unitPath)

	// ── 5. Recarregar systemd e habilitar serviço ────────────────────────────
	if err := run("systemctl", "daemon-reload"); err != nil {
		return fmt.Errorf("systemctl daemon-reload: %w", err)
	}
	if err := run("systemctl", "enable", "eva"); err != nil {
		return fmt.Errorf("systemctl enable: %w", err)
	}

	// ── 6. Iniciar serviço agora ─────────────────────────────────────────────
	fmt.Println("Iniciando serviço EVA...")
	if err := run("systemctl", "start", "eva"); err != nil {
		return fmt.Errorf("systemctl start: %w", err)
	}

	fmt.Println()
	fmt.Println("✅ Serviço EVA instalado e iniciado com sucesso!")
	fmt.Printf("   Usuário: %s (shell: %s)\n", evaUser, userShell)
	fmt.Printf("   Home:    %s\n", evaHome)
	fmt.Printf("   Binário: %s\n", evaBin)
	fmt.Println("   Reinício automático: habilitado (WantedBy=multi-user.target)")
	fmt.Println()
	fmt.Println("Para status:   sudo systemctl status eva")
	fmt.Println("Para logs:     sudo journalctl -u eva -f")
	fmt.Println("Para parar:    sudo systemctl stop eva")
	return nil
}

// shellFromPasswd lê o shell de um usuário em /etc/passwd.
func shellFromPasswd(username string) string {
	data, err := os.ReadFile("/etc/passwd")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.Split(line, ":")
		if len(parts) >= 7 && parts[0] == username {
			return strings.TrimSpace(parts[6])
		}
	}
	return ""
}

// run executa um comando externo, descartando stdout mas preservando stderr.
func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = nil
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
