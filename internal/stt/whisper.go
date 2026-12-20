package stt

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
)

// WhisperConfig configura o adaptador para whisper.cpp (binário whisper-cli).
type WhisperConfig struct {
	Binary    string
	Model     string
	Language  string
	Threads   int
	ExtraArgs []string
	Env       map[string]string
}

// Whisper transcreve localmente com whisper.cpp.
type Whisper struct {
	cfg    WhisperConfig
	logger *slog.Logger
}

// NewWhisper cria um adaptador whisper.cpp.
func NewWhisper(cfg WhisperConfig, logger *slog.Logger) (*Whisper, error) {
	if cfg.Binary == "" {
		cfg.Binary = "whisper-cli"
	}
	if cfg.Language == "" {
		cfg.Language = "pt-BR"
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Whisper{cfg: cfg, logger: logger}, nil
}

// Transcribe executa o whisper-cli em um arquivo WAV temporário.
func (w *Whisper) Transcribe(ctx context.Context, audioData Audio) (string, error) {
	if err := validateAudio(audioData); err != nil {
		return "", err
	}
	if w.cfg.Model == "" {
		return "", fmt.Errorf("stt.whisper.model não configurado")
	}
	path, cleanup, err := writeTempWAV(audioData)
	if err != nil {
		return "", fmt.Errorf("preparar áudio: %w", err)
	}
	defer cleanup()

	args := []string{"-m", w.cfg.Model, "-f", path, "-l", NormalizeLanguage(w.cfg.Language), "-nt"}
	if w.cfg.Threads > 0 {
		args = append(args, "-t", strconv.Itoa(w.cfg.Threads))
	}
	args = append(args, w.cfg.ExtraArgs...)

	stdout, stderr, err := runCommand(ctx, w.cfg.Binary, args, w.cfg.Env)
	if err != nil {
		return "", fmt.Errorf("whisper: %w: %s", err, tail(stderr, 400))
	}
	text := transcriptionFromOutput(stdout, []string{"whisper_", "ggml_", "main:"})
	if text == "" {
		return "", fmt.Errorf("whisper não retornou transcrição: %s", tail(stderr, 400))
	}
	w.logger.Debug("transcrição whisper", "texto", text)
	return text, nil
}
