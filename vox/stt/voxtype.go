package stt

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
)

// VoxtypeConfig configura o uso do comando `voxtype transcribe`.
// Não depende da interface gráfica nem do atalho de push-to-talk.
type VoxtypeConfig struct {
	Binary    string
	Config    string
	Language  string
	Engine    string
	Model     string            // caminho do modelo ggml; substitui o config.toml global
	Threads   int               // threads de inferência; 0 usa o padrão
	Env       map[string]string // variáveis de ambiente para o processo
	ExtraArgs []string
}

// Voxtype transcreve arquivos WAV usando o CLI oficial do Voxtype.
type Voxtype struct {
	cfg    VoxtypeConfig
	logger *slog.Logger
}

// NewVoxtype cria um adaptador Voxtype.
func NewVoxtype(cfg VoxtypeConfig, logger *slog.Logger) (*Voxtype, error) {
	if cfg.Binary == "" {
		cfg.Binary = "voxtype"
	}
	if cfg.Language == "" {
		cfg.Language = "pt-BR"
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Voxtype{cfg: cfg, logger: logger}, nil
}

// Transcribe envia o áudio ao Voxtype e devolve o texto em português.
func (v *Voxtype) Transcribe(ctx context.Context, audioData Audio) (string, error) {
	if err := validateAudio(audioData); err != nil {
		return "", err
	}
	path, cleanup, err := writeTempWAV(audioData)
	if err != nil {
		return "", fmt.Errorf("preparar áudio: %w", err)
	}
	defer cleanup()

	args := []string{"-q"}
	configPath := v.cfg.Config
	if configPath == "" && v.cfg.Model != "" {
		// O config.toml do usuário pode fixar um modelo lento/errado e ignora
		// --model. Com Model definido, geramos um config isolado e explícito.
		configPath, err = writeVoxtypeConfig(v.cfg)
		if err != nil {
			return "", fmt.Errorf("preparar config voxtype: %w", err)
		}
		defer os.Remove(configPath)
	}
	if configPath != "" {
		args = append(args, "-c", configPath)
	}
	if language := NormalizeLanguage(v.cfg.Language); language != "" && configPath == "" {
		args = append(args, "--language", language)
	}
	if v.cfg.Engine != "" && configPath == "" {
		args = append(args, "--engine", v.cfg.Engine)
	}
	if v.cfg.Threads > 0 && configPath == "" {
		args = append(args, "--threads", fmt.Sprint(v.cfg.Threads))
	}
	args = append(args, v.cfg.ExtraArgs...)
	args = append(args, "transcribe", path)

	stdout, stderr, err := runCommand(ctx, v.cfg.Binary, args, v.cfg.Env)
	if err != nil {
		if noSpeechStderr(stderr) || silentExit1(err, stderr) {
			return "", fmt.Errorf("voxtype: %w", ErrNoSpeech)
		}
		return "", fmt.Errorf("voxtype: %w: %s", err, tail(stderr, 400))
	}
	text := transcriptionFromOutput(stdout, []string{
		"Loading audio file:",
		"Audio format:",
		"Processing ",
		"whisper_",
		"ggml_",
	})
	if text == "" {
		if noSpeechStderr(stderr) {
			return "", fmt.Errorf("voxtype: %w", ErrNoSpeech)
		}
		return "", fmt.Errorf("voxtype: %w: saída vazia (stderr: %s)", ErrNoSpeech, tail(stderr, 400))
	}
	v.logger.Debug("transcrição voxtype", "texto", text)
	return text, nil
}

// writeVoxtypeConfig cria um TOML mínimo com o modelo e o idioma escolhidos.
// O Voxtype exige a seção [hotkey] mesmo em modo não interativo.
func writeVoxtypeConfig(cfg VoxtypeConfig) (string, error) {
	file, err := os.CreateTemp("", "companhia-voxtype-*.toml")
	if err != nil {
		return "", err
	}
	path := file.Name()
	engine := cfg.Engine
	if engine == "" {
		engine = "whisper"
	}
	language := NormalizeLanguage(cfg.Language)
	if language == "" {
		language = "pt"
	}
	threads := cfg.Threads
	if threads <= 0 {
		threads = 8
	}
	var b strings.Builder
	fmt.Fprintf(&b, "engine = %q\n", engine)
	fmt.Fprintln(&b, "state_file = \"auto\"")
	fmt.Fprintln(&b, "\n[hotkey]")
	fmt.Fprintln(&b, "enabled = false")
	fmt.Fprintf(&b, "\n[%s]\n", engine)
	fmt.Fprintf(&b, "model = %q\n", cfg.Model)
	fmt.Fprintf(&b, "language = [%q]\n", language)
	fmt.Fprintln(&b, "translate = false")
	fmt.Fprintf(&b, "threads = %d\n", threads)
	fmt.Fprintln(&b, "context_window_optimization = true")
	fmt.Fprintln(&b, "\n[audio]")
	fmt.Fprintln(&b, "device = \"default\"")
	fmt.Fprintln(&b, "sample_rate = 16000")
	fmt.Fprintln(&b, "max_duration_secs = 60")
	fmt.Fprintln(&b, "\n[output]")
	fmt.Fprintln(&b, "mode = \"type\"")
	fmt.Fprintln(&b, "fallback_to_clipboard = true")
	fmt.Fprintln(&b, "driver_order = [\"ydotool\"]")
	if _, err := file.WriteString(b.String()); err != nil {
		file.Close()
		os.Remove(path)
		return "", err
	}
	if err := file.Close(); err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}
