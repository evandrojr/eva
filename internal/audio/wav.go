package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const maxWAVData = 256 << 20 // 256 MiB

// WriteWAV grava amostras em um arquivo WAV PCM de 16 bits.
func WriteWAV(w io.Writer, samples []int16, sampleRate, channels int) error {
	if sampleRate <= 0 || channels <= 0 {
		return fmt.Errorf("sample_rate e channels devem ser positivos")
	}
	data := BytesFromSamples(samples)
	byteRate := uint32(sampleRate * channels * 2)
	blockAlign := uint16(channels * 2)

	var header bytes.Buffer
	writeString := func(s string) { header.WriteString(s) }
	writeString("RIFF")
	_ = binary.Write(&header, binary.LittleEndian, uint32(36+len(data)))
	writeString("WAVE")
	writeString("fmt ")
	_ = binary.Write(&header, binary.LittleEndian, uint32(16)) // tamanho do fmt
	_ = binary.Write(&header, binary.LittleEndian, uint16(1))  // PCM
	_ = binary.Write(&header, binary.LittleEndian, uint16(channels))
	_ = binary.Write(&header, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(&header, binary.LittleEndian, byteRate)
	_ = binary.Write(&header, binary.LittleEndian, blockAlign)
	_ = binary.Write(&header, binary.LittleEndian, uint16(16))
	writeString("data")
	_ = binary.Write(&header, binary.LittleEndian, uint32(len(data)))

	if _, err := w.Write(header.Bytes()); err != nil {
		return err
	}
	_, err := w.Write(data)
	return err
}

// ReadWAV lê um arquivo WAV PCM de 16 bits e devolve amostras, sample rate e canais.
func ReadWAV(r io.Reader) (samples []int16, sampleRate, channels int, err error) {
	var riff [12]byte
	if _, err = io.ReadFull(r, riff[:]); err != nil {
		return nil, 0, 0, fmt.Errorf("ler cabeçalho RIFF: %w", err)
	}
	if string(riff[0:4]) != "RIFF" || string(riff[8:12]) != "WAVE" {
		return nil, 0, 0, errors.New("arquivo não é WAV RIFF")
	}

	var fmtChunk, dataChunk []byte
	for {
		var chunk [8]byte
		if _, err = io.ReadFull(r, chunk[:]); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, 0, 0, fmt.Errorf("ler bloco WAV: %w", err)
		}
		size := binary.LittleEndian.Uint32(chunk[4:8])
		if size > maxWAVData {
			return nil, 0, 0, fmt.Errorf("bloco WAV muito grande: %d bytes", size)
		}
		id := string(chunk[0:4])
		payload := make([]byte, size)
		if _, err = io.ReadFull(r, payload); err != nil {
			return nil, 0, 0, fmt.Errorf("ler bloco %q: %w", id, err)
		}
		switch id {
		case "fmt ":
			fmtChunk = payload
		case "data":
			dataChunk = payload
		}
		if size%2 != 0 {
			if _, err = io.CopyN(io.Discard, r, 1); err != nil {
				return nil, 0, 0, fmt.Errorf("ler byte de padding WAV: %w", err)
			}
		}
	}

	if len(fmtChunk) < 16 {
		return nil, 0, 0, errors.New("WAV sem bloco fmt válido")
	}
	if binary.LittleEndian.Uint16(fmtChunk[0:2]) != 1 {
		return nil, 0, 0, errors.New("WAV não PCM não suportado")
	}
	channels = int(binary.LittleEndian.Uint16(fmtChunk[2:4]))
	bits := int(binary.LittleEndian.Uint16(fmtChunk[14:16]))
	rate := int(binary.LittleEndian.Uint32(fmtChunk[4:8]))
	if bits != 16 {
		return nil, 0, 0, fmt.Errorf("WAV com %d bits não suportado (use 16)", bits)
	}
	if channels <= 0 || rate <= 0 {
		return nil, 0, 0, errors.New("WAV com canais ou sample rate inválidos")
	}
	if dataChunk == nil {
		return nil, 0, 0, errors.New("WAV sem bloco data")
	}
	return SamplesFromBytes(dataChunk), rate, channels, nil
}
