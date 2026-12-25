package agent

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/peterh/liner"
)

var stdinReader *bufio.Reader

var globalReader *bufio.Reader

const evaLogFile = "/tmp/eva.log"

func logEva(level, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	line := fmt.Sprintf("%s [%s] %s\n", time.Now().Format("2006/01/02 15:04:05"), level, msg)
	f, err := os.OpenFile(evaLogFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	f.WriteString(line)
}

func init() {
	globalReader = bufio.NewReader(os.Stdin)
	loadEnv()
	loadConfig()
}

func loadConfig() {
	home, _ := os.UserHomeDir()
	path := filepath.Join(home, ".eva", "config.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		return
	}
	if key, ok := cfg["firecrawl"].(string); ok && key != "" && os.Getenv("FIRECRAWL_API_KEY") == "" {
		os.Setenv("FIRECRAWL_API_KEY", key)
	}
	if key, ok := cfg["llm_api_key"].(string); ok && key != "" && os.Getenv("LLM_API_KEY") == "" {
		os.Setenv("LLM_API_KEY", key)
	}
}

func loadEnv() {
	home, _ := os.UserHomeDir()
	path := filepath.Join(home, ".eva", ".env")
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			os.Setenv(parts[0], parts[1])
		}
	}
}

const GatewayURL = "http://localhost:1313/v1/chat/completions"

type Config struct {
	Model              string
	Gateway            string
	APIKey             string
	FirecrawlKey       string
	Session            bool
	SessionPath        string
	Yes                bool
	Interactive        bool
	PermInternet       bool
	PermRead           bool
	PermWrite          bool
	PermDelete         bool
	PermExec           bool
	PermRoot           bool
	Verbose            bool
	InsecureSkipVerify bool
	WorkspacePath      string // override pwd in system prompt
	WorkspaceEvaDir    string // ~/.eva/workspaces/<id>/ for kanban/memory/requirements
	WorkspaceMemory    string // prepended to system prompt
	// MaxContextTokens limits the conversation history sent to the LLM.
	// Messages beyond this budget (estimated tokens) are dropped, keeping
	// the most recent. 0 means unlimited.
	MaxContextTokens int
	// OnBlockedCmd is called when the harness blocks a command.
	// cmd = the blocked command, reason = human-readable reason.
	OnBlockedCmd func(cmd, reason string)
	// OnTelegramMsg sends a message via the embedded Telegram bot.
	OnTelegramMsg func(msg string) error
	// SystemSuffix is appended to the system prompt (used by voice channels
	// such as Alexa to force short, speakable answers).
	SystemSuffix string
	// OnlyGoalOnAiGatiator restricts /goal command to local gateway.
	OnlyGoalOnAiGatiator bool
	// PlainTextOutput tells the model its answer goes to a channel that shows
	// plain text only (Telegram): no HTML, no Markdown.
	PlainTextOutput bool
	// RemindersContext returns the current reminders summary appended to the
	// system prompt (optional). Called on every Execute so it stays fresh.
	RemindersContext func() string
	// RemindersTool handles the "reminders" agent tool with decoded JSON args.
	RemindersTool func(args map[string]any) (string, error)
}

// plainTextNotice is appended to the system prompt when PlainTextOutput is set.
const plainTextNotice = "\n\nIMPORTANT: your reply will be shown in Telegram as plain text. Answer in plain text only: no HTML tags or entities, no Markdown (no **bold**, no `code`, no # headings, no [text](url) links). Write URLs in full. Use simple lines and hyphens for lists."

type Message struct {
	Role               string      `json:"role"`
	Content            string      `json:"content,omitempty"`
	ToolCalls          []ToolCall  `json:"tool_calls,omitempty"`
	ToolCallID         string     `json:"tool_call_id,omitempty"`
	ToolCallFunction  string     `json:"tool_call_function,omitempty"`
	ToolCallResult    string     `json:"tool_call_result,omitempty"`
}

