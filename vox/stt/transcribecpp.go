package stt

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
)

// TranscribeCppConfig configura o adaptador do sidecar transcribe-cpp
// (motor ggml usado no ditado do Orca; roda em CPUs sem AVX, ao contrário
// do binário voxtype-onnx-avx2). O sidecar recebe: <binary> <modelo> <wav> [lang]
// e imprime a transcrição no stdout.
type TranscribeCppConfig struct {
	Binary    string            // script do sidecar (ex.: ~/.local/share/eva-speech/eva-stt)
	Model     string            // caminho do modelo .gguf (parakeet, whisper, ...)
	Language  string            // dica de idioma; modelos parakeet a ignoram
	Env       map[string]string // variáveis de ambiente extras para o processo
	ExtraArgs []string
}

// TranscribeCpp transcreve áudio localmente via sidecar transcribe-cpp (ggml).
type TranscribeCpp struct {
	cfg    TranscribeCppConfig
	logger *slog.Logger
}

// NewTranscribeCpp cria um adaptador transcribe-cpp.
func NewTranscribeCpp(cfg TranscribeCppConfig, logger *slog.Logger) (*TranscribeCpp, error) {
	if cfg.Binary == "" {
		cfg.Binary = "eva-stt"
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &TranscribeCpp{cfg: cfg, logger: logger}, nil
}

// Transcribe executa o sidecar sobre um WAV temporário e devolve o texto.
func (t *TranscribeCpp) Transcribe(ctx context.Context, audioData Audio) (string, error) {
	if err := validateAudio(audioData); err != nil {
		return "", err
	}
	if t.cfg.Model == "" {
		return "", fmt.Errorf("stt.transcribecpp.model não configurado")
	}
	path, cleanup, err := writeTempWAV(audioData)
	if err != nil {
		return "", fmt.Errorf("preparar áudio: %w", err)
	}
	defer cleanup()

	args := []string{t.cfg.Model, path}
	if strings.TrimSpace(t.cfg.Language) != "" {
		args = append(args, NormalizeLanguage(t.cfg.Language))
	}
	args = append(args, t.cfg.ExtraArgs...)

	// Pula a sondagem Vulkan por padrão (GPUs antigas, ex.: Bay Trail,
	// travam ou atrasam a inicialização do ggml).
	env := map[string]string{"VK_ICD_FILENAMES": "/dev/null"}
	for key, value := range t.cfg.Env {
		env[key] = value
	}

	stdout, stderr, err := runCommand(ctx, t.cfg.Binary, args, env)
	if err != nil {
		if noSpeechStderr(stderr) || silentExit1(err, stderr) {
			return "", fmt.Errorf("transcribe-cpp: %w", ErrNoSpeech)
		}
		return "", fmt.Errorf("transcribe-cpp: %w (stderr: %s)", err, tail(stderr, 400))
	}
	text := strings.TrimSpace(ansiPattern.ReplaceAllString(stdout, ""))
	if text == "" {
		return "", fmt.Errorf("transcribe-cpp: %w (stderr: %s)", ErrNoSpeech, tail(stderr, 400))
	}
	t.logger.Debug("transcrição transcribe-cpp", "texto", text)
	return text, nil
}
