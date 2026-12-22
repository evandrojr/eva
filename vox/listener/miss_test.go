package listener

import (
	"bytes"
	"context"
	"errors"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/evandrojr/vox/audio"
	"github.com/evandrojr/vox/stt"
)

type scriptedResult struct {
	text string
	err  error
}

type scriptedSTT struct {
	mu      sync.Mutex
	calls   int
	results []scriptedResult
}

func (s *scriptedSTT) Transcribe(_ context.Context, _ stt.Audio) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.calls
	s.calls++
	if i < len(s.results) {
		return s.results[i].text, s.results[i].err
	}
	return "", stt.ErrNoSpeech
}

func (s *scriptedSTT) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// newScriptedListener monta um listener com um STT roteirizado e um stream de
// chamada + `repetitions` falas.
func newScriptedListener(t *testing.T, repetitions int, results []scriptedResult, handler Handler) (*Listener, *scriptedSTT) {
	t.Helper()
	format := audio.DefaultFormat()
	detector, err := audio.NewDetector(format, audio.DefaultVADConfig(), nil)
	if err != nil {
		t.Fatal(err)
	}
	transcriber := &scriptedSTT{results: results}
	silence := make([]byte, 5*640)
	stream := append(silence, speechStream(320, 640, repetitions)...)
	return &Listener{
		Capture: &bytesCapture{Reader: bytes.NewReader(stream)},
		VAD:     detector,
		STT:     transcriber,
		Handler: handler,
		Wake:    newFakeWake(5 * 640),
	}, transcriber
}

func TestTranscribeFailFollowUp(t *testing.T) {
	var reasons []error
	var handlerCalls []string
	var wakeTriggered []bool
	listener, transcriber := newScriptedListener(t, 2, []scriptedResult{
		{err: stt.ErrNoSpeech},
		{text: "que horas são"},
	}, func(ctx context.Context, text string) error {
		handlerCalls = append(handlerCalls, text)
		wakeTriggered = append(wakeTriggered, WakeTriggered(ctx))
		return nil
	})
	listener.FollowUpTimeout = 3 * time.Second
	listener.OnTranscribeFail = func(_ context.Context, reason error, _ time.Duration) bool {
		reasons = append(reasons, reason)
		return true
	}

	if err := listener.Run(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if len(reasons) != 1 || !errors.Is(reasons[0], stt.ErrNoSpeech) {
		t.Fatalf("reasons = %v; esperava um ErrNoSpeech", reasons)
	}
	// ErrNoSpeech não é repetido no mesmo áudio: 1 chamada para a fala que
	// falhou + 1 para a repetição.
	if transcriber.callCount() != 2 {
		t.Errorf("chamadas ao STT = %d; quero 2", transcriber.callCount())
	}
	if len(handlerCalls) != 1 || handlerCalls[0] != "que horas são" {
		t.Fatalf("handler = %v; esperava a repetição transcrita", handlerCalls)
	}
	if len(wakeTriggered) != 1 || !wakeTriggered[0] {
		t.Errorf("repetição deveria ser aceita sem nova chamada: %v", wakeTriggered)
	}
}

func TestTranscribeFailWithoutFollowUpRearms(t *testing.T) {
	var got []string
	listener, transcriber := newScriptedListener(t, 2, []scriptedResult{
		{err: stt.ErrNoSpeech},
		{text: "não deveria passar"},
	}, func(_ context.Context, text string) error {
		got = append(got, text)
		return nil
	})
	var fails int
	listener.OnTranscribeFail = func(context.Context, error, time.Duration) bool {
		fails++
		return false
	}

	if err := listener.Run(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	// Sem follow-up, a segunda fala exige nova palavra de chamada (que o fake
	// não emite de novo): só a primeira tentativa chega ao STT.
	if fails != 1 {
		t.Errorf("OnTranscribeFail chamado %d vezes; quero 1", fails)
	}
	if transcriber.callCount() != 1 {
		t.Errorf("chamadas ao STT = %d; quero 1", transcriber.callCount())
	}
	if len(got) != 0 {
		t.Errorf("handler não deveria receber nada: %v", got)
	}
}

func TestTransientErrorRetriedOnce(t *testing.T) {
	var got []string
	listener, transcriber := newScriptedListener(t, 1, []scriptedResult{
		{err: errors.New("rede fora")},
		{text: "bom dia"},
	}, func(_ context.Context, text string) error {
		got = append(got, text)
		return nil
	})
	var fails int
	listener.OnTranscribeFail = func(context.Context, error, time.Duration) bool {
		fails++
		return false
	}

	if err := listener.Run(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if transcriber.callCount() != 2 {
		t.Errorf("chamadas ao STT = %d; falha passageira deveria ser tentada de novo", transcriber.callCount())
	}
	if fails != 0 {
		t.Errorf("OnTranscribeFail chamado %d vezes; a segunda tentativa deu certo", fails)
	}
	if len(got) != 1 || got[0] != "bom dia" {
		t.Errorf("handler = %v", got)
	}
}

func TestTrimSilence(t *testing.T) {
	const rate = 16000
	tone := func(samples int, amp float64) []int16 {
		out := make([]int16, samples)
		for i := range out {
			out[i] = int16(amp * 32767 * math.Sin(2*math.Pi*440*float64(i)/rate))
		}
		return out
	}

	// 1 s silêncio + 0,5 s fala + 2 s silêncio → sobra a fala com margem de 100 ms.
	pcm := make([]int16, 0, int(3.5*rate))
	pcm = append(pcm, make([]int16, rate)...)
	pcm = append(pcm, tone(rate/2, 0.25)...)
	pcm = append(pcm, make([]int16, 2*rate)...)
	trimmed := trimSilence(pcm, rate)
	got := float64(len(trimmed)) / rate
	if got < 0.6 || got > 0.8 {
		t.Errorf("duração após trim = %.2fs; quero ~0,7s (0,5s de fala + margens)", got)
	}

	if trimSilence(make([]int16, rate), rate) != nil {
		t.Error("silêncio puro deveria virar nil")
	}

	// Microfone muito fraco: o piso absoluto não pode descartar a fala.
	quiet := trimSilence(append(append(make([]int16, 4000), tone(8000, 0.002)...), make([]int16, 4000)...), rate)
	if len(quiet) < 7000 {
		t.Errorf("fala fraca foi cortada demais: %d amostras", len(quiet))
	}
}

func TestFollowUpFailNaoRepeteAviso(t *testing.T) {
	var prompts int
	var got []string
	listener, transcriber := newScriptedListener(t, 2, []scriptedResult{
		{err: stt.ErrNoSpeech},
		{err: stt.ErrNoSpeech},
	}, func(_ context.Context, text string) error {
		got = append(got, text)
		return nil
	})
	listener.FollowUpTimeout = 3 * time.Second
	listener.OnTranscribeFail = func(context.Context, error, time.Duration) bool {
		prompts++
		return true
	}
	if err := listener.Run(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if prompts != 1 {
		t.Errorf("avisos de 'não entendi' = %d; quero 1 (repetição que falha não avisa de novo)", prompts)
	}
	if transcriber.callCount() != 2 || len(got) != 0 {
		t.Errorf("calls=%d handler=%v", transcriber.callCount(), got)
	}
}
