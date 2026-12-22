package server

import (
	"strings"
	"testing"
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
			got := speakable(tt.in)
			if got != tt.want {
				t.Errorf("speakable(%q) = %q; quero %q", tt.in, got, tt.want)
			}
		})
	}

	// Resposta longa é falada inteira: sem corte em 3 frases e sem remeter
	// à interface web.
	long := "Frase um. Frase dois. Frase três. Frase quatro. Frase cinco. Frase seis."
	got := speakable(long)
	if got != long {
		t.Errorf("resposta longa foi alterada/cortada:\n got %q\nwant %q", got, long)
	}
	if strings.Contains(got, "interface web") {
		t.Errorf("a fala não deve remeter à interface web: %q", got)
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
