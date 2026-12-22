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

	// OnTranscribeFail é chamado quando o STT não reconhece a fala (erro ou
	// texto vazio), para que o app dê retorno à pessoa em vez de silenciar.
	// reason é stt.ErrNoSpeech ou a falha do motor; dur é a duração do trecho
	// transcrito. Devolver true mantém a escuta aberta por FollowUpTimeout: a
	// próxima fala é aceita sem repetir a palavra de chamada (ex.: "Não
	// entendi, pode repetir?").
	OnTranscribeFail func(ctx context.Context, reason error, dur time.Duration) bool
	FollowUpTimeout  time.Duration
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

	curTimeout := wakeTimeout // prazo para a pessoa falar depois da chamada
	armed := l.Wake != nil    // true: aguardando a chamada; false: transcrevendo
	triggered := false
	wakeAt := time.Time{}
	trimRemaining := 0
	inFollowUp := false // escuta da repetição após um "não entendi"

	rearm := func() {
		l.drainWakeEvents()
		l.VAD.Reset()
		armed = true
		triggered = false
		trimRemaining = 0
		curTimeout = wakeTimeout
		inFollowUp = false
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
		inFollowUp = false
		l.VAD.Reset()
	}
	// followUp mantém a escuta aberta (sem nova chamada) para a pessoa repetir
	// a fala quando o STT não entendeu. Só uma vez por cadeia: se a repetição
	// também não for reconhecida, volta a aguardar a palavra de chamada (evita
	// "Não entendi" em loop quando o ambiente está ruidoso).
	followUp := func() bool {
		if l.Wake == nil || l.FollowUpTimeout <= 0 || inFollowUp {
			return false
		}
		armed = false
		triggered = true
		wakeAt = time.Now()
		trimRemaining = 0
		curTimeout = l.FollowUpTimeout
		inFollowUp = true
		l.VAD.Reset()
		return true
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
			transcribed, repeat, err := l.handle(utteranceCtx, utterance, inFollowUp)
			if err != nil {
				return false, err
			}
			if repeat && followUp() {
				return false, nil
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
				// Janela nova: se esta fala falhar, pode avisar outra vez.
				inFollowUp = false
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
				// Se a chamada ocorreu mas ninguém falou, volta a aguardar. Na
				// janela de repetição o prazo é rígido: ruído contínuo não pode
				// prender a escuta além de FollowUpTimeout.
				if !armed && time.Since(wakeAt) > curTimeout && (inFollowUp || !l.VAD.Active()) {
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

// handle transcreve uma fala e a entrega ao Handler. Devolve transcribed
// (texto entregue), repeat (o app quer manter a escuta aberta para a pessoa
// repetir sem nova palavra de chamada) e um erro apenas do Handler.
// inFollowUp indica que esta fala já é a repetição pedida após um "não
// entendi": se falhar de novo, não avisa outra vez (volta a aguardar chamada).
func (l *Listener) handle(ctx context.Context, utterance audio.Utterance, inFollowUp bool) (bool, bool, error) {
	rate := utterance.Format.SampleRate
	pcm := trimSilence(utterance.PCM, rate)
	dur := time.Duration(float64(len(pcm)) / float64(rate) * float64(time.Second))
	fail := func(reason error, dur time.Duration) (bool, bool, error) {
		if inFollowUp {
			return false, false, nil
		}
		return false, l.notifyFail(ctx, reason, dur), nil
	}
	if len(pcm) == 0 {
		reason := fmt.Errorf("%w (sem fala audível; trecho capturado de %s)", stt.ErrNoSpeech, utterance.Duration.Round(time.Millisecond))
		l.Logger.Info("fala descartada: só silêncio/ruído", "duração", utterance.Duration.Round(time.Millisecond))
		return fail(reason, dur)
	}

	text, err := l.transcribe(ctx, pcm, rate)
	if err != nil {
		if errors.Is(err, stt.ErrNoSpeech) {
			l.Logger.Info("fala não reconhecida pelo STT", "duração", dur.Round(time.Millisecond), "motivo", err)
		} else {
			// Uma transcrição falha não deve encerrar a conversa.
			l.Logger.Warn("falha na transcrição", "erro", err)
		}
		return fail(err, dur)
	}
	// Ruído transcrito ("[MÚSICA]", "*aplausos*") não é fala e não vai ao
	// Handler; segue o mesmo caminho do texto vazio (aviso de "não entendi"
	// quando houver chamada), preservando o filtro de ruído.
	if isNonSpeech(text) {
		if text != "" {
			l.Logger.Info("transcrição ignorada (ruído)", "texto", text)
			return fail(fmt.Errorf("%w (ruído transcrito: %s)", stt.ErrNoSpeech, text), dur)
		}
		l.Logger.Info("transcrição vazia", "duração", dur.Round(time.Millisecond))
		return fail(stt.ErrNoSpeech, dur)
	}
	l.Logger.Info("transcrição", "texto", text)
	if l.Handler == nil {
		return true, false, nil
	}
	if err := l.Handler(ctx, text); err != nil {
		return false, false, err
	}
	return true, false, nil
}

// transcribe faz uma segunda tentativa em falhas passageiras do motor (rede,
// processo ocupado). Fala não reconhecida (stt.ErrNoSpeech) não melhora com o
// mesmo áudio, então não é repetida.
func (l *Listener) transcribe(ctx context.Context, pcm []int16, sampleRate int) (string, error) {
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		var text string
		text, err = l.STT.Transcribe(ctx, stt.Audio{PCM: pcm, SampleRate: sampleRate})
		if err == nil {
			return strings.TrimSpace(text), nil
		}
		if errors.Is(err, stt.ErrNoSpeech) || attempt == 1 || ctx.Err() != nil {
			return "", err
		}
		l.Logger.Warn("transcrição falhou; tentando de novo", "erro", err)
	}
	return "", err
}

func (l *Listener) notifyFail(ctx context.Context, reason error, dur time.Duration) bool {
	if l.OnTranscribeFail == nil {
		return false
	}
	return l.OnTranscribeFail(ctx, reason, dur)
}

// trimSilence descarta as pontas de silêncio/ruído fraco do trecho capturado
// (ex.: VAD preso em ruído ambiente até max_speech_ms). O limiar é relativo ao
// pico do trecho (10%, com piso de 0.004) e restam 100 ms de margem de cada
// lado para não cortar o início/fim das palavras. Devolve nil quando nada
// passa do limiar (só silêncio/ruído).
func trimSilence(pcm []int16, sampleRate int) []int16 {
	if len(pcm) == 0 || sampleRate <= 0 {
		return nil
	}
	frame := sampleRate * 20 / 1000 // 20 ms
	if frame < 1 {
		frame = 1
	}
	frames := (len(pcm) + frame - 1) / frame
	rms := make([]float64, frames)
	peak := 0.0
	for i := 0; i < frames; i++ {
		start := i * frame
		end := start + frame
		if end > len(pcm) {
			end = len(pcm)
		}
		r := rmsNorm(pcm[start:end])
		rms[i] = r
		if r > peak {
			peak = r
		}
	}
	if peak == 0 {
		return nil
	}
	threshold := peak * 0.10
	if threshold < 0.004 {
		threshold = 0.004
	}
	if threshold > peak*0.5 {
		threshold = peak * 0.5
	}
	first, last := -1, -1
	for i, r := range rms {
		if r >= threshold {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return nil
	}
	margin := sampleRate * 100 / 1000
	start := first*frame - margin
	if start < 0 {
		start = 0
	}
	end := (last+1)*frame + margin
	if end > len(pcm) {
		end = len(pcm)
	}
	return pcm[start:end]
}

func rmsNorm(samples []int16) float64 {
	if len(samples) == 0 {
		return 0
	}
	var sum float64
	for _, s := range samples {
		sum += float64(s) * float64(s)
	}
	return math.Sqrt(sum/float64(len(samples))) / 32768
}

func stayDuration(l *Listener) time.Duration {
	if l.StayAwake == nil {
		return 0
	}
	return l.StayAwake()
}