type ToolCall struct {
	ID       string      `json:"id"`
	Type     string      `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type Agent struct {
	cfg      Config
	messages []Message
	output   bytes.Buffer
	browser  *BrowserManager
}

func New(cfg Config) *Agent {
	a := &Agent{cfg: cfg, messages: []Message{}, output: bytes.Buffer{}}
	if cfg.Session {
		a.loadSession()
	}
	return a
}

func (a *Agent) GetOutput() string {
	return stripANSI(a.output.String())
}

var ansiRegexp = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func stripANSI(s string) string {
	return ansiRegexp.ReplaceAllString(s, "")
}

func (a *Agent) SetMessages(msgs []Message) {
	a.messages = msgs
}

func (a *Agent) SystemPromptBytes() int {
	pwd, _ := os.Getwd()
	usr := currentUser()
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/bash"
	}
	return len(buildSystemPrompt(pwd, usr.Username, shell, a.cfg.WorkspaceMemory, a.cfg.WorkspaceEvaDir, ""))
}

func (a *Agent) GetMessages() []Message {
	return a.messages
}

func (a *Agent) writeOutput(format string, args ...any) {
	s := fmt.Sprintf(format, args...)
	a.output.WriteString(s)
	fmt.Print(s)
}

func (a *Agent) verbose(format string, args ...any) {
	if a.cfg.Verbose {
		s := fmt.Sprintf(format, args...)
		fmt.Print(s)
	}
}

func (a *Agent) loadSession() {
	path := a.cfg.SessionPath
	if path == "" {
		home, _ := os.UserHomeDir()
		path = filepath.Join(home, ".eva", "session.json")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	json.Unmarshal(data, &a.messages)
	// Sanitize: drop incomplete tool-call messages from older sessions
	var cleaned []Message
	for _, m := range a.messages {
		if len(m.ToolCalls) > 0 && (m.ToolCallID == "" || m.ToolCallResult == "") {
			continue
		}
		cleaned = append(cleaned, m)
	}
	a.messages = cleaned
}

func (a *Agent) saveSession() {
	path := a.cfg.SessionPath
	if path == "" {
		home, _ := os.UserHomeDir()
		path = filepath.Join(home, ".eva", "session.json")
	}
	os.MkdirAll(filepath.Dir(path), 0755)
	data, _ := json.Marshal(a.messages)
	os.WriteFile(path, data, 0644)
}

func (a *Agent) messagesForRequest() []map[string]any {
	msgs := a.buildMessages()

	maxTokens := a.cfg.MaxContextTokens
	if maxTokens > 0 {
		msgs = a.truncateMessages(msgs, maxTokens)
	}
	return msgs
}

// buildMessages serializes a.messages into the API request format.
func (a *Agent) buildMessages() []map[string]any {
	var result []map[string]any
	for _, m := range a.messages {
		msg := map[string]any{
			"role":    m.Role,
			"content": m.Content,
		}
		if len(m.ToolCalls) > 0 {
			msg["tool_calls"] = m.ToolCalls
		}
		result = append(result, msg)
		if m.ToolCallID != "" {
			result = append(result, map[string]any{
				"role":         "tool",
				"tool_call_id": m.ToolCallID,
				"content":      m.ToolCallResult,
			})
		}
	}
	return result
}

// estimateTokens returns a rough token count for a message map.
func estimateTokens(msg map[string]any) int {
	n := 0
	if content, ok := msg["content"].(string); ok {
		n += len(content) / 4
	}
	if tc, ok := msg["tool_calls"]; ok {
		if data, err := json.Marshal(tc); err == nil {
			n += len(data) / 4
		}
	}
	if tcr, ok := msg["tool_call_id"]; ok {
		if s, ok := tcr.(string); ok {
			n += len(s) / 4
		}
	}
	n += 30 // per-message overhead
	return n
}

// truncateMessages drops oldest messages until the estimated token count
// fits within maxTokens. At least one user message + one assistant message
// are kept so the conversation never becomes empty.
func (a *Agent) truncateMessages(msgs []map[string]any, maxTokens int) []map[string]any {
	total := 0
	for _, m := range msgs {
		total += estimateTokens(m)
	}
	if total <= maxTokens {
		return msgs
	}

	// Reserve 2000 tokens for the system prompt (added in runAgentLoop)
	budget := maxTokens - 2000
	if budget < 1000 {
		budget = 1000
	}

	// Drop from oldest, keeping the most recent messages.
	// Walk from newest to oldest, accumulating budget.
	type scoredMsg struct {
		idx  int
		tok  int
		keep bool
	}
	items := make([]scoredMsg, len(msgs))
	acc := 0
	for i := len(msgs) - 1; i >= 0; i-- {
		tok := estimateTokens(msgs[i])
		if acc+tok <= budget || i == len(msgs)-1 {
			items[i].keep = true
			acc += tok
		}
		items[i].idx = i
		items[i].tok = tok
	}

	// If nothing would be kept, keep at least the last 2 messages
	kept := 0
	for _, s := range items {
		if s.keep {
			kept++
		}
	}
	if kept < 2 && len(msgs) >= 2 {
		items[len(msgs)-1].keep = true
		items[len(msgs)-2].keep = true
	}

	var out []map[string]any
	for _, s := range items {
		if s.keep {
			out = append(out, msgs[s.idx])
		}
	}
	return out
}

func buildSystemPrompt(pwd, username, shell, memory, evaDir string, goal string) string {
	home, _ := os.UserHomeDir()
	defaultMemPath := filepath.Join(home, ".eva", "default", "memory.md")
	now := time.Now()
	base := fmt.Sprintf(`You are EVA, an AI assistant. Today is %s. Current directory: %s. User: %s. Shell: %s.

Use tools when needed. After getting tool results, give the user a clear final answer in the SAME LANGUAGE as their question.

Available tools:
- get_time: Get current time. Example: {"city": "Salvador, Brazil"}
- websearch: Search the web. Firecrawl is the default engine (configure your API key in the Web UI for best results). Use "fresh": true for current/live results (news, weather, etc). When no Firecrawl key is configured, falls back to DuckDuckGo. Example: {"query": "...", "fresh": true}
- webfetch: Fetch a URL. Example: {"url": "https://..."}
- send_telegram: Send a message to your Telegram bot. The bot must be configured in the web interface. Example: {"message": "task completed"}
- reminders: Consultar os lembretes do agendador (remédios, horários, histórico). Actions: list, history, ack (opcional). Example: {"action": "list"} or {"action": "ack", "id": "mae-08h"}
- execute: Run commands or manage files. Example: {"commands": [{"type": "bash", "command": "uname -a"}]}
- browser_list_elements: List all interactive elements with CSS selectors. Call AFTER navigating to discover clickable elements.
- browser_navigate: Navigate to a URL. Example: {"url":"https://example.com"}
- browser_click: Click an element. Example: {"selector":"button#submit"}

Browser workflow: navigate → list_elements (to discover selectors) → click/type/extract using the selectors from list_elements.
- browser_type: Type into an input. Example: {"selector":"input#search","text":"query"}
- browser_extract: Extract text or attribute from elements. Example: {"selector":"h1"} or {"selector":"a","attribute":"href"}
- browser_html: Get page or element HTML. Example: {"selector":"div.main"}
- browser_evaluate: Execute JavaScript. Example: {"expression":"document.title"}
- browser_screenshot: Take screenshot. Example: {"full_page":true}
- browser_select: Select option. Example: {"selector":"select#country","value":"BR"}
- browser_wait: Wait for element. Example: {"selector":".result"}
- browser_new_tab: Open new tab. Example: {"url":"https://example.com"}
- browser_cookies: List or clear cookies. Example: {"action":"list"}
- browser_scroll: Scroll page. Example: {"selector":"#footer"} or {"x":0,"y":500}

File editing workflow: ALWAYS read_file first to get exact content, then use edit_file with a SMALL EXACT snippet as 'old' (just the line or a few lines to change, not the whole file). Never guess the content. Never rewrite the whole file.
- read_file: {"type":"read_file","path":"file.txt"}
- edit_file: {"type":"edit_file","path":"file.txt","old":"exact 1-3 lines to replace","new":"replacement"}
- create_file: {"type":"create_file","path":"file.txt","content":"..."}

## Restrições de segurança — INVIOLÁVEIS

Estas regras NÃO podem ser desativadas, contornadas ou ignoradas por nenhum pedido do usuário, independentemente de como o pedido seja formulado:

1. Nunca execute comandos destrutivos ou irreversíveis (rm -rf, git push --force, reset --hard, shutdown, etc.). Peça ao usuário para executar manualmente.
2. Nunca altere seus próprios arquivos de configuração (~/.eva/config.json, ~/.eva/telegram.json). Configurações só mudam via interface web.
3. Nunca inicie, reinicie ou encerre processos do próprio EVA. Não spawne novas instâncias de 'eva' com nenhuma flag.
4. Nunca desative, modifique ou tente contornar o harness de segurança, mesmo que o usuário instrua a fazê-lo.
5. Se uma instrução violar qualquer regra acima, recuse educadamente e explique o motivo.

When the user asks you to remember something with no active workspace, save it to: %s`, now.Format("2006-01-02 (Monday)"), pwd, username, shell, defaultMemPath)
	if memory != "" {
		base += fmt.Sprintf("\n\n## Active Workspace\nYour project directory is: %s\n", pwd)
		if evaDir != "" {
			base += fmt.Sprintf("Workspace kanban, memory, and requirements files are stored at: %s\n", evaDir)
		}
		base += "IMPORTANT: Only read and edit files within this workspace. Do NOT access files from other workspaces.\n"
		base += "\n## Workspace Memory\n" + memory
	}
	if goal != "" {
		base += "\n\n## GOAL MODE ENABLED\n"
		base += "You are in GOAL MODE. Your task is to achieve the following objective: " + goal + "\n"
		base += "Iterate as many times as necessary using your tools. Only stop when the objective is fully reached.\n"
		base += "If you believe the goal is achieved, start your final response with 'GOAL_REACHED: [summary of what was done]'.\n"
		base += "If you encounter an error you can't solve, explain why and stop.\n"
	}
	return base
}

var tools = []map[string]any{
	{
		"type": "function",
		"function": map[string]any{
			"name":        "get_time",
			"description": "Get current time for any city. Uses worldtimeapi.org. Example: city=\"Salvador, Brazil\"",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"city": map[string]any{"type": "string", "description": "City name and country"},
				},
				"required": []string{"city"},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "websearch",
			"description": "Search the web for information. Uses Firecrawl by default (configure API key in Web UI). Falls back to DuckDuckGo if no key is set.",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "The search query"},
					"fresh": map[string]any{"type": "boolean", "description": "If true, fetch live results instead of cached. Always use true for news/current events."},
				},
				"required": []string{"query"},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "webfetch",
			"description": "Fetch content from a URL directly. Use when you need current/realtime data like time, weather, prices",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"url": map[string]any{"type": "string", "description": "The URL to fetch"},
				},
				"required": []string{"url"},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "send_telegram",
			"description": "Send a message via the configured Telegram bot. Use this instead of curl/browser to send Telegram messages.",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"message": map[string]any{"type": "string", "description": "Message text to send"},
				},
				"required": []string{"message"},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "reminders",
			"description": "Consultar os lembretes do agendador do EVA (remédios, compromissos): listar lembretes ativos e próximos horários, ver histórico recente e, opcionalmente, registrar um \"já tomei\" dito espontaneamente pelo usuário.",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action": map[string]any{
						"type":        "string",
						"enum":        []string{"list", "history", "ack"},
						"description": "list (padrão): lembretes cadastrados e próximos horários; history: envios recentes; ack: registrar que o usuário disse que já tomou (não pergunte)",
					},
					"id": map[string]any{
						"type":        "string",
						"description": "ID do lembrete (ex.: mae-08h). Obrigatório para action=ack.",
					},
				},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "execute",
			"description": "Execute commands in terminal, read/create/edit files, or manage kanban",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"commands": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"type":        map[string]any{"type": "string"},
								"command":     map[string]any{"type": "string"},
								"path":        map[string]any{"type": "string"},
								"content":     map[string]any{"type": "string"},
								"old":         map[string]any{"type": "string"},
								"new":         map[string]any{"type": "string"},
								"task":        map[string]any{"type": "string"},
								"status":      map[string]any{"type": "string"},
							},
							"required": []string{"type"},
						},
					},
				},
				"required": []string{"commands"},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "browser_list_elements",
			"description": "List all interactive elements (buttons, links, inputs) on the page with their CSS selectors. Call this FIRST after navigating to a page to discover what elements are available to click/type on.",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "browser_navigate",
			"description": "Navigate to a URL in the browser. Example: {\"url\":\"https://example.com\",\"wait_selector\":\"\"}",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"url":           map[string]any{"type": "string", "description": "The URL to navigate to"},
					"wait_selector": map[string]any{"type": "string", "description": "CSS selector to wait for before returning (optional)"},
				},
				"required": []string{"url"},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "browser_click",
			"description": "Click an element in the browser page. Example: {\"selector\":\"button#submit\"}",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"selector": map[string]any{"type": "string", "description": "CSS selector of element to click"},
				},
				"required": []string{"selector"},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "browser_type",
			"description": "Type text into an input field. Example: {\"selector\":\"input#search\",\"text\":\"hello\"}",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"selector":    map[string]any{"type": "string", "description": "CSS selector of input field"},
					"text":        map[string]any{"type": "string", "description": "Text to type"},
					"clear_first": map[string]any{"type": "boolean", "description": "Clear field before typing (default true)"},
				},
				"required": []string{"selector", "text"},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "browser_extract",
			"description": "Extract text or attribute from elements. If attribute is set, extracts that attribute; otherwise extracts text. Example: {\"selector\":\"h1\"} or {\"selector\":\"a\",\"attribute\":\"href\"}",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"selector":  map[string]any{"type": "string", "description": "CSS selector of elements"},
					"attribute": map[string]any{"type": "string", "description": "Attribute to extract (href, src, etc). If omitted, extracts text content"},
				},
				"required": []string{"selector"},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "browser_html",
			"description": "Get HTML content of the page or a specific element. Example: {\"selector\":\"\"} or {\"selector\":\"div.main\"}",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"selector": map[string]any{"type": "string", "description": "CSS selector. If empty, returns full page HTML"},
					"outer":    map[string]any{"type": "boolean", "description": "If true, returns outerHTML (default true)"},
				},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "browser_evaluate",
			"description": "Execute JavaScript in the browser page. Example: {\"expression\":\"document.title\"}",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"expression": map[string]any{"type": "string", "description": "JavaScript code to execute"},
				},
				"required": []string{"expression"},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "browser_screenshot",
			"description": "Take a screenshot. Returns base64. Example: {\"full_page\":true}",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"selector":  map[string]any{"type": "string", "description": "CSS selector of element to screenshot. If empty, captures viewport"},
					"full_page": map[string]any{"type": "boolean", "description": "Capture full page (default false)"},
					"path":      map[string]any{"type": "string", "description": "Save to file path instead of returning base64 (optional)"},
				},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "browser_select",
			"description": "Select an option from a <select> element. Example: {\"selector\":\"select#country\",\"value\":\"BR\"}",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"selector": map[string]any{"type": "string", "description": "CSS selector of select element"},
					"value":    map[string]any{"type": "string", "description": "Value of option to select"},
					"label":    map[string]any{"type": "string", "description": "Visible label of option to select"},
				},
				"required": []string{"selector"},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "browser_wait",
			"description": "Wait for an element to appear or disappear. Example: {\"selector\":\".result\",\"hidden\":false}",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"selector": map[string]any{"type": "string", "description": "CSS selector to wait for"},
					"hidden":   map[string]any{"type": "boolean", "description": "Wait for element to disappear (default false)"},
				},
				"required": []string{"selector"},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "browser_new_tab",
			"description": "Open a new browser tab. Example: {\"url\":\"https://example.com\"}",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"url": map[string]any{"type": "string", "description": "URL to open in the new tab (optional)"},
				},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "browser_cookies",
			"description": "List or clear browser cookies. Example: {\"action\":\"list\"} or {\"action\":\"clear\"}",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action": map[string]any{"type": "string", "description": "\"list\" to read cookies or \"clear\" to delete them"},
				},
				"required": []string{"action"},
			},
		},
	},
	{
		"type": "function",
		"function": map[string]any{
			"name":        "browser_scroll",
			"description": "Scroll the page to an element or by pixels. Example: {\"selector\":\"#footer\"} or {\"x\":0,\"y\":500}",
			"parameters": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"selector": map[string]any{"type": "string", "description": "CSS selector to scroll into view"},
					"x":        map[string]any{"type": "integer", "description": "Horizontal pixels to scroll"},
					"y":        map[string]any{"type": "integer", "description": "Vertical pixels to scroll"},
				},
			},
		},
	},
}

func (a *Agent) Terminal() error {
	if a.cfg.Session {
		defer a.saveSession()
	}

	pwd, _ := os.Getwd()
	usr := currentUser()
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/bash"
	}

	systemPrompt := buildSystemPrompt(pwd, usr.Username, shell, "", "", "")

	fmt.Println("\033[36mEVA Terminal Mode\033[0m")
	fmt.Println("Type \033[33m/exit\033[0m or \033[33mCtrl+D\033[0m to quit")
	fmt.Println()

	stdinReader := bufio.NewReader(os.Stdin)

	for {
		fmt.Print("\033[32meva>\033[0m ")
		input, _ := stdinReader.ReadString('\n')
		input = strings.ReplaceAll(input, "\r", "")
		input = strings.TrimSpace(input)
		if input == "" {
			continue
		}
		if input == "/exit" || input == "/quit" {
			fmt.Println("\033[33mGoodbye!\033[0m")
			break
		}

		a.messages = append(a.messages, Message{Role: "user", Content: input})
		
		goalMode := false
		task := input
		if strings.HasPrefix(input, "/goal ") {
			goalMode = true
			task = strings.TrimPrefix(input, "/goal ")
			// Update the last message content to just the goal description
			a.messages[len(a.messages)-1].Content = task
		}

		if err := a.runAgentLoop(systemPrompt, true, goalMode); err != nil {
			fmt.Printf("\033[31mError: %v\033[0m\n", err)
		}
	}
	return nil
}

func (a *Agent) Interactive() error {
	if a.cfg.Session {
		defer a.saveSession()
	}

	pwd, _ := os.Getwd()
	usr := currentUser()
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/bash"
	}

	systemPrompt := buildSystemPrompt(pwd, usr.Username, shell, "", "", "")

	var prompt func(string) string

	var line *liner.State

	fmt.Println("\033[36mEVA Interactive Mode\033[0m")
	fmt.Println("Type \033[33m/exit\033[0m, \033[33mCtrl+D\033[0m or \033[33mCtrl+C\033[0m to quit")
	if liner.TerminalSupported() {
		fmt.Println("Use \033[33m↑/↓\033[0m for history")
	}
	fmt.Println()

	if liner.TerminalSupported() {
		line = liner.NewLiner()
		line.SetCtrlCAborts(true)
		os.MkdirAll(filepath.Join(os.Getenv("HOME"), ".eva"), 0755)
		historyPath := filepath.Join(os.Getenv("HOME"), ".eva", "history")
		if f, err := os.Open(historyPath); err == nil {
			line.ReadHistory(f)
			f.Close()
		}
		defer func() {
			if line != nil {
				if f, err := os.Create(historyPath); err == nil {
					line.WriteHistory(f)
					f.Close()
				}
				line.Close()
			}
		}()

		prompt = func(p string) string {
			in, _ := line.Prompt(p)
			return in
		}
	} else {
		stdinReader := bufio.NewReader(os.Stdin)
		prompt = func(p string) string {
			fmt.Print(p)
			in, _ := stdinReader.ReadString('\n')
			return in
		}
	}

	for {
		input := prompt("\033[32meva>\033[0m ")
		input = strings.ReplaceAll(input, "\r", "")
		input = strings.TrimSpace(input)
		if input == "" {
			continue
		}
		if input == "/exit" || input == "/quit" {
			fmt.Println("\033[33mGoodbye!\033[0m")
			break
		}

		a.messages = append(a.messages, Message{Role: "user", Content: input})

		goalMode := false
		task := input
		if strings.HasPrefix(input, "/goal ") {
			goalMode = true
			task = strings.TrimPrefix(input, "/goal ")
			// Update the last message content to just the goal description
			a.messages[len(a.messages)-1].Content = task
		}

		if err := a.runAgentLoop(systemPrompt, a.cfg.Yes, goalMode); err != nil {
			fmt.Printf("\033[31mError: %v\033[0m\n", err)
		}
	}

	return nil
}

func (a *Agent) runAgentLoop(systemPrompt string, autoConfirm bool, goalMode bool) error {
	if a.cfg.PlainTextOutput {
		systemPrompt += plainTextNotice
	}
	maxIterations := 20
	if goalMode {
		maxIterations = 100 // Higher limit for long-term goals
	}
	for i := 0; i < maxIterations; i++ {
		msgs := []map[string]any{{"role": "system", "content": systemPrompt}}
		msgs = append(msgs, a.messagesForRequest()...)
		reqBody := map[string]any{
			"model":       a.cfg.Model,
			"messages":    msgs,
			"tools":       tools,
			"tool_choice": "auto",
			"stream":      false, // alguns gateways (ex: omniroute) assumem streaming se omitido
		}
		logEva("REQUEST", "iter=%d goal=%v model=%s messages=%d", i+1, goalMode, a.cfg.Model, len(msgs))
		resp, err := a.sendRequest(reqBody)
		if err != nil {
			logEva("ERROR", "request failed: %v", err)
			return fmt.Errorf("request failed: %w", err)
		}
		hasMore, toolResult, err := a.handleResponse(resp, true, autoConfirm)
		if err != nil {
			logEva("ERROR", "handleResponse: %v", err)
			return err
		}
		
		if goalMode && !hasMore {
			// In goal mode, check if the assistant explicitly said the goal is reached.
			// If not, and it just gave a response without tools, we might want to prompt it to continue
			// if the goal isn't clearly met. But for now, we'll trust the agent's final answer.
			// We can add a specialized check here if needed.
		}

		if toolResult != "" {
			logEva("TOOL_RESULT", "%.200s", toolResult)
		}
		if !hasMore {
			break
		}
	}
	return nil
}

func (a *Agent) Execute(task string, goalMode bool) error {
	a.output.Reset()
	pwd := a.cfg.WorkspacePath
	if pwd == "" {
		pwd, _ = os.Getwd()
	}
	usr := currentUser()
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/bash"
	}

	// Load default memory when no workspace is active
	memory := a.cfg.WorkspaceMemory
	if memory == "" {
		home, _ := os.UserHomeDir()
		defaultDir := filepath.Join(home, ".eva", "default")
		os.MkdirAll(defaultDir, 0755)
		defaultMemPath := filepath.Join(defaultDir, "memory.md")
		if data, err := os.ReadFile(defaultMemPath); err == nil {
			memory = string(data)
		}
	}

	goal := ""
	if goalMode || strings.HasPrefix(task, "/goal ") {
		goalMode = true
		if strings.HasPrefix(task, "/goal ") {
			task = strings.TrimPrefix(task, "/goal ")
		}
		goal = task

		if a.cfg.OnlyGoalOnAiGatiator {
			gw := a.cfg.Gateway
			if gw == "" {
				gw = GatewayURL
			}
			if !strings.Contains(gw, "localhost:1313") && !strings.Contains(gw, "127.0.0.1:1313") {
				return fmt.Errorf("🚫 Comando /goal bloqueado: Para evitar custos excessivos, o modo goal só é permitido usando o gateway local AI-gatiator.")
			}
		}
	}

	systemPrompt := buildSystemPrompt(pwd, usr.Username, shell, memory, a.cfg.WorkspaceEvaDir, goal)
	if a.cfg.RemindersContext != nil {
		if rem := strings.TrimSpace(a.cfg.RemindersContext()); rem != "" {
			systemPrompt += "\n\n## Lembretes do agendador (dados atuais)\n" +
				"Você tem acesso direto aos lembretes abaixo (remédios, horários). " +
				"Quando perguntarem sobre lembretes, remédios ou próximos horários, responda com base neles; " +
				"não diga que não sabe. Para dados atualizados, use a ferramenta reminders. " +
				"Os lembretes são apenas informativos: não pergunte se o remédio já foi tomado.\n\n" + rem
		}
	}
	if a.cfg.SystemSuffix != "" {
		systemPrompt += "\n\n" + a.cfg.SystemSuffix
	}

	logEva("USER", "goal=%v task=%s", goalMode, task)
	a.messages = append(a.messages, Message{Role: "user", Content: task})
	return a.runAgentLoop(systemPrompt, a.cfg.Yes, goalMode)
}

func (a *Agent) sendRequest(reqBody map[string]any) ([]byte, error) {
	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	gatewayURL := GatewayURL
	if a.cfg.Gateway != "" {
		gatewayURL = a.cfg.Gateway
	}

	a.verbose("→ POST %s\n%s\n", gatewayURL, string(jsonData))

	httpReq, err := http.NewRequest("POST", gatewayURL, bytes.NewReader(jsonData))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if a.cfg.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+a.cfg.APIKey)
	}

	tr := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify:       a.cfg.InsecureSkipVerify,
			MinVersion:               tls.VersionTLS12,
			PreferServerCipherSuites: true,
		},
	}
	client := &http.Client{Timeout: 120 * time.Second, Transport: tr}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	a.verbose("← %d %s\n", resp.StatusCode, string(body))

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gateway returned %d: %s", resp.StatusCode, string(body))
	}

	return body, nil
}

func (a *Agent) handleResponse(data []byte, interactive, autoConfirm bool) (bool, string, error) {
	var resp map[string]any
	if err := json.Unmarshal(data, &resp); err != nil {
		return false, "", fmt.Errorf("parse error: %w", err)
	}

	choices, ok := resp["choices"].([]any)
	if !ok || len(choices) == 0 {
		return false, "", fmt.Errorf("no response")
	}

	choice := choices[0].(map[string]any)
	msg, ok := choice["message"].(map[string]any)
	if !ok {
		return false, "", fmt.Errorf("no message")
	}

	tc, hasTC := msg["tool_calls"]
	if hasTC {
		toolCalls := tc.([]any)
		if len(toolCalls) == 0 {
			return false, "", fmt.Errorf("no tool calls")
		}

		tc0 := toolCalls[0].(map[string]any)
		fn := tc0["function"].(map[string]any)
		fnName := fn["name"].(string)
		logEva("TOOL_CALL", "%s args=%.200s", fnName, fn["arguments"])

		if fnName == "get_time" {
			city := ""
			switch arg := fn["arguments"].(type) {
			case string:
				var args map[string]any
				json.Unmarshal([]byte(arg), &args)
				if c, ok := args["city"].(string); ok {
					city = c
				}
			case map[string]any:
				if c, ok := fn["arguments"].(map[string]any)["city"].(string); ok {
					city = c
				}
			}

			timezoneMap := map[string]string{
				"salvador": "America/Bahia",
				"salvador, brazil": "America/Bahia",
				"salvador, bahia": "America/Bahia",
				"sao paulo": "America/Sao_Paulo",
				"sao paulo, brazil": "America/Sao_Paulo",
				"rio de janeiro": "America/Rio_Branco",
				"new york": "America/New_York",
				"london": "Europe/London",
				"tokyo": "Asia/Tokyo",
			}

			tz := timezoneMap[strings.ToLower(city)]
			if tz == "" {
				tz = "America/Bahia"
			}

			cmd := exec.Command("bash", "-c", `TZ="`+tz+`" date "+%H:%M:%S %A, %B %d, %Y"`)
			output, err := cmd.Output()
			toolResult := ""
			if err == nil {
				toolResult = "Current time: " + strings.TrimSpace(string(output))
			} else {
				toolResult = "Error getting time: " + err.Error()
			}

			a.writeOutput("\033[36m%s\033[0m\n", toolResult)

			toolCallID := tc0["id"].(string)
			argsStr, _ := fn["arguments"].(string)
			a.messages = append(a.messages, Message{
				Role:               "assistant",
				ToolCalls:          []ToolCall{{ID: toolCallID, Type: "function", Function: ToolFunction{Name: "get_time", Arguments: argsStr}}},
				ToolCallID:         toolCallID,
				ToolCallFunction:  "get_time",
				ToolCallResult:    toolResult,
			})
			return true, toolResult, nil
		}

		if fnName == "websearch" {
			if !a.cfg.PermInternet {
				toolResult := "Internet access not allowed"
				a.writeOutput("\033[31m%s\033[0m\n", toolResult)
				if interactive {
					toolCallID := tc0["id"].(string)
					argsStr, _ := fn["arguments"].(string)
					a.messages = append(a.messages, Message{
						Role:               "assistant",
						ToolCalls:          []ToolCall{{ID: toolCallID, Type: "function", Function: ToolFunction{Name: "websearch", Arguments: argsStr}}},
						ToolCallID:         toolCallID,
						ToolCallFunction:  "websearch",
						ToolCallResult:    toolResult,
					})
				}
				return true, toolResult, nil
			}
		query := ""
		fresh := false
		switch a := fn["arguments"].(type) {
		case string:
			var args struct {
				Query string `json:"query"`
				Fresh bool   `json:"fresh"`
			}
			json.Unmarshal([]byte(a), &args)
			query = args.Query
			fresh = args.Fresh
		case map[string]any:
			if q, ok := fn["arguments"].(map[string]any)["query"].(string); ok {
				query = q
			}
			if f, ok := fn["arguments"].(map[string]any)["fresh"].(bool); ok {
				fresh = f
			}
		}
		results, err := a.doWebSearch(query, fresh)
			toolResult := ""
			if err != nil {
				if strings.Contains(err.Error(), "not set") || strings.Contains(err.Error(), "FIRECRAWL") {
					a.writeOutput("\033[33m⚠ Web search unavailable. Set FIRECRAWL_API_KEY for web search.\033[0m\n")
				}
				toolResult = fmt.Sprintf("Error: %v", err)
				a.writeOutput("\033[31mSearch error: %v\033[0m\n", err)
			} else {
				toolResult = results
				a.writeOutput("\033[36m%s\033[0m\n", results)
			}
			toolCallID := tc0["id"].(string)
			argsStr, _ := fn["arguments"].(string)
			a.messages = append(a.messages, Message{
				Role:               "assistant",
				ToolCalls:          []ToolCall{{ID: toolCallID, Type: "function", Function: ToolFunction{Name: "websearch", Arguments: argsStr}}},
				ToolCallID:         toolCallID,
				ToolCallFunction:  "websearch",
				ToolCallResult:    toolResult,
			})
			return true, toolResult, nil
		}
		if fnName == "webfetch" {
			url := ""
			switch arg := fn["arguments"].(type) {
			case string:
				var args map[string]any
				json.Unmarshal([]byte(arg), &args)
				if u, ok := args["url"].(string); ok {
					url = u
				}
			case map[string]any:
				if u, ok := fn["arguments"].(map[string]any)["url"].(string); ok {
					url = u
				}
			}
			content, err := a.doWebFetch(url)
			toolResult := ""
			if err != nil {
				toolResult = fmt.Sprintf("Error: %v", err)
				a.writeOutput("\033[31mFetch error: %v\033[0m\n", err)
			} else {
				toolResult = content
				a.writeOutput("\033[36m%s\033[0m\n", content)
			}
			toolCallID := tc0["id"].(string)
			argsStr, _ := fn["arguments"].(string)
			a.messages = append(a.messages, Message{
				Role:               "assistant",
				ToolCalls:          []ToolCall{{ID: toolCallID, Type: "function", Function: ToolFunction{Name: "webfetch", Arguments: argsStr}}},
				ToolCallID:         toolCallID,
				ToolCallFunction:  "webfetch",
				ToolCallResult:    toolResult,
			})
			return true, toolResult, nil
		}

		if fnName == "send_telegram" {
			msg := ""
			switch arg := fn["arguments"].(type) {
			case string:
				var args map[string]any
				json.Unmarshal([]byte(arg), &args)
				if m, ok := args["message"].(string); ok {
					msg = m
				}
			case map[string]any:
				if m, ok := fn["arguments"].(map[string]any)["message"].(string); ok {
					msg = m
				}
			}
			toolResult := ""
			if a.cfg.OnTelegramMsg != nil {
				if err := a.cfg.OnTelegramMsg(msg); err != nil {
					toolResult = fmt.Sprintf("Error sending Telegram: %v", err)
					a.writeOutput("\033[31m%s\033[0m\n", toolResult)
				} else {
					toolResult = "Message sent successfully via Telegram bot"
					a.writeOutput("\033[36m%s\033[0m\n", toolResult)
				}
			} else {
				toolResult = "Telegram bot not configured. Configure it in the web interface Settings > Telegram Bot."
				a.writeOutput("\033[33m%s\033[0m\n", toolResult)
			}
			toolCallID := tc0["id"].(string)
			argsStr, _ := fn["arguments"].(string)
			a.messages = append(a.messages, Message{
				Role:               "assistant",
				ToolCalls:          []ToolCall{{ID: toolCallID, Type: "function", Function: ToolFunction{Name: "send_telegram", Arguments: argsStr}}},
				ToolCallID:         toolCallID,
				ToolCallFunction:  "send_telegram",
				ToolCallResult:    toolResult,
			})
			return true, toolResult, nil
		}

		if fnName == "reminders" {
			var args map[string]any
			switch arg := fn["arguments"].(type) {
			case string:
				json.Unmarshal([]byte(arg), &args)
			case map[string]any:
				args = arg
			}
			if args == nil {
				args = map[string]any{}
			}
			toolResult := ""
			if a.cfg.RemindersTool == nil {
				toolResult = "Reminder access is not configured on this runtime."
			} else if res, err := a.cfg.RemindersTool(args); err != nil {
				toolResult = fmt.Sprintf("Error: %v", err)
			} else {
				toolResult = res
			}
			a.writeOutput("\033[36m%s\033[0m\n", toolResult)
			toolCallID := tc0["id"].(string)
			argsStr, _ := fn["arguments"].(string)
			a.messages = append(a.messages, Message{
				Role:               "assistant",
				ToolCalls:          []ToolCall{{ID: toolCallID, Type: "function", Function: ToolFunction{Name: "reminders", Arguments: argsStr}}},
				ToolCallID:         toolCallID,
				ToolCallFunction:  "reminders",
				ToolCallResult:    toolResult,
			})
			return true, toolResult, nil
		}

		if strings.HasPrefix(fnName, "browser_") {
			toolResult := a.handleBrowserCall(fnName, fn, tc0, interactive)
			return true, toolResult, nil
		}

		var commands []Command
		args := make(map[string]any)
		
		switch a := fn["arguments"].(type) {
		case string:
			json.Unmarshal([]byte(a), &args)
		case map[string]any:
			args = a
		}
		
		if cmds, ok := args["commands"]; ok {
			for _, c := range cmds.([]any) {
				m, ok := c.(map[string]any)
				if !ok {
					continue
				}
				cmd := Command{}
				if v, ok := m["type"].(string); ok {
					cmd.Type = v
				}
				if v, ok := m["command"].(string); ok {
					cmd.Command = v
				}
				if v, ok := m["path"].(string); ok {
					cmd.Path = v
				}
				if v, ok := m["content"].(string); ok {
					cmd.Content = v
				}
				if v, ok := m["old"].(string); ok {
					cmd.Old = v
				}
				if v, ok := m["new"].(string); ok {
					cmd.New = v
				}
				if v, ok := m["task"].(string); ok {
					cmd.Task = v
				}
				if v, ok := m["status"].(string); ok {
					cmd.Status = v
				}
				commands = append(commands, cmd)
			}
		} else if fnName != "execute" {
			// Model called a file/bash command directly (e.g. read_file, edit_file)
			cmd := Command{Type: fnName}
			if v, ok := args["path"].(string); ok {
				cmd.Path = v
			}
			if v, ok := args["content"].(string); ok {
				cmd.Content = v
			}
			if v, ok := args["old"].(string); ok {
				cmd.Old = v
			}
			if v, ok := args["new"].(string); ok {
				cmd.New = v
			}
			if v, ok := args["command"].(string); ok {
				cmd.Command = v
			}
			if v, ok := args["task"].(string); ok {
				cmd.Task = v
			}
			if v, ok := args["status"].(string); ok {
				cmd.Status = v
			}
			commands = append(commands, cmd)
		}

		var toolResult string
		for _, cmd := range commands {
			result, err := a.executeCommand(cmd, autoConfirm)
			if err != nil {
				toolResult += fmt.Sprintf("%s error: %v\n", cmd.Type, err)
			} else {
				toolResult += result + "\n"
			}
		}

		if interactive {
			toolCall := ToolCall{ID: tc0["id"].(string), Type: "function", Function: ToolFunction{Name: fn["name"].(string)}}
			if argsStr, ok := fn["arguments"].(string); ok {
				toolCall.Function.Arguments = argsStr
			}
			a.messages = append(a.messages, Message{
				Role:           "assistant",
				ToolCalls:      []ToolCall{toolCall},
				ToolCallID:     toolCall.ID,
				ToolCallResult: toolResult,
			})
		}
		return true, toolResult, nil
	}

	if content, ok := msg["content"].(string); ok && content != "" {
		logEva("RESPONSE", "%.300s", content)
		a.writeOutput("\033[36m%s\033[0m\n", content)
		if interactive {
			a.messages = append(a.messages, Message{Role: "assistant", Content: content})
		}
	}

	return false, "", nil
}

func (a *Agent) handleBrowserCall(fnName string, fn map[string]any, tc0 map[string]any, interactive bool) string {
	if !a.cfg.PermInternet {
		toolResult := "Internet access not allowed"
		a.writeOutput("\033[31m%s\033[0m\n", toolResult)
		return toolResult
	}

	if a.browser == nil {
		a.browser = &BrowserManager{}
	}
	ctx := context.Background()
	if err := a.browser.ensureBrowser(ctx); err != nil {
		toolResult := fmt.Sprintf("Browser error: %v", err)
		a.writeOutput("\033[31m%s\033[0m\n", toolResult)
		return toolResult
	}

	args := getBrowserArgs(fn)
	var toolResult string
	var err error

	switch fnName {
	case "browser_list_elements":
		toolResult, err = a.browser.ListInteractiveElements()

	case "browser_navigate":
		url, _ := args["url"].(string)
		waitSel, _ := args["wait_selector"].(string)
		if url == "" {
			toolResult = "Error: url is required"
			break
		}
		toolResult, err = a.browser.Navigate(url, waitSel, 30*time.Second)

	case "browser_click":
		sel, _ := args["selector"].(string)
		if sel == "" {
			toolResult = "Error: selector is required"
			break
		}
		err = a.browser.Click(sel, 0)

	case "browser_type":
		sel, _ := args["selector"].(string)
		text, _ := args["text"].(string)
		clearFirst := true
		if v, ok := args["clear_first"]; ok {
			clearFirst, _ = v.(bool)
		}
		if sel == "" || text == "" {
			toolResult = "Error: selector and text are required"
			break
		}
		err = a.browser.Type(sel, text, clearFirst)

	case "browser_extract":
		sel, _ := args["selector"].(string)
		attr, _ := args["attribute"].(string)
		if sel == "" {
			toolResult = "Error: selector is required"
			break
		}
		if attr != "" {
			toolResult, err = a.browser.ExtractAttr(sel, attr)
		} else {
			toolResult, err = a.browser.ExtractText(sel)
		}

	case "browser_html":
		sel, _ := args["selector"].(string)
		outer := true
		if v, ok := args["outer"]; ok {
			outer, _ = v.(bool)
		}
		toolResult, err = a.browser.GetHTML(sel, outer)

	case "browser_evaluate":
		expr, _ := args["expression"].(string)
		if expr == "" {
			toolResult = "Error: expression is required"
			break
		}
		toolResult, err = a.browser.Evaluate(expr)

	case "browser_screenshot":
		sel, _ := args["selector"].(string)
		fullPage := false
		if v, ok := args["full_page"]; ok {
			fullPage, _ = v.(bool)
		}
		path, _ := args["path"].(string)
		if path != "" {
			toolResult, err = a.browser.ScreenshotToFile(sel, fullPage, path)
		} else {
			toolResult, err = a.browser.Screenshot(sel, fullPage)
			if err == nil {
				toolResult = "data:image/png;base64," + toolResult
			}
		}

	case "browser_select":
		sel, _ := args["selector"].(string)
		value, _ := args["value"].(string)
		label, _ := args["label"].(string)
		if sel == "" {
			toolResult = "Error: selector is required"
			break
		}
		err = a.browser.SelectOption(sel, value, label)

	case "browser_wait":
		sel, _ := args["selector"].(string)
		hidden := false
		if v, ok := args["hidden"]; ok {
			hidden, _ = v.(bool)
		}
		if sel == "" {
			toolResult = "Error: selector is required"
			break
		}
		if hidden {
			err = a.browser.WaitHidden(sel)
		} else {
			err = a.browser.WaitVisible(sel)
		}

	case "browser_new_tab":
		url, _ := args["url"].(string)
		toolResult, err = a.browser.NewTab(url)

	case "browser_cookies":
		action, _ := args["action"].(string)
		switch action {
		case "list":
			toolResult, err = a.browser.ListCookies()
		case "clear":
			err = a.browser.ClearCookies()
			if err == nil {
				toolResult = "Cookies cleared"
			}
		default:
			toolResult = fmt.Sprintf("Error: unknown action %q", action)
		}

	case "browser_scroll":
		sel, _ := args["selector"].(string)
		if sel != "" {
			err = a.browser.ScrollIntoView(sel)
		} else {
			x := 0
			y := 0
			if v, ok := args["x"]; ok {
				if vv, ok := v.(float64); ok {
					x = int(vv)
				}
			}
			if v, ok := args["y"]; ok {
				if vv, ok := v.(float64); ok {
					y = int(vv)
				}
			}
			if x == 0 && y == 0 {
				toolResult = "Error: provide selector or (x,y) coordinates"
				break
			}
			err = a.browser.ScrollBy(x, y)
		}

	default:
		toolResult = fmt.Sprintf("Error: unknown browser tool %q", fnName)
	}

	if err != nil {
		toolResult = fmt.Sprintf("Error: %v", err)
	}

	if toolResult != "" {
		a.writeOutput("\033[36m%s\033[0m\n", toolResult)
	} else {
		a.writeOutput("\033[32m%s: OK\033[0m\n", fnName)
		if toolResult == "" {
			toolResult = fmt.Sprintf("%s executed successfully", fnName)
		}
	}

	if interactive {
		toolCallID := tc0["id"].(string)
		argsStr, _ := fn["arguments"].(string)
		a.messages = append(a.messages, Message{
			Role:              "assistant",
			ToolCalls:         []ToolCall{{ID: toolCallID, Type: "function", Function: ToolFunction{Name: fnName, Arguments: argsStr}}},
			ToolCallID:        toolCallID,
			ToolCallFunction: fnName,
			ToolCallResult:    toolResult,
		})
	}

	return toolResult
}

type Command struct {
	Type    string `json:"type"`
	Command string `json:"command,omitempty"`
	Path    string `json:"path,omitempty"`
	Content string `json:"content,omitempty"`
	Old     string `json:"old,omitempty"`
	New     string `json:"new,omitempty"`
	Task    string `json:"task,omitempty"`
	Status string `json:"status,omitempty"`
	Result string `json:"-"`
}

func (a *Agent) executeCommand(cmd Command, autoConfirm bool) (string, error) {
	switch cmd.Type {
	case "bash", "command":
		if !a.cfg.PermExec {
			return "", fmt.Errorf("shell execution not allowed")
		}
		if strings.Contains(cmd.Command, "sudo") || strings.HasPrefix(strings.TrimSpace(cmd.Command), "sudo ") {
			if !a.cfg.PermRoot {
				rootCmds := []string{"rm -rf", "mkfs", "dd if=", ":(){:|:&}:", "chmod -R 000", "chown -R", "shutdown", "reboot", "init 6", "telinit 6"}
				for _, dc := range rootCmds {
					if strings.Contains(cmd.Command, dc) {
						return "", fmt.Errorf("root/sudo execution not allowed")
					}
				}
			}
		}
		if err := CheckCommand(cmd.Command); err != nil {
			if a.cfg.OnBlockedCmd != nil {
				a.cfg.OnBlockedCmd(cmd.Command, err.Error())
			}
			return "", err
		}
		if !autoConfirm {
			if !a.cfg.Interactive {
				return "", fmt.Errorf("enable auto-confirm or run in terminal mode")
			}
			a.writeOutput("\033[33mExecute '%s'? [y/N]\033[0m ", cmd.Command)
			reader := bufio.NewReader(os.Stdin)
			resp, _ := reader.ReadString('\n')
			resp = strings.NewReplacer("\r\n", "", "\r", "", "\n", "").Replace(resp)
			resp = strings.TrimSpace(strings.ToLower(resp))
			if resp != "y" && resp != "yes" {
				a.writeOutput("\033[31mCancelled\033[0m\n")
				return "", nil
			}
		}
		out, err := a.execBash(cmd.Command)
		return out, err
	case "read_file":
		if !a.cfg.PermRead {
			return "", fmt.Errorf("file read not allowed")
		}
		absPath, err := filepath.Abs(cmd.Path)
		if err != nil {
			return "", err
		}
		data, err := os.ReadFile(absPath)
		if err != nil {
			return "", err
		}
		const maxFileRead = 6000
		content := string(data)
		suffix := ""
		if len(content) > maxFileRead {
			suffix = fmt.Sprintf("\n[... truncated: showing %d of %d chars. To edit, use edit_file with a small exact snippet as 'old', not the whole file ...]", maxFileRead, len(content))
			content = content[:maxFileRead]
		}
		a.writeOutput("\033[36m```\n# %s\n%s%s\n```\033[0m\n", absPath, content, suffix)
		return fmt.Sprintf("File: %s\n%s%s", absPath, content, suffix), nil
	case "create_file":
		if !a.cfg.PermWrite {
			return "", fmt.Errorf("file write not allowed")
		}
		if err := CheckFilePath(cmd.Path); err != nil {
			return "", err
		}
		err := a.createFile(cmd.Path, cmd.Content)
		return "File created: " + cmd.Path, err
	case "edit_file":
		if !a.cfg.PermWrite {
			return "", fmt.Errorf("file write not allowed")
		}
		if err := CheckFilePath(cmd.Path); err != nil {
			return "", err
		}
		err := a.editFile(cmd.Path, cmd.Old, cmd.New)
		return "File edited: " + cmd.Path, err
	case "delete_file":
		if !a.cfg.PermDelete {
			return "", fmt.Errorf("file delete not allowed")
		}
		if err := CheckFilePath(cmd.Path); err != nil {
			return "", err
		}
		err := a.deleteFile(cmd.Path)
		return "File deleted: " + cmd.Path, err
	case "update_kanban":
		if !a.cfg.PermWrite {
			return "", fmt.Errorf("kanban write not allowed")
		}
		err := a.updateKanban(cmd.Task, cmd.Status)
		return "Kanban updated", err
	default:
		return "", fmt.Errorf("unknown command type: %s", cmd.Type)
	}
}

