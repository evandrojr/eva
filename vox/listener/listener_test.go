package listener

import (
	"bytes"
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/evandrojr/vox/audio"
	"github.com/evandrojr/vox/stt"
	"github.com/evandrojr/vox/wake"
)

type bytesCapture struct {
	*bytes.Reader
}

func (c *bytesCapture) Close() error { return nil }

type fakeSTT struct {
	calls int
	texts []string
}

func (f *fakeSTT) Transcribe(_ context.Context, audioData stt.Audio) (string, error) {
	f.calls++
	if len(audioData.PCM) == 0 {
		return "", errors.New("áudio vazio")
	}
	text := "fala " + string(rune('0'+f.calls))
	f.texts = append(f.texts, text)
	return text, nil
}

func speechStream(frameSamples, frameBytes, repetitions int) []byte {
	silence := make([]byte, frameBytes)
	var speech []byte
	for i := 0; i < 25*frameSamples; i++ {
		value := int16(8000 * math.Sin(2*math.Pi*float64(i)/16))
		speech = append(speech, byte(value), byte(value>>8))
	}
	var stream []byte
	for i := 0; i < repetitions; i++ {
		for j := 0; j < 5; j++ {
			stream = append(stream, silence...)
		}
		stream = append(stream, speech...)
		for j := 0; j < 25; j++ {
			stream = append(stream, silence...)
		}
	}
	return stream
}

func newListener(t *testing.T, stream []byte, handler Handler) (*Listener, *fakeSTT) {
	t.Helper()
	format := audio.DefaultFormat()
	detector, err := audio.NewDetector(format, audio.DefaultVADConfig(), nil)
	if err != nil {
		t.Fatal(err)
	}
	transcriber := &fakeSTT{}
	return &Listener{
		Capture: &bytesCapture{Reader: bytes.NewReader(stream)},
		VAD:     detector,
		STT:     transcriber,
		Handler: handler,
	}, transcriber
}

func TestRunOnce(t *testing.T) {
	stream := speechStream(320, 640, 2)
	var texts []string
	listener, transcriber := newListener(t, stream, func(_ context.Context, text string) error {
		texts = append(texts, text)
		return nil
	})
	if err := listener.Run(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if transcriber.calls != 1 || !reflect.DeepEqual(texts, []string{"fala 1"}) {
		t.Errorf("calls = %d, texts = %v", transcriber.calls, texts)
	}
}

func TestRunContinuous(t *testing.T) {
	stream := speechStream(320, 640, 2)
	var texts []string
	listener, transcriber := newListener(t, stream, func(_ context.Context, text string) error {
		texts = append(texts, text)
		return nil
	})
	if err := listener.Run(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if transcriber.calls != 2 || !reflect.DeepEqual(texts, []string{"fala 1", "fala 2"}) {
		t.Errorf("calls = %d, texts = %v", transcriber.calls, texts)
	}
}

func TestRunHandlerError(t *testing.T) {
	stream := speechStream(320, 640, 1)
	want := errors.New("falha no hermes")
	listener, _ := newListener(t, stream, func(context.Context, string) error { return want })
	if err := listener.Run(context.Background(), true); !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func TestRunIncomplete(t *testing.T) {
	if err := (&Listener{}).Run(context.Background(), true); err == nil {
		t.Fatal("esperava erro para listener incompleto")
	}
}

type fakeWakeDetector struct {
	events       chan wake.Event
	triggerAfter int
	written      int
	started      bool
	closed       bool
	fired        bool
}

func newFakeWake(triggerAfter int) *fakeWakeDetector {
	return &fakeWakeDetector{events: make(chan wake.Event, 2), triggerAfter: triggerAfter}
}

func (f *fakeWakeDetector) Start(context.Context) error { f.started = true; return nil }

func (f *fakeWakeDetector) Write(frame []byte) error {
	f.written += len(frame)
	if !f.fired && f.triggerAfter > 0 && f.written >= f.triggerAfter {
		f.fired = true
		f.events <- wake.Event{Word: "alexa", Score: 0.9}
	}
	return nil
}

func (f *fakeWakeDetector) Events() <-chan wake.Event { return f.events }
func (f *fakeWakeDetector) Close() error              { f.closed = true; return nil }

func TestRunWaitsForWakeWord(t *testing.T) {
	stream := speechStream(320, 640, 1)
	listener, transcriber := newListener(t, stream, nil)
	wakeDetector := newFakeWake(0)
	listener.Wake = wakeDetector
	if err := listener.Run(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if transcriber.calls != 0 {
		t.Fatalf("transcreveu %d falas sem chamada", transcriber.calls)
	}
	if !wakeDetector.started || !wakeDetector.closed {
		t.Errorf("ciclo de vida do detector: started=%v closed=%v", wakeDetector.started, wakeDetector.closed)
	}
}

func TestRunTranscreveAposChamada(t *testing.T) {
	silence := make([]byte, 5*640)
	stream := append(silence, speechStream(320, 640, 1)...)
	var triggered []bool
	listener, transcriber := newListener(t, stream, func(ctx context.Context, _ string) error {
		triggered = append(triggered, WakeTriggered(ctx))
		return nil
	})
	wakeDetector := newFakeWake(5 * 640)
	listener.Wake = wakeDetector
	if err := listener.Run(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if !wakeDetector.fired {
		t.Fatal("o detector de chamada não disparou")
	}
	if transcriber.calls != 1 || len(triggered) != 1 || !triggered[0] {
		t.Fatalf("calls=%d triggered=%v", transcriber.calls, triggered)
	}
}

func TestRunDescartaCaudaDaChamada(t *testing.T) {
	silence := make([]byte, 5*640)
	stream := append(silence, speechStream(320, 640, 1)...)
	listener, transcriber := newListener(t, stream, nil)
	wakeDetector := newFakeWake(5 * 640)
	listener.Wake = wakeDetector
	listener.WakeTrim = 200 * time.Millisecond // 10 frames de 20 ms
	if err := listener.Run(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if !wakeDetector.fired || transcriber.calls != 1 {
		t.Fatalf("fired=%v calls=%d, esperava true/1", wakeDetector.fired, transcriber.calls)
	}
}

func TestIsNonSpeech(t *testing.T) {
	for _, s := range []string{"", "[MÚSICA DE FUNDO]", "(música)", "[BLANK_AUDIO]", "*aplausos*"} {
		if !isNonSpeech(s) {
			t.Errorf("%q deveria ser ruído", s)
		}
	}
	for _, s := range []string{"que dia é hoje", "abra [isso] agora", "(a) e (b)"} {
		if isNonSpeech(s) {
			t.Errorf("%q não deveria ser ruído", s)
		}
	}
}
