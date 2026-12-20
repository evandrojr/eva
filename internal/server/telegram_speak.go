package server

import (
	"fmt"
	"html"
	"log"
	"strings"
	"unicode/utf8"
)

const maxSpeakRunes = 1000

// telegramSpeakFn fala o texto enviado por /fale, literalmente (sem passar
// pelo agente). A reprodução é serializada com a voz (voiceMu) e roda em
// segundo plano; o retorno confirma o enfileiramento.
func telegramSpeakFn(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return "Use: /fale &lt;texto&gt;"
	}
	if utf8.RuneCountInString(text) > maxSpeakRunes {
		return fmt.Sprintf("Texto longo demais (máx. %d caracteres).", maxSpeakRunes)
	}
	if err := setTTSResponsesEnabled(true); err != nil {
		log.Printf("[TELEGRAM] /fale: falha ao ativar tts_enabled: %v", err)
	}
	log.Printf("[TELEGRAM] /fale: %s", text)
	go func() {
		voiceMu.Lock()
		defer voiceMu.Unlock()
		speakVoice(text, loadVoiceSettings())
	}()
	return "🔊 Falando: " + html.EscapeString(text)
}
