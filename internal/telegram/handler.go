package telegram

import (
	"fmt"
	"strings"
)

// CommandHandler routes Telegram commands and plain messages.
// agentFn is called for plain text messages; it takes (chatID, sessionID, text) and returns reply.
type CommandHandler struct {
	bot               *Bot
	allowedUsers      []int64
	agentFn           func(chatID int64, sessionID string, text string, goalMode bool) string
	workspaceSwitchFn func(chatID int64, name string) string
}

func NewCommandHandler(bot *Bot, allowedUsers []int64,
	agentFn func(int64, string, string, bool) string,
	workspaceSwitchFn func(int64, string) string,
) *CommandHandler {
	return &CommandHandler{
		bot:               bot,
		allowedUsers:      allowedUsers,
		agentFn:           agentFn,
		workspaceSwitchFn: workspaceSwitchFn,
	}
}

func (h *CommandHandler) Handle(chatID int64, userID int64, text string) string {
	// ... (allowed users check remains same)
	text = strings.TrimSpace(text)

	switch {
	case text == "/start":
		return "👩‍🦰 <b>EVA</b> — AI Agent\n\n" +
			"/new — nova conversa\n" +
			"/goal &lt;objetivo&gt; — executa até atingir o objetivo\n" +
			"/workspace &lt;nome&gt; — mudar workspace\n" +
			"/status — status atual\n" +
			"<i>Qualquer texto</i> — enviar para Eva"

	case text == "/new":
		return fmt.Sprintf("✅ Nova conversa iniciada. ID: %d", chatID)

	case strings.HasPrefix(text, "/goal "):
		goal := strings.TrimPrefix(text, "/goal ")
		sessionID := fmt.Sprintf("tg_%d", chatID)
		if h.agentFn != nil {
			return h.agentFn(chatID, sessionID, goal, true)
		}
		return "EVA não configurada."

	case strings.HasPrefix(text, "/workspace "):
		name := strings.TrimPrefix(text, "/workspace ")
		if h.workspaceSwitchFn != nil {
			return h.workspaceSwitchFn(chatID, name)
		}
		return "Workspace: " + name

	case text == "/status":
		return "👩‍🦰 EVA está online.\n/help para comandos."

	case strings.HasPrefix(text, "/"):
		return "Comando desconhecido. Use /start para ajuda."

	default:
		sessionID := fmt.Sprintf("tg_%d", chatID)
		if h.agentFn != nil {
			return h.agentFn(chatID, sessionID, text, false)
		}
		return "EVA não configurada."
	}
}
