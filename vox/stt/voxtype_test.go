package stt

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVoxtypeTranscribe(t *testing.T) {
	argsPath := filepath.Join(t.TempDir(), "args.txt")
	script := fmt.Sprintf(`printf '%%s\n' "$@" > %s
printf 'Loading audio file: "audio.wav"\n'
printf 'Audio format: 16000 Hz, 1 channel(s), Int\n'
printf 'Processing 16000 samples (1.00s)...\n'
printf '\n'
printf 'Bom dia, tudo bem?\n'
`, shellQuote(argsPath))
	client, err := NewVoxtype(VoxtypeConfig{Binary: writeFakeBinary(t, script), Language: "pt-BR"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	text, err := client.Transcribe(context.Background(), sampleAudio())
	if err != nil {
		t.Fatal(err)
	}
	if text != "Bom dia, tudo bem?" {
		t.Errorf("text = %q", text)
	}

	args, err := os.ReadFile(argsPath)
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(args))
	for _, want := range []string{"-q", "--language", "pt", "transcribe"} {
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
	wav := fields[len(fields)-1]
	if !strings.HasSuffix(wav, ".wav") {
		t.Errorf("último argumento deveria ser WAV: %q", wav)
	}
	if _, err := os.Stat(wav); !os.IsNotExist(err) {
		t.Errorf("arquivo temporário não foi removido: %q", wav)
	}
}

func TestWriteVoxtypeConfig(t *testing.T) {
	path, err := writeVoxtypeConfig(VoxtypeConfig{
		Language: "pt-BR",
		Engine:   "whisper",
		Model:    "/modelos/small.bin",
		Threads:  6,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	for _, want := range []string{
		`engine = "whisper"`,
		`model = "/modelos/small.bin"`,
		`language = ["pt"]`,
		"threads = 6",
		"context_window_optimization = true",
		"[hotkey]",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("config não contém %q:\n%s", want, content)
		}
	}
}

func TestVoxtypeUsesGeneratedConfig(t *testing.T) {
	copied := filepath.Join(t.TempDir(), "config.txt")
	argsPath := filepath.Join(t.TempDir(), "args.txt")
	script := fmt.Sprintf(`printf '%%s\n' "$@" > %s
prev=""
for arg in "$@"; do
  if [ "$prev" = "-c" ]; then cp "$arg" %s; fi
  prev="$arg"
done
printf 'olá\n'
`, shellQuote(argsPath), shellQuote(copied))
	client, err := NewVoxtype(VoxtypeConfig{
		Binary:   writeFakeBinary(t, script),
		Language: "pt-BR",
		Model:    "/modelos/small.bin",
		Threads:  4,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Transcribe(context.Background(), sampleAudio()); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(copied)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), `model = "/modelos/small.bin"`) {
		t.Errorf("config usado não tem o modelo: %s", content)
	}
}

func TestVoxtypeErrors(t *testing.T) {
	client, err := NewVoxtype(VoxtypeConfig{Binary: writeFakeBinary(t, "exit 1\n")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Transcribe(context.Background(), sampleAudio()); err == nil {
		t.Fatal("esperava erro quando o motor falha")
	}
	if _, err := client.Transcribe(context.Background(), Audio{}); err == nil {
		t.Fatal("esperava erro para áudio vazio")
	}
}

func TestVoxtypeNoSpeech(t *testing.T) {
	cases := []struct {
		name   string
		script string
	}{
		// Wrapper antigo: UnknownValueError virava `return 1` sem nada no stderr.
		{"wrapper antigo sai 1 em silêncio", "exit 1\n"},
		{"wrapper novo avisa fala não reconhecida", "echo 'google stt: fala não reconhecida (UnknownValueError)' >&2\nexit 1\n"},
		{"saída vazia com sucesso", "printf 'Loading audio file: x.wav\\n'\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, err := NewVoxtype(VoxtypeConfig{Binary: writeFakeBinary(t, tc.script)}, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.Transcribe(context.Background(), sampleAudio())
			if !errors.Is(err, ErrNoSpeech) {
				t.Fatalf("erro = %v; esperava ErrNoSpeech", err)
			}
		})
	}
}

func TestVoxtypeFalhaDeRedeNaoEhNoSpeech(t *testing.T) {
	script := "echo 'google stt: network unreachable' >&2\nexit 1\n"
	client, err := NewVoxtype(VoxtypeConfig{Binary: writeFakeBinary(t, script)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Transcribe(context.Background(), sampleAudio())
	if err == nil || errors.Is(err, ErrNoSpeech) {
		t.Fatalf("erro = %v; falha de rede não deve virar ErrNoSpeech", err)
	}
	if !strings.Contains(err.Error(), "network unreachable") {
		t.Errorf("erro perdeu o stderr do wrapper: %v", err)
	}
}
