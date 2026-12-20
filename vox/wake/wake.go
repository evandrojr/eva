// Package wake detecta a palavra de chamada em áudio PCM.
//
// A implementação atual conversa com o sidecar Python/wake_sidecar.py: o Go
// escreve PCM s16le, 16 kHz, mono na stdin e lê eventos JSON da stdout. O
// áudio nunca é gravado em disco.
package wake

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

// Event representa uma detecção da palavra de chamada.
type Event struct {
	Word  string
	Score float64
}

// Detector é o contrato usado pelo listener para habilitar a transcrição.
type Detector interface {
	Start(ctx context.Context) error
	Write(frame []byte) error
	Events() <-chan Event
	Close() error
}

// Config descreve como executar o detector de chamada.
type Config struct {
	Word string
	// Words lista nomes alternativos aceitos além de Word (ex.: modelos
	// extras registrados em ~/.eva/wake.json, como um "eva" treinado à mão).
	// Vazio mantém o comportamento antigo: só Word é aceito, para que o
	// sidecar compartilhado não dispare a chamada de outra app.
	Words            []string
	Command          string
	Args             []string
	Env              map[string]string
	Threshold        float64
	VADThreshold     float64
	NoiseSuppression bool
	HoldMS           int
	TrimMS           int
}

// accepts informa se um evento do sidecar pertence a este detector.
func (c Config) accepts(word string) bool {
	if strings.EqualFold(word, c.Word) {
		return true
	}
	for _, w := range c.Words {
		if strings.EqualFold(word, w) {
			return true
		}
	}
	return false
}

// Validate verifica a configuração do detector.
func (c Config) Validate() error {
	if strings.TrimSpace(c.Word) == "" {
		return errors.New("wake.word é obrigatório")
	}
	if strings.TrimSpace(c.Command) == "" {
		return errors.New("wake.command é obrigatório")
	}
	if len(c.Args) == 0 {
		return errors.New("wake.args precisa conter o caminho do sidecar")
	}
	if c.Threshold <= 0 || c.Threshold > 1 {
		return errors.New("wake.threshold deve estar entre 0 e 1")
	}
	if c.VADThreshold < 0 || c.VADThreshold > 1 {
		return errors.New("wake.vad_threshold deve estar entre 0 e 1")
	}
	if c.HoldMS < 0 || c.TrimMS < 0 {
		return errors.New("wake.hold_ms e wake.trim_ms não podem ser negativos")
	}
	return nil
}

// CommandDetector mantém um processo sidecar de wake word.
type CommandDetector struct {
	cfg    Config
	args   []string
	env    []string
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	events chan Event
	ready  chan struct{}
	done   chan struct{}
	stderr bytes.Buffer

	logger    *slog.Logger
	ctx       context.Context
	readyOnce sync.Once
	closeOnce sync.Once

	mu     sync.Mutex
	err    error
	closed bool
}

// New cria um detector baseado em comando externo. O processo só é iniciado
// em Start, para que o chamador possa controlar o contexto de cancelamento.
func New(cfg Config, logger *slog.Logger) (Detector, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if logger == nil {
		logger = slog.Default()
	}
	args := append([]string(nil), cfg.Args...)
	args = append(args,
		"--word", cfg.Word,
		"--threshold", floatString(cfg.Threshold),
		"--vad-threshold", floatString(cfg.VADThreshold),
		"--cooldown", floatString(float64(cfg.HoldMS)/1000),
	)
	if cfg.NoiseSuppression {
		args = append(args, "--noise-suppression")
	}
	var env []string
	if len(cfg.Env) > 0 {
		env = os.Environ()
		for key, value := range cfg.Env {
			env = append(env, key+"="+value)
		}
	}
	return &CommandDetector{
		cfg:    cfg,
		args:   args,
		env:    env,
		events: make(chan Event, 8),
		ready:  make(chan struct{}),
		done:   make(chan struct{}),
		logger: logger,
	}, nil
}

