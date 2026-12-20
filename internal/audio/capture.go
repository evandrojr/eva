package audio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
)

// CommandCapture obtém PCM da saída padrão de um processo externo, como
// pw-record (PipeWire), arecord (ALSA) ou termux-microphone-record.
type CommandCapture struct {
	stdout io.ReadCloser
	cmd    *exec.Cmd
	cancel context.CancelFunc
	stderr bytes.Buffer
	logger *slog.Logger
	once   sync.Once
}

// NewCommandCapture inicia o comando de captura. O processo é encerrado por Close.
func NewCommandCapture(parent context.Context, binary string, args []string, env map[string]string, logger *slog.Logger) (*CommandCapture, error) {
	if strings.TrimSpace(binary) == "" {
		return nil, fmt.Errorf("comando de captura não configurado")
	}
	if logger == nil {
		logger = slog.Default()
	}
	ctx, cancel := context.WithCancel(parent)
	cmd := exec.CommandContext(ctx, binary, args...)
	if len(env) > 0 {
		keys := make([]string, 0, len(env))
		for k := range env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		cmd.Env = os.Environ()
		for _, k := range keys {
			cmd.Env = append(cmd.Env, k+"="+env[k])
		}
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("pipe de captura: %w", err)
	}
	capture := &CommandCapture{stdout: stdout, cmd: cmd, cancel: cancel, logger: logger}
	cmd.Stderr = &capture.stderr
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("iniciar %s: %w", binary, err)
	}
	return capture, nil
}

// Read devolve o próximo bloco de PCM.
func (c *CommandCapture) Read(p []byte) (int, error) { return c.stdout.Read(p) }

// Close encerra o processo de captura.
func (c *CommandCapture) Close() error {
	var err error
	c.once.Do(func() {
		c.cancel()
		err = c.cmd.Wait()
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			// O cancelamento veio do próprio Close: encerramento esperado,
			// não uma falha do comando (corrida entre a saída normal do
			// processo e o cancelamento do contexto).
			err = nil
		}
		if msg := strings.TrimSpace(c.stderr.String()); msg != "" {
			c.logger.Debug("saída do comando de captura", "stderr", msg)
		}
	})
	return err
}

// FileCapture reproduz PCM de um arquivo WAV. Útil para testes e demonstrações.
type FileCapture struct {
	*bytes.Reader
}

// NewFileCapture abre um WAV e devolve a captura e o formato encontrado.
func NewFileCapture(path string) (*FileCapture, Format, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, Format{}, err
	}
	samples, rate, channels, err := ReadWAV(bytes.NewReader(data))
	if err != nil {
		return nil, Format{}, fmt.Errorf("%s: %w", path, err)
	}
	format := Format{SampleRate: rate, Channels: channels, BitsPerSample: 16}
	return &FileCapture{Reader: bytes.NewReader(BytesFromSamples(samples))}, format, nil
}

// Close não precisa fazer nada para arquivos.
func (c *FileCapture) Close() error { return nil }
