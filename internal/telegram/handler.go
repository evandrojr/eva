package telegram

import (
	"fmt"
	"log"
	"strings"
	"unicode"
	"unicode/utf8"
)

// CommandHandler routes Telegram commands and plain messages.
// agentFn is called for plain text messages; it takes (chatID, sessionID, text) and returns reply.
type CommandHandler struct {
	bot               *Bot
	allowedUsers      []int64
	agentFn           func(chatID int64, sessionID string, text string, goalMode bool) string
	workspaceSwitchFn func(chatID int64, name string) string
	speakFn           func(text string) string
	volumeFn          func(arg string) string
	remindersFn       func(on bool) string
	locationFn        func(chatID int64) string
}

// SetLocationFn define a função dos comandos /localizacao e /loc. Ela envia
// as respostas ela mesma (texto e sendLocation) e devolve só um erro, se houver.
func (h *CommandHandler) SetLocationFn(fn func(chatID int64) string) { h.locationFn = fn }

// SetVolumeFn define a função do comando /volume (arg vazio mostra o atual).
func (h *CommandHandler) SetVolumeFn(fn func(arg string) string) { h.volumeFn = fn }

// SetRemindersFn define a função dos comandos /lembretes-on e /lembretes-off.
func (h *CommandHandler) SetRemindersFn(fn func(on bool) string) { h.remindersFn = fn }

// SetSpeakFn define a função que fala o texto em voz alta no dispositivo
// (comando /fale). Ela deve retornar rápido; a reprodução roda em segundo plano.
func (h *CommandHandler) SetSpeakFn(fn func(text string) string) { h.speakFn = fn }

// parseSpeak extrai o texto de "/fale texto" ou "/fale@Bot texto".
func parseSpeak(text string) (string, bool) {
	if t, ok := parseCmd(text, "/fale"); ok {
		return t, true
	}
	return parseCmd(text, "/fala") // erro de digitação comum
}

// parseCmd extrai o argumento de "/cmd arg" ou "/cmd@Bot arg".
func parseCmd(text, cmd string) (string, bool) {
	if !strings.HasPrefix(text, cmd) {
		return "", false
	}
	rest := strings.TrimPrefix(text, cmd)
	if strings.HasPrefix(rest, "@") {
		i := strings.IndexFunc(rest, unicode.IsSpace)
		if i < 0 {
			return "", true
		}
		rest = rest[i:]
	} else if r, _ := utf8.DecodeRuneInString(rest); rest != "" && !unicode.IsSpace(r) {
		return "", false // ex.: /faleconosco
	}
	return strings.TrimSpace(rest), true
}

// normalizeText remove caracteres invisíveis (zero-width, marcas de direção,
// BOM) que teclados de celular inserem, e troca espaços especiais (NBSP etc.)
// por espaço comum, para que "/fale" seja reconhecido.
func normalizeText(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 0x200B && r <= 0x200F, r >= 0x202A && r <= 0x202E, r == 0x2060, r == 0xFEFF:
			return -1
		case unicode.IsSpace(r) && r != '\n' && r != '\t':
			return ' '
		}
		return r
	}, text)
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
	if !h.isAllowed(userID) {
		return "⛔ Acesso negado."
	}
	text = strings.TrimSpace(normalizeText(text))

	switch {
	case text == "/start":
		return "👩‍🦰 EVA — AI Agent\n\n" +
			"/new — nova conversa\n" +
			"/goal seu objetivo — executa até atingir o objetivo\n" +
			"/workspace nome — mudar workspace\n" +
			"/fale seu texto — fala o texto em voz alta no celular\n" +
			"/volume [0-100|+|-] — ver ou ajustar o volume\n" +
			"/lembretes-off — desligar os avisos de lembrete\n" +
			"/lembretes-on — ligar os avisos de lembrete\n" +
			"/localizacao (ou /loc) — GPS atual do celular\n" +
			"/status — status atual\n" +
			"Qualquer texto — enviar para Eva"

	case isSpeakCmd(text):
		msg, _ := parseSpeak(text)
		if msg == "" {
			return "Use: /fale seu texto"
		}
		if h.speakFn == nil {
			return "Voz não disponível."
		}
		return h.speakFn(msg)

	case isCmd(text, "/localizacao"), isCmd(text, "/loc"):
		if h.locationFn == nil {
			return "Localização não disponível."
		}
		return h.locationFn(chatID)

	case isCmd(text, "/volume"):
		arg, _ := parseCmd(text, "/volume")
		if h.volumeFn == nil {
			return "Volume não disponível."
		}
		return h.volumeFn(arg)

	case isCmd(text, "/lembretes-off"):
		if h.remindersFn == nil {
			return "Lembretes não disponível."
		}
		return h.remindersFn(false)

	case isCmd(text, "/lembretes-on"):
		if h.remindersFn == nil {
			return "Lembretes não disponível."
		}
		return h.remindersFn(true)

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
		log.Printf("[TELEGRAM] comando desconhecido: %q", text)
		return "Comando desconhecido. Use /start para ajuda."

	default:
		sessionID := fmt.Sprintf("tg_%d", chatID)
		if h.agentFn != nil {
			return h.agentFn(chatID, sessionID, text, false)
		}
		return "EVA não configurada."
	}
}

func isCmd(text, cmd string) bool {
	_, ok := parseCmd(text, cmd)
	return ok
}

func isSpeakCmd(text string) bool {
	_, ok := parseSpeak(text)
	return ok
}

// isAllowed só aceita usuários da lista. Lista vazia nega todos: o bot
// controla o alto-falante e o agente, então nunca fica aberto por omissão.
func (h *CommandHandler) isAllowed(userID int64) bool {
	for _, id := range h.allowedUsers {
		if id == userID {
			return true
		}
	}
	return false
}