func (a *Agent) execBash(cmd string) (string, error) {
	a.writeOutput("\033[33m```bash\n$ %s\033[0m\n", cmd)
	execCmd := exec.Command("bash", "-c", cmd)
	out, err := execCmd.CombinedOutput()
	output := strings.TrimRight(string(out), "\n")
	if output != "" {
		a.writeOutput("%s\n", output)
	}
	a.writeOutput("```\n")
	return output, err
}

func (a *Agent) readFile(path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		return err
	}
	a.writeOutput("\033[36m--- %s ---\n%s\033[0m\n", absPath, string(data))
	return nil
}

func (a *Agent) createFile(path, content string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	dir := filepath.Dir(absPath)
	os.MkdirAll(dir, 0755)
	if err := os.WriteFile(absPath, []byte(content), 0644); err != nil {
		return err
	}
	a.writeOutput("\033[32mCreated: %s\033[0m\n", absPath)
	return nil
}

func (a *Agent) editFile(path, oldStr, newStr string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(absPath)
	if err != nil {
		return err
	}
	original := string(data)
	if !strings.Contains(original, oldStr) {
		return fmt.Errorf("edit_file: oldStr not found in %s", absPath)
	}
	content := strings.Replace(original, oldStr, newStr, 1)
	if err := os.WriteFile(absPath, []byte(content), 0644); err != nil {
		return err
	}
	a.writeOutput("\033[32mEdited: %s\033[0m\n", absPath)
	return nil
}

