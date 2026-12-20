package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eva/agent/internal/agent"
	"github.com/evandrojr/vox/stt"
	"github.com/evandrojr/vox/wake"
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

// TestVoiceWakeWordsAceitaOiEvaEHeyJarvis prova o caminho completo do
// voice_wake_words: o config.json com as duas palavras vira wake.Config.Words
// e o detector aceita um evento "oi_eva" E um evento "hey_jarvis" — os dois
// valem juntos (a palavra extra não configurada continua filtrada).
func TestVoiceWakeWordsAceitaOiEvaEHeyJarvis(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	cfg := map[string]any{
		"voice_wake_word":  "hey_jarvis",
		"voice_wake_words": []any{"oi_eva", "hey_jarvis"},
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".eva"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".eva", "config.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}

	s := loadVoiceSettings()
	if !reflect.DeepEqual(s.WakeWords, []string{"oi_eva", "hey_jarvis"}) {
		t.Fatalf("voice_wake_words = %v; quero [oi_eva hey_jarvis]", s.WakeWords)
	}

	// Sidecar falso: anuncia as duas palavras configuradas e uma que não está.
	script := filepath.Join(home, "fake-sidecar.sh")
	contents := "#!/bin/sh\n" +
		"printf '{\"ready\":true}\\n'\n" +
		"printf '{\"event\":\"wake\",\"word\":\"oi_eva\",\"score\":0.93}\\n'\n" +
		"printf '{\"event\":\"wake\",\"word\":\"hey_jarvis\",\"score\":0.88}\\n'\n" +
		"printf '{\"event\":\"wake\",\"word\":\"alexa\",\"score\":0.95}\\n'\n" +
		"cat > /dev/null\n"
	if err := os.WriteFile(script, []byte(contents), 0o755); err != nil {
		t.Fatal(err)
	}

	// O mesmo detector que runVoicePipeline monta com as configurações lidas.
	detector, err := wake.New(wake.Config{
		Word:         s.WakeWord,
		Words:        s.WakeWords,
		Command:      "/bin/sh",
		Args:         []string{script},
		Threshold:    s.WakeThreshold,
		VADThreshold: s.WakeVADThreshold,
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := detector.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer detector.Close()

	want := map[string]float64{"oi_eva": 0.93, "hey_jarvis": 0.88}
	got := map[string]float64{}
	for i := 0; i < len(want); i++ {
		select {
		case event, ok := <-detector.Events():
			if !ok {
				t.Fatal("canal de eventos fechou antes das duas palavras de chamada")
			}
			got[event.Word] = event.Score
		case <-time.After(2 * time.Second):
			t.Fatalf("eventos recebidos = %v; esperava oi_eva e hey_jarvis", got)
		}
	}
	for word, score := range want {
		if got[word] != score {
			t.Errorf("evento %q = %.2f; quero %.2f (voice_wake_words deve aceitar oi_eva e hey_jarvis juntos)", word, got[word], score)
		}
	}
	select {
	case event := <-detector.Events():
		t.Errorf("palavra não configurada passou pelo filtro: %+v", event)
	case <-time.After(200 * time.Millisecond):
	}
}

// TestVoiceMessagePalavrasExtras: mesmo quando o sidecar não detecta a
// chamada e o STT transcreve a palavra junto com a fala, qualquer palavra
// configurada (principal ou extra) vale — o prefixo é removido.
func TestVoiceMessagePalavrasExtras(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{"extra oi_eva com vírgula", "oi eva, me ajuda", "me ajuda"},
		{"extra oi_eva sem pontuação", "oi eva liga a luz", "liga a luz"},
		{"principal hey_jarvis", "hey jarvis, que horas são?", "que horas são?"},
		{"palavra extra maiúscula", "OI EVA, tudo bem?", "tudo bem?"},
		{"palavra não configurada continua ignorada", "alexa liga a luz", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := voiceMessage(tt.text, "hey_jarvis", false, "oi_eva", "hey_jarvis")
			if got != tt.want {
				t.Errorf("voiceMessage(%q) = %q; quero %q", tt.text, got, tt.want)
			}
		})
	}
}
