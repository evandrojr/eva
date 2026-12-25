package server

// Telegram do pedido de ajuda: envio (texto, voz) ao Júnior e leitura da
// resposta dele (texto ou áudio). O token e o Júnior vêm do telegram.json.

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"time"

	"github.com/eva/agent/internal/help"
	"github.com/eva/agent/internal/telegram"
	"github.com/evandrojr/vox/stt"
)

type tgSender interface {
	SendMessage(chatID int64, text string) error
	SendVoice(chatID int64, filename string, ogg []byte, durationSec int, caption string) error
	SendDocument(chatID int64, filename string, data []byte, caption string) error
}

type tgDownloader interface {
	DownloadFile(fileID string) ([]byte, error)
}

// defaultTelegramSender usa o token do telegram.json e o chat do Júnior
// (help.json telegram_chat_id ou o primeiro de allowed_users).
func defaultTelegramSender(cfg help.Config) (tgSender, int64) {
	tc := loadTelegramConfig()
	chat := cfg.TelegramChatID
	if chat == 0 && len(tc.AllowedUsers) > 0 {
		chat = tc.AllowedUsers[0]
	}
	token := tc.Token
	if cfg.TelegramToken != "" {
		token = cfg.TelegramToken
	}
	if token == "" || chat == 0 {
		return nil, 0
	}
	return telegram.New(token, nil), chat
}

// telegramHelpInterceptor liga o bot ao pedido de ajuda.
func telegramHelpInterceptor(msg *telegram.TGMessage) bool {
	if theDevice != nil {
		theDevice.Touch()
	}
	return theHelp.onTelegram(msg)
}

func runPipe(timeout time.Duration, in []byte, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, name, args...)
	c.Stdin = bytes.NewReader(in)
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	if err := c.Run(); err != nil {
		return nil, fmt.Errorf("%s: %w: %s", name, err, tailString(errb.String(), 200))
	}
	return out.Bytes(), nil
}

func tailString(s string, n int) string {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}

// encodeOggOpus converte PCM mono 16 bits em ogg/opus (ffmpeg ou opusenc).
func encodeOggOpus(pcm []int16, rate int) ([]byte, error) {
	if len(pcm) == 0 || rate <= 0 {
		return nil, fmt.Errorf("sem áudio")
	}
	raw := make([]byte, 0, len(pcm)*2)
	for _, v := range pcm {
		raw = binary.LittleEndian.AppendUint16(raw, uint16(v))
	}
	r := fmt.Sprint(rate)
	if hasCmd("ffmpeg") {
		return runPipe(time.Minute, raw, "ffmpeg", "-v", "error", "-f", "s16le", "-ar", r, "-ac", "1", "-i", "pipe:0",
			"-c:a", "libopus", "-b:a", "24k", "-application", "voip", "-f", "ogg", "pipe:1")
	}
	if hasCmd("opusenc") {
		return runPipe(time.Minute, raw, "opusenc", "--quiet", "--raw", "--raw-rate", r, "--raw-chan", "1", "-", "-")
	}
	return nil, fmt.Errorf("nem ffmpeg nem opusenc instalados")
}

// transcribeOgg decodifica ogg/opus (ffmpeg) e transcreve com o mesmo STT da voz.
func transcribeOgg(ogg []byte) (string, error) {
	if !hasCmd("ffmpeg") {
		return "", fmt.Errorf("ffmpeg não instalado")
	}
	raw, err := runPipe(time.Minute, ogg, "ffmpeg", "-v", "error", "-i", "pipe:0", "-f", "s16le", "-ar", "16000", "-ac", "1", "pipe:1")
	if err != nil {
		return "", err
	}
	pcm := make([]int16, len(raw)/2)
	for i := range pcm {
		pcm[i] = int16(binary.LittleEndian.Uint16(raw[2*i:]))
	}
	s := loadVoiceSettings()
	lg := slog.New(slog.NewTextHandler(io.Discard, nil))
	tr, err := stt.NewVoxtype(stt.VoxtypeConfig{
		Binary: s.STTBinary, Language: s.STTLanguage, Engine: s.STTEngine, Model: s.STTModel, Threads: s.STTThreads,
	}, lg)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	return tr.Transcribe(ctx, stt.Audio{PCM: pcm, SampleRate: 16000})
}
