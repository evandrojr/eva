// Package audioout reproduz o áudio sintetizado com controle de volume e fila.
package audioout

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"

	"github.com/eva/agent/internal/audio"
)

// Player reproduz um WAV e pode interromper a reprodução atual.
type Player interface {
	Play(ctx context.Context, wav []byte) error
	Stop() error
}

// CommandPlayerConfig configura o comando de reprodução (pw-play, paplay, aplay...).
type CommandPlayerConfig struct {
	Binary string
	Args   []string
	Env    map[string]string
	Volume float64 // 0 a 1; valores <= 0 usam 1.0
}

// CommandPlayer envia o WAV para a entrada padrão de um player externo.
type CommandPlayer struct {
	cfg    CommandPlayerConfig
	logger *slog.Logger
	mu     sync.Mutex
	active *activePlayback
}

type activePlayback struct {
	cancel context.CancelFunc
}

// NewCommandPlayer cria o player.
func NewCommandPlayer(cfg CommandPlayerConfig, logger *slog.Logger) (*CommandPlayer, error) {
	if strings.TrimSpace(cfg.Binary) == "" {
		return nil, fmt.Errorf("audio.playback.command é obrigatório")
	}
	if cfg.Volume < 0 || cfg.Volume > 1 {
		return nil, fmt.Errorf("audio.playback.volume deve estar entre 0 e 1")
	}
	if cfg.Volume <= 0 {
		cfg.Volume = 1
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &CommandPlayer{cfg: cfg, logger: logger}, nil
}

// Play reproduz o áudio, aplicando o volume configurado.
func (p *CommandPlayer) Play(ctx context.Context, wav []byte) error {
	if len(wav) == 0 {
		return fmt.Errorf("áudio vazio")
	}
	data, err := p.applyVolume(wav)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)
	active := &activePlayback{cancel: cancel}
	p.mu.Lock()
	p.active = active
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		if p.active == active {
			p.active = nil
		}
		p.mu.Unlock()
		cancel()
	}()

	cmd := exec.CommandContext(ctx, p.cfg.Binary, p.cfg.Args...)
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stdout = io.Discard
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if len(p.cfg.Env) > 0 {
		keys := make([]string, 0, len(p.cfg.Env))
		for k := range p.cfg.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		cmd.Env = os.Environ()
		for _, k := range keys {
			cmd.Env = append(cmd.Env, k+"="+p.cfg.Env[k])
		}
	}

	err = cmd.Run()
	if ctx.Err() != nil {
		// Interrupção explícita (Stop ou context) não é falha.
		return nil
	}
	if err != nil {
		return fmt.Errorf("player %s: %w: %s", p.cfg.Binary, err, strings.TrimSpace(stderr.String()))
	}
	p.logger.Debug("áudio reproduzido", "bytes", len(data), "volume", p.cfg.Volume)
	return nil
}

// Stop interrompe a reprodução em andamento.
func (p *CommandPlayer) Stop() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.active != nil {
		p.active.cancel()
	}
	return nil
}

func (p *CommandPlayer) applyVolume(wav []byte) ([]byte, error) {
	if p.cfg.Volume >= 1 {
		return wav, nil
	}
	samples, rate, channels, err := audio.ReadWAV(bytes.NewReader(wav))
	if err != nil {
		return nil, fmt.Errorf("ajustar volume: %w", err)
	}
	for i, sample := range samples {
		value := float64(sample) * p.cfg.Volume
		switch {
		case value > 32767:
			value = 32767
		case value < -32768:
			value = -32768
		}
		samples[i] = int16(value)
	}
	var buffer bytes.Buffer
	if err := audio.WriteWAV(&buffer, samples, rate, channels); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
