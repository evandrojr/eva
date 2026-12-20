package server

import "testing"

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
	if s.WakeWord != "alexa" {
		t.Errorf("wake word padrão = %q; quero alexa", s.WakeWord)
	}
	if s.CaptureBinary != "pw-record" || s.PlayBinary != "pw-play" {
		t.Errorf("binários de áudio padrão errados: %q / %q", s.CaptureBinary, s.PlayBinary)
	}
	if s.STTEngine != "parakeet" || s.STTLanguage != "pt-BR" {
		t.Errorf("STT padrão errado: %q / %q", s.STTEngine, s.STTLanguage)
	}
}
