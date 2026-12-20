// Package stt converte áudio em texto por meio de mecanismos independentes.
package stt

import (
	"context"
	"strings"
)

// Audio contém amostras PCM de 16 bits e a taxa de amostragem correspondente.
type Audio struct {
	PCM        []int16
	SampleRate int
}

// Transcriber converte áudio em texto.
type Transcriber interface {
	Transcribe(ctx context.Context, audio Audio) (string, error)
}

// NormalizeLanguage converte pt-BR (ou pt_BR) para o código usado pelos motores.
func NormalizeLanguage(language string) string {
	value := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(language), "_", "-"))
	if value == "" {
		return "pt"
	}
	if strings.HasPrefix(value, "pt") {
		return "pt"
	}
	if i := strings.IndexByte(value, '-'); i > 0 {
		return value[:i]
	}
	return value
}
