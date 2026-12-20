package audio

import (
	"fmt"
	"log/slog"
	"math"
	"time"
)

// VADConfig controla o detector de atividade de voz por energia (RMS).
type VADConfig struct {
	FrameMS        int
	StartThreshold float64
	EndThreshold   float64
	MinSilenceMS   int
	MinSpeechMS    int
	MaxSpeechMS    int
}

// DefaultVADConfig retorna valores iniciais para fala em português em ambiente silencioso.
func DefaultVADConfig() VADConfig {
	return VADConfig{
		FrameMS:        20,
		StartThreshold: 0.020,
		EndThreshold:   0.010,
		MinSilenceMS:   400,
		MinSpeechMS:    250,
		MaxSpeechMS:    15000,
	}
}

// Validate verifica se a configuração do detector é coerente.
func (c VADConfig) Validate() error {
	if c.FrameMS <= 0 {
		return fmt.Errorf("vad.frame_ms deve ser maior que zero")
	}
	if c.StartThreshold <= 0 || c.StartThreshold >= 1 {
		return fmt.Errorf("vad.start_threshold deve estar entre 0 e 1")
	}
	if c.EndThreshold <= 0 || c.EndThreshold > c.StartThreshold {
		return fmt.Errorf("vad.end_threshold deve estar entre 0 e start_threshold")
	}
	if c.MinSilenceMS <= 0 || c.MinSpeechMS < 0 || c.MaxSpeechMS <= 0 {
		return fmt.Errorf("vad.min_silence_ms e max_speech_ms devem ser positivos")
	}
	return nil
}

// Utterance é uma fala completa detectada, pronta para transcrição.
type Utterance struct {
	PCM      []int16
	Format   Format
	Duration time.Duration
}

// Detector acumula frames de PCM e devolve falas completas quando detecta silêncio.
type Detector struct {
	cfg          VADConfig
	format       Format
	frameSamples int
	buf          []int16
	active       bool
	silence      int
	logger       *slog.Logger
}

// NewDetector cria um detector para o formato de áudio informado.
func NewDetector(format Format, cfg VADConfig, logger *slog.Logger) (*Detector, error) {
	if err := format.Validate(); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	frameSamples := format.SampleRate * cfg.FrameMS / 1000
	if frameSamples <= 0 {
		return nil, fmt.Errorf("frame_ms muito pequeno para sample_rate %d", format.SampleRate)
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Detector{cfg: cfg, format: format, frameSamples: frameSamples, logger: logger}, nil
}

// FrameBytes retorna o tamanho do bloco que deve ser lido da captura.
func (d *Detector) FrameBytes() int { return d.format.FrameBytes(d.frameSamples) }

// FrameDuration retorna a duração de um frame de captura.
func (d *Detector) FrameDuration() time.Duration {
	return time.Duration(d.cfg.FrameMS) * time.Millisecond
}

// BytesPerSecond retorna a vazão do formato de captura.
func (d *Detector) BytesPerSecond() int {
	return d.format.SampleRate * d.format.Channels * d.format.BitsPerSample / 8
}

// Active informa se há fala em andamento no detector.
func (d *Detector) Active() bool { return d.active }

// Reset descarta qualquer fala parcial. Usado depois da palavra de chamada
// para que a cauda do "alexa" não entre na transcrição.
func (d *Detector) Reset() {
	d.active = false
	d.silence = 0
	d.buf = d.buf[:0]
}

// Process consome um frame e devolve zero ou mais falas concluídas.
func (d *Detector) Process(frame []byte) []Utterance {
	if len(frame) == 0 {
		return nil
	}
	samples := SamplesFromBytes(frame)
	rms := 0.0
	if len(samples) > 0 {
		var sum float64
		for _, s := range samples {
			sum += float64(s) * float64(s)
		}
		rms = math.Sqrt(sum/float64(len(samples))) / 32768
	}
	d.logger.Debug("nível de áudio", "rms", fmt.Sprintf("%.4f", rms), "ativo", d.active)

	if !d.active {
		if rms >= d.cfg.StartThreshold {
			d.active = true
			d.buf = append(d.buf[:0], samples...)
			d.silence = 0
		}
		return nil
	}

	d.buf = append(d.buf, samples...)
	if rms < d.cfg.EndThreshold {
		d.silence++
	} else {
		d.silence = 0
	}
	endFrames := d.cfg.MinSilenceMS / d.cfg.FrameMS
	maxFrames := d.cfg.MaxSpeechMS / d.cfg.FrameMS
	if d.silence >= endFrames || (maxFrames > 0 && len(d.buf) >= d.frameSamples*maxFrames) {
		return d.emit()
	}
	return nil
}

// Flush encerra a fala pendente no fim do fluxo de áudio.
func (d *Detector) Flush() []Utterance { return d.emit() }

func (d *Detector) emit() []Utterance {
	if !d.active {
		return nil
	}
	d.active = false
	samples := d.buf
	d.buf = nil
	trim := d.silence * d.frameSamples
	if d.silence > 0 && trim < len(samples) {
		samples = samples[:len(samples)-trim]
	}
	d.silence = 0

	duration := time.Duration(float64(len(samples)) / float64(d.format.SampleRate) * float64(time.Second))
	if duration < time.Duration(d.cfg.MinSpeechMS)*time.Millisecond {
		d.logger.Debug("fala descartada por duração mínima", "duration", duration)
		return nil
	}
	cp := append([]int16(nil), samples...)
	d.logger.Info("fala detectada", "duração", duration.Round(time.Millisecond))
	return []Utterance{{PCM: cp, Format: d.format, Duration: duration}}
}
