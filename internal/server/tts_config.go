package server

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// setTTSResponsesEnabled persiste a chave tts_enabled em ~/.eva/config.json.
// A Web UI usa essa chave para marcar/desmarcar o checkbox
// "Eva fala as respostas" (tts-toggle).
func setTTSResponsesEnabled(enabled bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	cfgPath := filepath.Join(home, ".eva", "config.json")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0755); err != nil {
		return err
	}
	cfg := map[string]any{}
	if data, err := os.ReadFile(cfgPath); err == nil {
		_ = json.Unmarshal(data, &cfg)
	}
	cfg["tts_enabled"] = enabled
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(cfgPath, data, 0644)
}
