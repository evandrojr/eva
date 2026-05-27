package server

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

type TTSProvider string

const (
	TTSNative     TTSProvider = "native"
	TTSSupertonic TTSProvider = "supertonic"
	TTSHTGo       TTSProvider = "htgo-tts"
)

type TTSRequest struct {
	Text     string `json:"text"`
	Voice    string `json:"voice"`
	Lang     string `json:"lang"`
	Provider string `json:"provider"`
}

func Synthesize(req TTSRequest) ([]byte, string, error) {
	switch TTSProvider(req.Provider) {
	case TTSSupertonic:
		data, err := SynthesizeSupertonic(req)
		return data, "audio/wav", err
	case TTSHTGo:
		data, err := SynthesizeGoogleTTS(req)
		return data, "audio/mpeg", err
	default:
		return nil, "", fmt.Errorf("unknown TTS provider: %s", req.Provider)
	}
}

// ── Supertonic (CLI) ──────────────────────────────────────────────────────

var (
	supertonicMu      sync.Mutex
	supertonicPath    string
	supertonicChecked sync.Once
)

func findSupertonic() string {
	supertonicChecked.Do(func() {
		p, err := exec.LookPath("supertonic")
		if err != nil {
			log.Println("[TTS] supertonic CLI not found in PATH")
			return
		}
		supertonicPath = p
		log.Printf("[TTS] supertonic found at %s", supertonicPath)
	})
	return supertonicPath
}

func SynthesizeSupertonic(req TTSRequest) ([]byte, error) {
	if findSupertonic() == "" {
		return nil, fmt.Errorf("supertonic CLI not installed — run: pip install supertonic")
	}

	tmpDir, err := os.MkdirTemp("", "eva-tts-*")
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	outPath := filepath.Join(tmpDir, "output.wav")

	voice := req.Voice
	if voice == "" {
		voice = "M1"
	}
	lang := req.Lang
	if lang == "" {
		lang = "pt"
	}

	supertonicMu.Lock()
	defer supertonicMu.Unlock()

	args := []string{"tts", "-o", outPath, "--lang", lang, "--voice", voice, "--max-chunk-length", "80", req.Text}

	log.Printf("[TTS] Executing: supertonic %v", args)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, supertonicPath, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		log.Printf("[TTS] supertonic error: %v\nstderr: %s", err, stderr.String())
		return nil, fmt.Errorf("supertonic synthesis failed: %w\n%s", err, stderr.String())
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		return nil, fmt.Errorf("read output wav: %w", err)
	}

	return data, nil
}

// ── Google Translate TTS (implementação própria, sem dependências CGo) ────

var googleTTSLang = map[string]string{
	"pt": "pt",
	"en": "en",
	"es": "es",
	"fr": "fr",
	"de": "de",
	"it": "it",
	"ja": "ja",
	"ko": "ko",
	"zh": "zh-CN",
	"ru": "ru",
	"ar": "ar",
	"nl": "nl",
	"pl": "pl",
}

func SynthesizeGoogleTTS(req TTSRequest) ([]byte, error) {
	lang := req.Lang
	if lang == "" {
		lang = "pt"
	}
	if _, ok := googleTTSLang[lang]; !ok {
		lang = "pt"
	}

	text := []rune(req.Text)
	if len(text) == 0 {
		return nil, fmt.Errorf("text is empty")
	}

	chunkSize := 200
	var buf bytes.Buffer

	for i := 0; i < len(text); i += chunkSize {
		end := i + chunkSize
		if end > len(text) {
			end = len(text)
		}
		chunk := string(text[i:end])

		u := fmt.Sprintf(
			"http://translate.google.com/translate_tts?ie=UTF-8&total=1&idx=0&textlen=%d&client=tw-ob&q=%s&tl=%s",
			len(chunk), url.QueryEscape(chunk), lang,
		)

		resp, err := http.Get(u)
		if err != nil {
			return nil, fmt.Errorf("google TTS request failed: %w", err)
		}

		_, err = io.Copy(&buf, resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("read google TTS response: %w", err)
		}
	}

	return buf.Bytes(), nil
}