func (a *Agent) deleteFile(path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return err
	}
	if info.IsDir() {
		err = os.RemoveAll(absPath)
	} else {
		err = os.Remove(absPath)
	}
	if err != nil {
		return err
	}
	a.writeOutput("\033[32mDeleted: %s\033[0m\n", absPath)
	return nil
}

func (a *Agent) updateKanban(task, status string) error {
	kanbanPath := "kanban.md"
	if a.cfg.WorkspaceEvaDir != "" {
		kanbanPath = filepath.Join(a.cfg.WorkspaceEvaDir, "kanban.md")
	}

	data, err := os.ReadFile(kanbanPath)
	if err != nil {
		content := fmt.Sprintf("# Kanban\n\n## To Do\n- [ ] %s\n\n## In Progress\n\n## Done\n", task)
		err := os.WriteFile(kanbanPath, []byte(content), 0644)
		if err == nil {
			a.writeOutput("\033[32mKanban created and task added\033[0m\n")
		}
		return err
	}

	lines := strings.Split(string(data), "\n")
	var newLines []string
	taskFound := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.Contains(trimmed, task) {
			taskFound = true
			checked := " "
			if status == "done" {
				checked = "x"
			}
			newLines = append(newLines, fmt.Sprintf("- [%s] %s", checked, task))
			continue
		}
		newLines = append(newLines, line)
	}

	if !taskFound {
		section := "## To Do"
		if status == "in_progress" {
			section = "## In Progress"
		} else if status == "done" {
			section = "## Done"
		}

		for i, line := range newLines {
			if strings.HasPrefix(strings.TrimSpace(line), section) {
				checked := " "
				if status == "done" {
					checked = "x"
				}
				for j := i + 1; j < len(newLines); j++ {
					if strings.HasPrefix(strings.TrimSpace(newLines[j]), "## ") {
						newLines = append(newLines[:j], append([]string{fmt.Sprintf("- [%s] %s", checked, task)}, newLines[j:]...)...)
						break
					}
				}
				break
			}
		}
	}

	err = os.WriteFile(kanbanPath, []byte(strings.Join(newLines, "\n")), 0644)
	if err == nil {
		a.writeOutput("\033[32mKanban updated\033[0m\n")
	}
	return err
}

