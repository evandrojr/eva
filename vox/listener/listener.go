// Package listener monta o fluxo captura -> [wake] -> VAD -> STT -> tratamento.
package listener

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/evandrojr/vox/audio"
	"github.com/evandrojr/vox/stt"
	"github.com/evandrojr/vox/wake"
)

// Handler recebe cada transcrição concluída. Pode enviar o texto ao Hermes.
type Handler func(ctx context.Context, text string) error

// Listener coordena os componentes de entrada de voz.
type Listener struct {
	Capture audio.Capture
	VAD     *audio.Detector
	STT     stt.Transcriber
	Handler Handler
	Logger  *slog.Logger

	// Wake, quando presente, habilita a transcrição somente após a chamada.
	Wake        wake.Detector
	OnWake      func(word string, score float64) // opcional: atualiza o status da GUI
	WakeTrim    time.Duration                    // descarta a cauda da chamada antes do VAD
	WakeTimeout time.Duration                    // volta a aguardar a chamada se não houver fala

	// StayAwake, quando presente, é consultado depois de cada fala tratada:
	// se devolver >0, o ouvido continua aberto por essa duração, sem exigir
	// a palavra de chamada (pergunta de confirmação: "Posso mandar?").
	StayAwake func() time.Duration

	// OnLevel, quando presente, recebe o nível RMS normalizado (0..1) de cada
	// frame de áudio lido da captura. Usado para animar a onda da interface
	// de acordo com o som que está sendo escutado.
	OnLevel func(level float64)
}

// rmsLevel calcula o nível RMS normalizado (0..1) de um frame de PCM s16le.
func rmsLevel(frame []byte) float64 {
	var sum float64
	count := 0
	for i := 0; i+1 < len(frame); i += 2 {
		s := int16(binary.LittleEndian.Uint16(frame[i : i+2]))
		sum += float64(s) * float64(s)
		count++
	}
	if count == 0 {
		return 0
	}
	return math.Sqrt(sum/float64(count)) / 32768
}

type wakeTriggeredKey struct{}

// WithWakeTriggered marca o contexto de uma fala que veio depois da chamada.
// Assim o handler aceita a mensagem mesmo que o STT não tenha transcrito
// "alexa" (o áudio da chamada não vai para o STT).
func WithWakeTriggered(ctx context.Context) context.Context {
	return context.WithValue(ctx, wakeTriggeredKey{}, true)
}

// WakeTriggered informa se a fala foi habilitada pelo detector de áudio.
func WakeTriggered(ctx context.Context) bool {
	triggered, _ := ctx.Value(wakeTriggeredKey{}).(bool)
	return triggered
}

type utteranceKey struct{}

// WithUtterance guarda no contexto a fala (PCM) que originou a transcrição.
func WithUtterance(ctx context.Context, u audio.Utterance) context.Context {
	return context.WithValue(ctx, utteranceKey{}, u)
}

// UtteranceFrom devolve o áudio da fala que está sendo tratada (só o trecho
// depois da palavra de chamada).
func UtteranceFrom(ctx context.Context) (audio.Utterance, bool) {
	u, ok := ctx.Value(utteranceKey{}).(audio.Utterance)
	return u, ok
}