// Start inicia o sidecar e espera a linha de prontidão.
func (d *CommandDetector) Start(ctx context.Context) error {
	d.mu.Lock()
	if d.cmd != nil || d.closed {
		started := d.cmd != nil
		d.mu.Unlock()
		if started {
			return errors.New("detector de wake já foi iniciado")
		}
		return errors.New("detector de wake já foi fechado")
	}
	cmd := exec.CommandContext(ctx, d.cfg.Command, d.args...)
	cmd.Env = d.env
	cmd.Stderr = &d.stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		d.mu.Unlock()
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		d.mu.Unlock()
		return err
	}
	if err := cmd.Start(); err != nil {
		stdin.Close()
		d.mu.Unlock()
		return fmt.Errorf("iniciar sidecar de wake %q: %w", d.cfg.Command, err)
	}
	d.cmd = cmd
	d.stdin = stdin
	d.ctx = ctx
	d.mu.Unlock()

	go d.consume(ctx, stdout)

	select {
	case <-d.ready:
		d.mu.Lock()
		err := d.err
		d.mu.Unlock()
		if err != nil {
			return err
		}
		d.logger.Info("detector de chamada pronto", "palavra", d.cfg.Word, "limiar", d.cfg.Threshold)
		return nil
	case <-ctx.Done():
		_ = d.Close()
		return ctx.Err()
	}
}

// Write envia um bloco de PCM s16le ao sidecar.
func (d *CommandDetector) Write(frame []byte) error {
	if len(frame)%2 != 0 {
		return fmt.Errorf("frame de PCM íntegro esperado, recebeu %d bytes", len(frame))
	}
	d.mu.Lock()
	stdin, err, closed := d.stdin, d.err, d.closed
	d.mu.Unlock()
	if err != nil {
		return err
	}
	if closed || stdin == nil {
		return errors.New("detector de wake não está ativo")
	}
	if _, err := stdin.Write(frame); err != nil {
		return fmt.Errorf("enviar áudio ao sidecar de wake: %w", err)
	}
	return nil
}

// Events devolve o canal onde as detecções são publicadas.
func (d *CommandDetector) Events() <-chan Event { return d.events }

// Close encerra o sidecar e libera os pipes.
func (d *CommandDetector) Close() error {
	var result error
	d.closeOnce.Do(func() {
		d.mu.Lock()
		d.closed = true
		stdin, done := d.stdin, d.done
		d.mu.Unlock()

		if stdin != nil {
			if err := stdin.Close(); err != nil && result == nil {
				result = err
			}
		}
		if done != nil {
			<-done
		}
		d.mu.Lock()
		err := d.err
		canceled := d.ctx != nil && d.ctx.Err() != nil
		d.mu.Unlock()
		if err != nil && !canceled && result == nil {
			result = err
		}
	})
	return result
}

func (d *CommandDetector) consume(ctx context.Context, stdout io.Reader) {
	defer close(d.events)
	defer close(d.done)
	defer d.readyOnce.Do(func() { close(d.ready) })

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		var msg sidecarMessage
		if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil {
			d.logger.Warn("linha inválida do sidecar de wake", "erro", err)
			continue
		}
		if msg.Error != "" {
			d.setError(errors.New(msg.Error))
			continue
		}
		if msg.Ready {
			d.readyOnce.Do(func() { close(d.ready) })
			continue
		}
		if msg.Event != "wake" {
			continue
		}
		word := msg.Word
		if word == "" {
			word = d.cfg.Word
		}
		if !d.cfg.accepts(word) {
			continue
		}
		event := Event{Word: word, Score: msg.Score}
		select {
		case d.events <- event:
		default:
			d.logger.Warn("evento de chamada descartado (canal cheio)")
		}
	}
	if err := scanner.Err(); err != nil {
		d.setError(fmt.Errorf("ler stdout do sidecar de wake: %w", err))
	}
	if err := d.cmd.Wait(); err != nil {
		d.mu.Lock()
		ignored := d.closed || ctx.Err() != nil
		d.mu.Unlock()
		if !ignored {
			detail := strings.TrimSpace(d.stderr.String())
			if detail == "" {
				d.setError(fmt.Errorf("sidecar de wake encerrou: %w", err))
			} else {
				d.setError(fmt.Errorf("sidecar de wake encerrou: %w: %s", err, detail))
			}
		}
	}
}

func (d *CommandDetector) setError(err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.err == nil {
		d.err = err
	}
}

type sidecarMessage struct {
	Ready bool    `json:"ready"`
	Event string  `json:"event"`
	Word  string  `json:"word"`
	Score float64 `json:"score"`
	Error string  `json:"error"`
}

func floatString(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

var _ Detector = (*CommandDetector)(nil)