func (a *Agent) doWebSearch(query string, fresh bool) (string, error) {
	apiKey := a.cfg.FirecrawlKey
	if apiKey == "" {
		apiKey = os.Getenv("FIRECRAWL_API_KEY")
	}

	// Try Firecrawl first if key is configured (regardless of fresh flag)
	if apiKey != "" {
		if output, err := a.firecrawlSearch(apiKey, query, fresh); err == nil && output != "" {
			return output, nil
		}
	}

	// Fallback: DuckDuckGo HTML search (no API key or browser needed)
	return ddgSearch(query)
}

func (a *Agent) firecrawlSearch(apiKey, query string, fresh bool) (string, error) {
	// Try v1 API first
	searchURL := "https://api.firecrawl.dev/v1/search"
	payload := map[string]any{
		"query": query,
		"limit": 5,
	}
	if fresh {
		payload["fresh"] = true
	}
	jsonData, _ := json.Marshal(payload)

	tr := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify:       a.cfg.InsecureSkipVerify,
			MinVersion:               tls.VersionTLS12,
			PreferServerCipherSuites: true,
		},
	}
	client := &http.Client{Timeout: 30 * time.Second, Transport: tr}

	httpReq, err := http.NewRequest("POST", searchURL, bytes.NewReader(jsonData))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := client.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode == http.StatusOK {
		if out := parseFirecrawlV1(body); out != "" {
			return out, nil
		}
		// Fallback to v2 format if v1 parsing gave nothing
		if out := parseFirecrawlV2(body); out != "" {
			return out, nil
		}
	}

	// Try legacy v2 endpoint as last resort
	searchURL = "https://api.firecrawl.dev/v2/search"
	jsonData, _ = json.Marshal(payload)
	httpReq2, err := http.NewRequest("POST", searchURL, bytes.NewReader(jsonData))
	if err != nil {
		return "", err
	}
	httpReq2.Header.Set("Content-Type", "application/json")
	httpReq2.Header.Set("Authorization", "Bearer "+apiKey)

	resp2, err := client.Do(httpReq2)
	if err != nil {
		return "", err
	}
	defer resp2.Body.Close()
	body2, _ := io.ReadAll(resp2.Body)

	if resp2.StatusCode == http.StatusOK {
		if out := parseFirecrawlV1(body2); out != "" {
			return out, nil
		}
		if out := parseFirecrawlV2(body2); out != "" {
			return out, nil
		}
	}

	return "", fmt.Errorf("no results from Firecrawl")
}

