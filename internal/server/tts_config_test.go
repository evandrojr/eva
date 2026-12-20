package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSetTTSResponsesEnabledPreservaConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cfgDir := filepath.Join(home, ".eva")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(cfgDir, "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"model":"qwen3.8-max"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := setTTSResponsesEnabled(true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["tts_enabled"] != true {
		t.Errorf("tts_enabled = %v; quer true", cfg["tts_enabled"])
	}
	if cfg["model"] != "qwen3.8-max" {
		t.Errorf("model perdido: %v", cfg["model"])
	}
}
