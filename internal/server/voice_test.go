package server

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eva/agent/internal/agent"
	"github.com/evandrojr/vox/stt"
)

func TestVoiceMessage(t *testing.T) {
	tests := []struct {
		name          string
		text          string
		wakeWord      string
		wakeTriggered bool
		want          string
	}{
		{"texto vazio", "  ", "alexa", true, ""},
		{"sem wake word aceita tudo", "oi eva", "", false, "oi eva"},
		{"chamada detectada aceita integral", "que horas são", "alexa", true, "que horas são"},
		{"fala sem chamada ignora", "conversa aleatória", "alexa", false, ""},
		{"prefixo transcrito junto", "alexa, que horas são", "alexa", false, "que horas são"},
		{"prefixo sem pontuação", "alexa liga a luz", "alexa", false, "liga a luz"},
		{"wake word maiúscula", "Alexa, tudo bem?", "alexa", false, "tudo bem?"},
		{"prefixo no meio não remove", "falei com a alexa ontem", "alexa", false, ""},
		{"modelo com underscore", "hey jarvis, que horas são?", "hey_jarvis", false, "que horas são?"},
		{"underscore sem vírgula", "hey jarvis liga a luz", "hey_jarvis", false, "liga a luz"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := voiceMessage(tt.text, tt.wakeWord, tt.wakeTriggered)
			if got != tt.want {
				t.Errorf("voiceMessage(%q, %q, %v) = %q; quero %q", tt.text, tt.wakeWord, tt.wakeTriggered, got, tt.want)
			}
		})
	}
}

func TestDefaultVoiceSettings(t *testing.T) {
	s := defaultVoiceSettings()
	if !s.Enabled {
		t.Error("ouvido deve nascer habilitado por padrão")
	}
	if s.WakeWord != "hey_jarvis" {
		t.Errorf("wake word padrão = %q; quero hey_jarvis ( Bonequinha fica com alexa)", s.WakeWord)
	}
	if s.CaptureBinary != "pw-record" || s.PlayBinary != "pw-play" {
		t.Errorf("binários de áudio padrão errados: %q / %q", s.CaptureBinary, s.PlayBinary)
	}
	if s.STTEngine != "parakeet" || s.STTLanguage != "pt-BR" {
		t.Errorf("STT padrão errado: %q / %q", s.STTEngine, s.STTLanguage)
	}
	if s.PiperSpeed != 0.85 || s.PiperPause != 0.5 {
		t.Errorf("fala padrão = speed %.2f pause %.2f; quero a da Bonequinha (0.85/0.5)", s.PiperSpeed, s.PiperPause)
	}
	if s.FollowUpMS <= 0 {
		t.Error("depois de um 'não entendi' o ouvido deve esperar a repetição (voice_followup_ms)")
	}
}

func TestSpeakable(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"texto simples", "Tudo pronto.", "Tudo pronto."},
		{"remove markdown", "## Título\n\n**Negrito** e `código` inline.", "Título Negrito e inline."},
		{"remove code block", "Antes.\n```go\nfmt.Println()\n```\nDepois.", "Antes. Depois."},
		{"link vira texto", "Veja [a doc](https://x.y/z) agora.", "Veja a doc agora."},
		{"remove emoji", "Pronto ✅ 🎉 meu bem.", "Pronto meu bem."},
		{"remove lista", "- item um\n- item dois", "item um item dois"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := speakable(tt.in, 10)
			if got != tt.want {
				t.Errorf("speakable(%q) = %q; quero %q", tt.in, got, tt.want)
			}
		})
	}

	long := "Frase um. Frase dois. Frase três. Frase quatro. Frase cinco."
	got := speakable(long, 3)
	want := "Frase um. Frase dois. Frase três. A resposta completa está na interface web."
	if got != want {
		t.Errorf("limite de frases falhou:\n got %q\nwant %q", got, want)
	}
}

func TestEarconWAV(t *testing.T) {
	wav := earconWAV(880, 120, 0.35)
	if len(wav) == 0 {
		t.Fatal("earcon vazio")
	}
	if string(wav[:4]) != "RIFF" {
		t.Errorf("earcon não é WAV: %q", wav[:4])
	}
	// 120 ms a 16 kHz mono s16 ≈ 3840 bytes de dados + 44 de cabeçalho.
	if len(wav) < 3800 || len(wav) > 4000 {
		t.Errorf("tamanho inesperado: %d bytes", len(wav))
	}
}

func TestVoiceMissMessage(t *testing.T) {
	tests := []struct {
		name     string
		reason   error
		followUp bool
		want     string
	}{
		{"fala não reconhecida com repetição", stt.ErrNoSpeech, true, "Não entendi. Pode repetir, por favor?"},
		{"fala não reconhecida sem repetição", stt.ErrNoSpeech, false, "Não entendi o que você disse."},
		{"erro de rede com repetição", errors.New("google stt: sem rede"), true, "Tive um problema para ouvir. Pode repetir, por favor?"},
		{"erro de rede sem repetição", errors.New("google stt: sem rede"), false, "Tive um problema para ouvir você. Tente de novo."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := voiceMissMessage(tt.reason, tt.followUp); got != tt.want {
				t.Errorf("voiceMissMessage = %q; quero %q", got, tt.want)
			}
		})
	}
}

func TestAppendVoiceNotice(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	appendVoiceNotice("Não entendi. Pode repetir, por favor?")
	appendVoiceNotice("aviso repetido em menos de 60 s não deve entrar")

	path := filepath.Join(home, ".eva", "conversations", "voz.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var msgs []agent.Message
	if err := json.Unmarshal(data, &msgs); err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 1 {
		t.Fatalf("mensagens = %d; o segundo aviso deveria ser suprimido pelo limite de 60 s", len(msgs))
	}
	if msgs[0].Role != "assistant" || !strings.Contains(msgs[0].Content, "⚠️ Não entendi") {
		t.Errorf("aviso gravado errado: %+v", msgs[0])
	}
	if _, err := os.Stat(filepath.Join(home, ".eva", "voice_notice_at")); err != nil {
		t.Errorf("marca de limite de aviso não foi gravada: %v", err)
	}
}
