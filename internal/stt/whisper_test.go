package stt

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWhisperTranscribe(t *testing.T) {
	argsPath := filepath.Join(t.TempDir(), "args.txt")
	envPath := filepath.Join(t.TempDir(), "env.txt")
	script := fmt.Sprintf(`printf '%%s\n' "$@" > %s
printf '%%s' "$LD_LIBRARY_PATH" > %s
printf 'Olá, Evandro\n'
`, shellQuote(argsPath), shellQuote(envPath))
	client, err := NewWhisper(WhisperConfig{
		Binary:   writeFakeBinary(t, script),
		Model:    "/modelos/ggml-base.bin",
		Language: "pt-BR",
		Threads:  4,
		Env:      map[string]string{"LD_LIBRARY_PATH": "/tmp/libs"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	text, err := client.Transcribe(context.Background(), sampleAudio())
	if err != nil {
		t.Fatal(err)
	}
	if text != "Olá, Evandro" {
		t.Errorf("text = %q", text)
	}
	args, err := os.ReadFile(argsPath)
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(args))
	for _, want := range []string{"-m", "/modelos/ggml-base.bin", "-l", "pt", "-nt", "-t", "4"} {
		found := false
		for _, field := range fields {
			if field == want {
				found = true
			}
		}
		if !found {
			t.Errorf("args não contém %q: %v", want, fields)
		}
	}
	env, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(env) != "/tmp/libs" {
		t.Errorf("LD_LIBRARY_PATH = %q", env)
	}
}

func TestWhisperRequiresModel(t *testing.T) {
	client, err := NewWhisper(WhisperConfig{Binary: writeFakeBinary(t, "printf 'oi\\n'\n")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Transcribe(context.Background(), sampleAudio()); err == nil {
		t.Fatal("esperava erro sem modelo")
	}
}
