package audio

import (
	"bytes"
	"context"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestWAVRoundTrip(t *testing.T) {
	samples := []int16{0, 100, -100, 32767, -32768, 1234}
	var buf bytes.Buffer
	if err := WriteWAV(&buf, samples, 16000, 1); err != nil {
		t.Fatal(err)
	}
	got, rate, channels, err := ReadWAV(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if rate != 16000 || channels != 1 {
		t.Errorf("rate/channels = %d/%d", rate, channels)
	}
	if !reflect.DeepEqual(got, samples) {
		t.Errorf("samples = %v, want %v", got, samples)
	}
}

func TestReadWAVRejectsNonWAV(t *testing.T) {
	if _, _, _, err := ReadWAV(bytes.NewReader([]byte("não é wav"))); err == nil {
		t.Fatal("esperava erro")
	}
}

func TestWriteWAVRejectsInvalidFormat(t *testing.T) {
	if err := WriteWAV(&bytes.Buffer{}, []int16{1}, 0, 1); err == nil {
		t.Fatal("esperava erro para sample rate inválido")
	}
}

func tone(rms float64, frames, frameSamples int) []byte {
	amplitude := rms * math.Sqrt2 * 32767
	out := make([]byte, 0, frames*frameSamples*2)
	index := 0
	for f := 0; f < frames; f++ {
		for i := 0; i < frameSamples; i++ {
			value := int16(amplitude * math.Sin(2*math.Pi*float64(index)/16))
			out = append(out, byte(value), byte(value>>8))
			index++
		}
	}
	return out
}

func TestDetectorFindsUtterance(t *testing.T) {
	format := DefaultFormat()
	cfg := DefaultVADConfig()
	detector, err := NewDetector(format, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	frame := detector.frameSamples
	var stream []byte
	stream = append(stream, tone(0.001, 5, frame)...)
	stream = append(stream, tone(0.08, 5, frame)...) // fala curta: descartada
	stream = append(stream, tone(0.001, 30, frame)...)
	stream = append(stream, tone(0.08, 25, frame)...) // fala longa: mantida
	stream = append(stream, tone(0.001, 30, frame)...)

	var found []Utterance
	for offset := 0; offset+detector.FrameBytes() <= len(stream); offset += detector.FrameBytes() {
		found = append(found, detector.Process(stream[offset:offset+detector.FrameBytes()])...)
	}
	found = append(found, detector.Flush()...)

	if len(found) != 1 {
		t.Fatalf("utterances = %d, want 1", len(found))
	}
	if found[0].Duration < 450*1e6 || found[0].Duration > 550*1e6 {
		t.Errorf("duração = %v, want ~500ms", found[0].Duration)
	}
	if len(found[0].PCM) == 0 {
		t.Error("PCM vazio")
	}
}

func TestDetectorFlushPendingSpeech(t *testing.T) {
	detector, err := NewDetector(DefaultFormat(), DefaultVADConfig(), nil)
	if err != nil {
		t.Fatal(err)
	}
	frame := detector.frameSamples
	stream := tone(0.08, 20, frame)
	for offset := 0; offset+detector.FrameBytes() <= len(stream); offset += detector.FrameBytes() {
		if got := detector.Process(stream[offset : offset+detector.FrameBytes()]); len(got) != 0 {
			t.Fatalf("fala terminou antes do fim do fluxo: %v", got)
		}
	}
	found := detector.Flush()
	if len(found) != 1 {
		t.Fatalf("flush = %d utterances, want 1", len(found))
	}
	if len(found[0].PCM) != 20*frame {
		t.Errorf("amostras = %d, want %d", len(found[0].PCM), 20*frame)
	}
}

func TestDetectorRejectsInvalidConfig(t *testing.T) {
	cfg := DefaultVADConfig()
	cfg.EndThreshold = 0.5
	cfg.StartThreshold = 0.1
	if _, err := NewDetector(DefaultFormat(), cfg, nil); err == nil {
		t.Fatal("esperava erro com end_threshold maior que start_threshold")
	}
}

func TestCommandCapture(t *testing.T) {
	raw := BytesFromSamples([]int16{1, 2, 3, -4, 5})
	path := filepath.Join(t.TempDir(), "pcm.raw")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	capture, err := NewCommandCapture(context.Background(), "cat", []string{path}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(capture)
	if err != nil {
		t.Fatal(err)
	}
	if err := capture.Close(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, raw) {
		t.Errorf("captura = %v, want %v", got, raw)
	}
}

func TestCommandCaptureMissingBinary(t *testing.T) {
	if _, err := NewCommandCapture(context.Background(), "comando-que-nao-existe-xyz", nil, nil, nil); err == nil {
		t.Fatal("esperava erro")
	}
}

func TestFileCapture(t *testing.T) {
	path := filepath.Join(t.TempDir(), "voz.wav")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	samples := []int16{10, 20, 30}
	if err := WriteWAV(file, samples, 16000, 1); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	capture, format, err := NewFileCapture(path)
	if err != nil {
		t.Fatal(err)
	}
	defer capture.Close()
	got, err := io.ReadAll(capture)
	if err != nil {
		t.Fatal(err)
	}
	if format.SampleRate != 16000 || format.Channels != 1 {
		t.Errorf("format = %+v", format)
	}
	if !bytes.Equal(got, BytesFromSamples(samples)) {
		t.Errorf("PCM = %v", got)
	}
}

func TestFileCaptureRejectsInvalidWAV(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ruim.wav")
	if err := os.WriteFile(path, []byte("xxx"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := NewFileCapture(path); err == nil {
		t.Fatal("esperava erro")
	}
}

func TestSamplesConversion(t *testing.T) {
	samples := []int16{0, -1, 1, 32767, -32768}
	if got := SamplesFromBytes(BytesFromSamples(samples)); !reflect.DeepEqual(got, samples) {
		t.Errorf("got = %v", got)
	}
}
