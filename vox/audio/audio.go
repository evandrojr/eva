// Package audio contém captura de PCM, decodificação de WAV e detecção de voz.
package audio

import (
	"encoding/binary"
	"fmt"
	"io"
)

// Format descreve o áudio PCM usado pelo pipeline.
type Format struct {
	SampleRate    int
	Channels      int
	BitsPerSample int
}

// DefaultFormat é o formato exigido pelo Voxtype e pelo Whisper: mono, 16 kHz, s16le.
func DefaultFormat() Format {
	return Format{SampleRate: 16000, Channels: 1, BitsPerSample: 16}
}

// Validate verifica se o formato pode ser processado pelos adaptadores de STT.
func (f Format) Validate() error {
	if f.SampleRate <= 0 {
		return fmt.Errorf("sample_rate deve ser maior que zero")
	}
	if f.Channels <= 0 {
		return fmt.Errorf("channels deve ser maior que zero")
	}
	if f.BitsPerSample != 16 {
		return fmt.Errorf("apenas PCM de 16 bits é suportado (recebido %d)", f.BitsPerSample)
	}
	return nil
}

// FrameBytes retorna o tamanho em bytes de um frame com a quantidade de amostras informada.
func (f Format) FrameBytes(samples int) int {
	return samples * f.Channels * f.BitsPerSample / 8
}

// SamplesFromBytes converte PCM little-endian de 16 bits em amostras.
func SamplesFromBytes(data []byte) []int16 {
	samples := make([]int16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		samples = append(samples, int16(binary.LittleEndian.Uint16(data[i:i+2])))
	}
	return samples
}

// BytesFromSamples converte amostras em PCM little-endian de 16 bits.
func BytesFromSamples(samples []int16) []byte {
	out := make([]byte, len(samples)*2)
	for i, s := range samples {
		binary.LittleEndian.PutUint16(out[i*2:], uint16(s))
	}
	return out
}

// Capture é uma fonte contínua de PCM. A interface io.Reader permite usar
// arquivos, processos externos ou dispositivos como origem.
type Capture interface {
	io.Reader
	Close() error
}
