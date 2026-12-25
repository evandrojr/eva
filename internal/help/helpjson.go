package help

import (
	"os"
	"path/filepath"
)

// HelpConfigPath é ~/.eva/help.json: número do Júnior, tempos e nome do
// aparelho. O Matrix (matrix.json) é opcional e fica à parte.
func HelpConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".eva", "help.json")
}

// Overlay aplica sobre base os campos não vazios de over (help.json vence).
func Overlay(base, over Config) Config {
	if over.RecipientPhone != "" {
		base.RecipientPhone = over.RecipientPhone
	}
	if over.TelegramChatID != 0 {
		base.TelegramChatID = over.TelegramChatID
	}
	if over.TelegramToken != "" {
		base.TelegramToken = over.TelegramToken
	}
	if over.DeviceName != "" {
		base.DeviceName = over.DeviceName
	}
	if over.AjudaEscalateSec != 0 {
		base.AjudaEscalateSec = over.AjudaEscalateSec
	}
	if over.CallTimeoutSec != 0 {
		base.CallTimeoutSec = over.CallTimeoutSec
	}
	if over.DedupeSec != 0 {
		base.DedupeSec = over.DedupeSec
	}
	if len(over.EmergencyContacts) > 0 {
		base.EmergencyContacts = over.EmergencyContacts
	}
	base.Emergency192 = base.Emergency192 || over.Emergency192
	base.Disabled = base.Disabled || over.Disabled
	return base
}

// LoosePerm diz se o arquivo é legível por outros usuários (esperado: 600).
func LoosePerm(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().Perm()&0o077 != 0
}
