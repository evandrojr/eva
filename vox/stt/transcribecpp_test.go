package stt

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTranscribeCppTranscribe(t *testing.T) {
	argsPath := filepath.Join(t.TempDir(), "args.txt")
	envPath := filepath.Join(t.TempDir(), "env.txt")
	script := fmt.Sprintf(`printf '%%s\n' "$@" > %s
printf '%%s' "$VK_ICD_FILENAMES" > %s
printf 'Olá, Evandro\n'
`, shellQuote(argsPath), shellQuote(envPath))
	client, err := NewTranscribeCpp(TranscribeCppConfig{
		Binary:   writeFakeBinary(t, script),
		Model:    "/modelos/parakeet-tdt-0.6b-v3-Q8_0.gguf",
		Language: "pt-BR",
		Env:      map[string]string{"FOO": "bar"},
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
	lines := strings.Split(strings.TrimSpace(string(args)), "\n")
	if len(lines) != 3 {
		t.Fatalf("args = %q", lines)
	}
	if lines[0] != "/modelos/parakeet-tdt-0.6b-v3-Q8_0.gguf" {
		t.Errorf("model arg = %q", lines[0])
	}
	if !strings.HasSuffix(lines[1], ".wav") {
		t.Errorf("wav arg = %q", lines[1])
	}
	if lines[2] != "pt" {
		t.Errorf("lang arg = %q", lines[2])
	}
	envData, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(envData) != "/dev/null" {
		t.Errorf("VK_ICD_FILENAMES = %q", envData)
	}
}

func TestTranscribeCppRequiresModel(t *testing.T) {
	client, err := NewTranscribeCpp(TranscribeCppConfig{Binary: "eva-stt"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Transcribe(context.Background(), sampleAudio()); err == nil {
		t.Error("esperava erro sem modelo configurado")
	}
}