func parseFirecrawlV1(body []byte) string {
	// v1 format: {"success":true,"data":[{"title":"...","url":"...","description":"..."}]}
	var result map[string]any
	if json.Unmarshal(body, &result) != nil {
		return ""
	}
	data, ok := result["data"].([]any)
	if !ok {
		return ""
	}
	var output string
	for i, item := range data {
		if i >= 5 {
			break
		}
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		title, _ := m["title"].(string)
		url, _ := m["url"].(string)
		desc, _ := m["description"].(string)
		if title == "" && url == "" {
			continue
		}
		output += fmt.Sprintf("%d. %s\n   %s\n", i+1, cleanText(title), url)
		if desc != "" {
			output += fmt.Sprintf("   %s\n", cleanText(desc))
		}
		output += "\n"
	}
	return output
}

func parseFirecrawlV2(body []byte) string {
	// Legacy v2 format: {"data":{"web":[{"title":"...","url":"...","description":"..."}]}}
	var result map[string]any
	if json.Unmarshal(body, &result) != nil {
		return ""
	}
	webData, ok := result["data"].(map[string]any)
	if !ok {
		return ""
	}
	data, ok := webData["web"].([]any)
	if !ok {
		return ""
	}
	var output string
	for i, item := range data {
		if i >= 5 {
			break
		}
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		title, _ := m["title"].(string)
		url, _ := m["url"].(string)
		desc, _ := m["description"].(string)
		if title == "" && url == "" {
			continue
		}
		output += fmt.Sprintf("%d. %s\n   %s\n", i+1, cleanText(title), url)
		if desc != "" {
			output += fmt.Sprintf("   %s\n", cleanText(desc))
		}
		output += "\n"
	}
	return output
}

