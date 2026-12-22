// Package stt converte áudio em texto por meio de mecanismos independentes.
package stt

import (
	"context"
	"errors"
	"strings"
)

// ErrNoSpeech indica que o áudio chegou ao motor de STT mas nenhuma fala foi
// reconhecida (silêncio, ruído ou fala incompreensível). Não é falha de
// infraestrutura: repetir o mesmo áudio não adianta — quem chama deve avisar
// a pessoa e pedir que ela repita. Motores que sinalizam isso (voxtype,
// transcribe-cpp) devolvem este erro em vez de uma mensagem genérica.
var ErrNoSpeech = errors.New("nenhuma fala reconhecida")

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