// Run escuta até o contexto ser cancelado, a captura terminar ou, em modo
// "once", até a primeira transcrição bem-sucedida.
func (l *Listener) Run(ctx context.Context, once bool) error {
	if l == nil || l.Capture == nil || l.VAD == nil || l.STT == nil {
		return fmt.Errorf("listener incompleto: capture, vad e stt são obrigatórios")
	}
	if l.Logger == nil {
		l.Logger = slog.Default()
	}
	defer l.Capture.Close()
	if l.Wake != nil {
		if err := l.Wake.Start(ctx); err != nil {
			return fmt.Errorf("detector de palavra de chamada: %w", err)
		}
		defer func() {
			if err := l.Wake.Close(); err != nil && ctx.Err() == nil {
				l.Logger.Warn("falha ao fechar detector de chamada", "erro", err)
			}
		}()
	}

	frameBytes := l.VAD.FrameBytes()
	frameDuration := l.VAD.FrameDuration()
	trimFrames := 0
	if l.WakeTrim > 0 && frameDuration > 0 {
		trimFrames = int((l.WakeTrim + frameDuration/2) / frameDuration)
	}
	trimBytes := trimFrames * frameBytes
	wakeTimeout := l.WakeTimeout
	if wakeTimeout <= 0 {
		wakeTimeout = 5 * time.Second
	}

	curTimeout := wakeTimeout
	armed := l.Wake != nil // true: aguardando a chamada; false: transcrevendo
	triggered := false
	wakeAt := time.Time{}
	trimRemaining := 0

	rearm := func() {
		l.drainWakeEvents()
		l.VAD.Reset()
		armed = true
		triggered = false
		trimRemaining = 0
	}
	fireWake := func(event wake.Event) {
		l.Logger.Info("palavra de chamada detectada", "palavra", event.Word, "score", event.Score)
		if l.OnWake != nil {
			l.OnWake(event.Word, event.Score)
		}
		armed = false
		triggered = true
		curTimeout = wakeTimeout
		wakeAt = time.Now()
		trimRemaining = trimBytes
		l.VAD.Reset()
	}
	handleBatch := func(utterances []audio.Utterance) (bool, error) {
		processed := false
		for _, utterance := range utterances {
			processed = true
			utteranceCtx := ctx
			if triggered {
				utteranceCtx = WithWakeTriggered(ctx)
			}
			utteranceCtx = WithUtterance(utteranceCtx, utterance)
			transcribed, err := l.handle(utteranceCtx, utterance)
			if err != nil {
				return false, err
			}
			if transcribed && once {
				return true, nil
			}
		}
		if processed && l.Wake != nil && !armed {
			if d := stayDuration(l); d > 0 {
				curTimeout = d
				// Conversa de seguimento (ex.: "Posso mandar?" → "sim"):
				// segue ouvindo sem exigir a palavra de chamada de novo.
				l.VAD.Reset()
				triggered = true
				wakeAt = time.Now()
			} else {
				rearm()
			}
		}
		return false, nil
	}

	buf := make([]byte, frameBytes)
	for {
		if err := ctx.Err(); err != nil {
			return nil
		}
		n, readErr := io.ReadFull(l.Capture, buf)
		if n > 0 {
			frame := buf[:n]
			if l.OnLevel != nil {
				l.OnLevel(rmsLevel(frame))
			}
			if l.Wake == nil {
				done, err := handleBatch(l.VAD.Process(frame))
				if err != nil || done {
					return err
				}
			} else if armed {
				if err := l.Wake.Write(frame); err != nil {
					return fmt.Errorf("detector de palavra de chamada: %w", err)
				}
				select {
				case event, ok := <-l.Wake.Events():
					if !ok {
						if ctx.Err() != nil {
							return nil
						}
						return errors.New("detector de palavra de chamada encerrou")
					}
					fireWake(event)
				default:
				}
			} else {
				// Enquanto a fala é transcrita, descartamos novas detecções.
				l.drainWakeEvents()
				if trimRemaining > 0 {
					trimRemaining -= len(frame)
					if trimRemaining < 0 {
						trimRemaining = 0
					}
				} else {
					done, err := handleBatch(l.VAD.Process(frame))
					if err != nil || done {
						return err
					}
				}
				// Se a chamada ocorreu mas ninguém falou, volta a aguardar.
				if !armed && !l.VAD.Active() && time.Since(wakeAt) > curTimeout {
					l.Logger.Debug("tempo de fala após chamada expirado")
					rearm()
				}
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF) {
				break
			}
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("captura de áudio: %w", readErr)
		}
	}

	done, err := handleBatch(l.VAD.Flush())
	if err != nil || done {
		return err
	}
	return nil
}

// drainWakeEvents descarta detecções antigas, sem bloquear.
func (l *Listener) drainWakeEvents() {
	if l.Wake == nil {
		return
	}
	events := l.Wake.Events()
	for {
		select {
		case _, ok := <-events:
			if !ok {
				return
			}
		default:
			return
		}
	}
}

// isNonSpeech detecta marcações do whisper para sons sem fala, como
// "[MÚSICA DE FUNDO]", "(música)", "[BLANK_AUDIO]" ou "*aplausos*".
func isNonSpeech(text string) bool {
	if text == "" {
		return true
	}
	pairs := [][2]string{{"[", "]"}, {"(", ")"}, {"*", "*"}, {"♪", "♪"}}
	for _, p := range pairs {
		if len(text) > 2 && strings.HasPrefix(text, p[0]) && strings.HasSuffix(text, p[1]) &&
			!strings.ContainsAny(text[len(p[0]):len(text)-len(p[1])], p[0]+p[1]) {
			return true
		}
	}
	return false
}

func (l *Listener) handle(ctx context.Context, utterance audio.Utterance) (bool, error) {
	text, err := l.STT.Transcribe(ctx, stt.Audio{PCM: utterance.PCM, SampleRate: utterance.Format.SampleRate})
	if err != nil {
		// Uma transcrição falha não deve encerrar a conversa.
		l.Logger.Warn("falha na transcrição", "erro", err)
		return false, nil
	}
	text = strings.TrimSpace(text)
	if isNonSpeech(text) {
		if text != "" {
			l.Logger.Info("transcrição ignorada (ruído)", "texto", text)
			return false, nil
		}
		l.Logger.Info("transcrição vazia", "duração", utterance.Duration.Round(time.Millisecond))
		return false, nil
	}
	l.Logger.Info("transcrição", "texto", text)
	if l.Handler == nil {
		return true, nil
	}
	if err := l.Handler(ctx, text); err != nil {
		return false, err
	}
	return true, nil
}

func stayDuration(l *Listener) time.Duration {
	if l.StayAwake == nil {
		return 0
	}
	return l.StayAwake()
}