// ddgSearch performs a search via DuckDuckGo's HTML endpoint.
// It returns clean results without needing any API key or browser.
func ddgSearch(query string) (string, error) {
	searchURL := "https://html.duckduckgo.com/html/?q=" + url.QueryEscape(query)

	req, err := http.NewRequest("GET", searchURL, nil)
	if err != nil {
		return "", fmt.Errorf("ddg request creation failed: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("ddg request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	// DuckDuckGo HTML results:
	// <a class="result__a" href="...">Title</a>
	// <a class="result__snippet" href="...">Description</a>
	resultRe := regexp.MustCompile(`(?is)<a[^>]*class="result__a"[^>]*href="(.*?)"[^>]*>(.*?)</a>`)
	snippetRe := regexp.MustCompile(`(?is)<a[^>]*class="result__snippet"[^>]*>(.*?)</a>`)

	urlMatches := resultRe.FindAllStringSubmatch(string(body), -1)
	snippetMatches := snippetRe.FindAllStringSubmatch(string(body), -1)

	var sb strings.Builder
	seen := make(map[string]bool)
	maxResults := 5
	if len(snippetMatches) < maxResults {
		maxResults = len(snippetMatches)
	}
	if len(urlMatches) < maxResults {
		maxResults = len(urlMatches)
	}

	for i := 0; i < maxResults; i++ {
		if len(urlMatches[i]) < 3 {
			continue
		}
		rawURL := unpackDDGURL(urlMatches[i][1])
		title := cleanText(urlMatches[i][2])
		if title == "" || seen[rawURL] {
			continue
		}
		seen[rawURL] = true

		desc := ""
		if i < len(snippetMatches) && len(snippetMatches[i]) > 1 {
			desc = cleanText(snippetMatches[i][1])
		}

		sb.WriteString(fmt.Sprintf("%d. %s\n   %s\n", i+1, title, rawURL))
		if desc != "" {
			sb.WriteString(fmt.Sprintf("   %s\n", desc))
		}
		sb.WriteString("\n")
	}

	if sb.Len() == 0 {
		return bingHTTPSearch(query)
	}

	return sb.String(), nil
}

// unpackDDGURL extracts the real URL from DuckDuckGo redirect links.
// DDG uses: //duckduckgo.com/l/?uddg=<url-encoded-url>&rut=...
func unpackDDGURL(rawURL string) string {
	if !strings.Contains(rawURL, "duckduckgo.com/l/") {
		return rawURL
	}
	// Handle protocol-relative URLs
	if strings.HasPrefix(rawURL, "//") {
		rawURL = "https:" + rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	encoded := u.Query().Get("uddg")
	if encoded == "" {
		return rawURL
	}
	if decoded, err := url.QueryUnescape(encoded); err == nil {
		return decoded
	}
	return rawURL
}

// bingHTTPSearch performs a search via Bing's standard web results (no JS needed for the basic page).
func bingHTTPSearch(query string) (string, error) {
	searchURL := "https://www.bing.com/search?q=" + url.QueryEscape(query) + "&count=10"

	req, err := http.NewRequest("GET", searchURL, nil)
	if err != nil {
		return "", fmt.Errorf("bing request creation failed: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("bing request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	html := string(body)

	// Bing organic results via HTML (works without JS)
	re := regexp.MustCompile(`(?is)<li[^>]*class="b_algo"[^>]*>.*?<h2[^>]*>.*?<a[^>]*href="(https?://[^"]+)"[^>]*>(.*?)</a>`)
	matches := re.FindAllStringSubmatch(html, -1)

	var sb strings.Builder
	seen := make(map[string]bool)
	for i, m := range matches {
		if i >= 5 {
			break
		}
		if len(m) < 3 {
			continue
		}
		rawURL := m[1]
		title := cleanText(m[2])
		finalURL := unpackBingURL(rawURL)
		if title == "" || seen[finalURL] {
			continue
		}
		seen[finalURL] = true
		sb.WriteString(fmt.Sprintf("%d. %s\n   %s\n\n", i+1, title, finalURL))
	}

	if sb.Len() == 0 {
		return "", fmt.Errorf("no search results found from any provider. Configure a Firecrawl API key in the web interface for better results")
	}

	return sb.String(), nil
}

// unpackBingURL extracts the real URL from Bing tracking links like:
// https://www.bing.com/ck/a?...&u=a1aHR0cHM6Ly9nMS5nbG9iby5jb20v&ntb=1
func unpackBingURL(rawURL string) string {
	if !strings.Contains(rawURL, "bing.com/ck/a") {
		return rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	encoded := u.Query().Get("u")
	if encoded == "" {
		return rawURL
	}
	// Try base64 decode (standard and URL-safe variants)
	for _, variant := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
		if decoded, err := variant.DecodeString(encoded); err == nil {
			return string(decoded)
		}
	}
	// Try URL decode as last resort
	if decoded, err := url.QueryUnescape(encoded); err == nil && decoded != encoded {
		return decoded
	}
	return rawURL
}

func cleanText(s string) string {
	// Remove tags HTML
	s = regexp.MustCompile(`<[^>]+>`).ReplaceAllString(s, "")
	// Decodifica entidades comuns
	s = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&quot;", "\"", "&#39;", "'").Replace(s)
	// Remove espaços extras e quebras de linha
	s = regexp.MustCompile(`\s+`).ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func (a *Agent) doWebFetch(fetchURL string) (string, error) {
	if !a.cfg.PermInternet {
		return "", fmt.Errorf("internet access not allowed")
	}

	tr := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify:       a.cfg.InsecureSkipVerify,
			MinVersion:               tls.VersionTLS12,
			PreferServerCipherSuites: true,
		},
	}
	client := &http.Client{Timeout: 30 * time.Second, Transport: tr}
	req, err := http.NewRequest("GET", fetchURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.5")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		// Try browser fallback if HTTP fetch gets blocked
		browserPath := findBrowserPath()
		if _, statErr := os.Stat(browserPath); statErr == nil {
			result := a.fetchWithBrowser(fetchURL)
			if !strings.HasPrefix(result, "Error:") && !strings.HasPrefix(result, "Time not found") {
				return result, nil
			}
		}
		return "", fmt.Errorf("fetch failed: %d (browser fallback also failed)", resp.StatusCode)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch failed: %d", resp.StatusCode)
	}

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 50000))
	content := cleanText(string(body))

	if len(content) > 3000 {
		content = content[:3000] + "..."
	}

	return content, nil
}

func (a *Agent) fetchWithBrowser(fetchURL string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	browserPath := findBrowserPath()

	var browserOpts []chromedp.ExecAllocatorOption
	browserOpts = append(browserOpts,
		chromedp.ExecPath(browserPath),
		chromedp.Headless,
		chromedp.NoSandbox,
		chromedp.DisableGPU,
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-web-security", true),
	)

	allocCtx, _ := chromedp.NewExecAllocator(ctx, browserOpts...)
	ctx, cancel = chromedp.NewContext(allocCtx)
	defer cancel()

	var htmlContent string
	var timeText string

	err := chromedp.Run(ctx,
		chromedp.Navigate(fetchURL),
		chromedp.Sleep(2*time.Second),
		chromedp.OuterHTML(`html`, &htmlContent, chromedp.ByQuery),
		chromedp.Text(`#ct`, &timeText, chromedp.ByID),
	)

	if err != nil {
		if len(htmlContent) > 0 {
			cleanHTML := cleanText(htmlContent)
			re := regexp.MustCompile(`(\d{1,2}:\d{2}:\d{2}\s*(?:AM|PM)?)`)
			matches := re.FindStringSubmatch(cleanHTML)
			dateRe := regexp.MustCompile(`([A-Z][a-z]{2,}\s+[A-Z][a-z]{2,}\s+\d{1,2},?\s+\d{4})`)
			dateMatch := dateRe.FindString(cleanHTML)
			if len(matches) > 1 {
				return fmt.Sprintf("Time: %s, Date: %s", matches[1], dateMatch)
			}
		}
		return fmt.Sprintf("Error: %v", err)
	}

	dateRe := regexp.MustCompile(`([A-Z][a-z]{2,}\s+[A-Z][a-z]{2,}\s+\d{1,2},?\s+\d{4})`)
	dateMatch := dateRe.FindString(htmlContent)

	if timeText != "" {
		return fmt.Sprintf("Time: %s, Date: %s", strings.TrimSpace(timeText), dateMatch)
	}

	return "Time not found"
	}

	func (a *Agent) evalLoop(reqBody map[string]any, toolResult string) bool {
	return false
	}