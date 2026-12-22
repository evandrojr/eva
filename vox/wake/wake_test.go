package wake

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestValidate(t *testing.T) {
	base := Config{Word: "alexa", Command: "python", Args: []string{"sidecar.py"}, Threshold: 0.5, VADThreshold: 0.5}
	if err := base.Validate(); err != nil {
		t.Fatalf("config válida: %v", err)
	}
	tests := []struct {
		name   string
		change func(*Config)
	}{
		{"sem palavra", func(c *Config) { c.Word = "" }},
		{"sem comando", func(c *Config) { c.Command = "" }},
		{"sem args", func(c *Config) { c.Args = nil }},
		{"limiar inválido", func(c *Config) { c.Threshold = 2 }},
		{"vad inválido", func(c *Config) { c.VADThreshold = 2 }},
		{"trim negativo", func(c *Config) { c.TrimMS = -1 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := base
			tt.change(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("esperava erro de validação")
			}
		})
	}
}

func TestCommandDetector(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-sidecar.sh")
	argsFile := filepath.Join(dir, "args.txt")
	contents := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > " + argsFile + "\n" +
		"printf '{\"ready\":true,\"word\":\"alexa\"}\\n'\n" +
		"printf '{\"event\":\"wake\",\"word\":\"alexa\",\"score\":0.87}\\n'\n" +
		"cat > /dev/null\n"
	if err := os.WriteFile(script, []byte(contents), 0o755); err != nil {
		t.Fatal(err)
	}

	detector, err := New(Config{
		Word:             "alexa",
		Command:          script,
		Args:             []string{"--fake"},
		Threshold:        0.4,
		VADThreshold:     0.6,
		NoiseSuppression: true,
		HoldMS:           1500,
		TrimMS:           150,
	}, discardLogger())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := detector.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer detector.Close()

	select {
	case event := <-detector.Events():
		if event.Word != "alexa" || event.Score != 0.87 {
			t.Errorf("evento = %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("evento de chamada não chegou")
	}
	if err := detector.Write([]byte{1, 2, 3, 4}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := detector.Write([]byte{1, 2, 3}); err == nil {
		t.Fatal("Write deveria rejeitar frame ímpar")
	}

	rawArgs, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	got := string(rawArgs)
	for _, want := range []string{"--word\nalexa", "--threshold\n0.4", "--vad-threshold\n0.6", "--cooldown\n1.5", "--noise-suppression"} {
		if !strings.Contains(got, want) {
			t.Errorf("args não contém %q:\n%s", want, got)
		}
	}
}

func TestConfigAcceptsExtraWords(t *testing.T) {
	c := Config{Word: "hey_jarvis", Words: []string{"eva"}}
	if !c.accepts("hey_jarvis") || !c.accepts("EVA") {
		t.Error("deveria aceitar a palavra padrão e as extras")
	}
	if c.accepts("alexa") {
		t.Error("não deveria aceitar palavra não configurada")
	}
	if (Config{Word: "hey_jarvis"}).accepts("eva") {
		t.Error("sem Words, só a palavra padrão é aceita")
	}
}

func TestCommandDetectorAcceptsExtraWord(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "fake-sidecar.sh")
	contents := "#!/bin/sh\n" +
		"printf '{\"ready\":true,\"word\":\"eva\"}\\n'\n" +
		"printf '{\"event\":\"wake\",\"word\":\"eva\",\"score\":0.91}\\n'\n" +
		"cat > /dev/null\n"
	if err := os.WriteFile(script, []byte(contents), 0o755); err != nil {
		t.Fatal(err)
	}
	detector, err := New(Config{
		Word:         "hey_jarvis",
		Words:        []string{"eva"},
		Command:      script,
		Args:         []string{"--fake"},
		Threshold:    0.5,
		VADThreshold: 0.5,
	}, discardLogger())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := detector.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer detector.Close()
	select {
	case event := <-detector.Events():
		if event.Word != "eva" || event.Score != 0.91 {
			t.Errorf("evento = %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("evento da palavra extra não chegou")
	}
}
