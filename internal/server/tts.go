package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type TTSProvider string

const (
	TTSNative     TTSProvider = "native"
	TTSSupertonic TTSProvider = "supertonic"
	TTSHTGo       TTSProvider = "htgo-tts"
	TTSPiper      TTSProvider = "piper"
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
	case TTSPiper:
		data, err := SynthesizePiper(req)
		return data, "audio/wav", err
	default:
		return nil, "", fmt.Errorf("unknown TTS provider: %s", req.Provider)
	}
}

// ── Supertonic ─────────────────────────────────────────────────────────────
// Prefere o servidor local `supertonic serve` (modelo quente em memória,
// gerenciado pelo systemd), com fallback para o CLI one-shot.

const supertonicServeURL = "http://127.0.0.1:7788/v1/tts"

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

	voice := req.Voice
	if voice == "" {
		voice = "M1"
	}
	lang := req.Lang
	if lang == "" {
		lang = "pt"
	}

	// Servidor com modelo quente é ~3x mais rápido (não paga load do modelo
	// nem startup do Python a cada chamada).
	if data, err := synthSupertonicServe(voice, lang, req.Text); err == nil {
		return data, nil
	} else {
		log.Printf("[TTS] serve indisponível, usando CLI: %v", err)
	}
	return synthSupertonicCLI(voice, lang, req.Text)
}

func synthSupertonicServe(voice, lang, text string) ([]byte, error) {
	body, err := json.Marshal(map[string]any{
		"text":             text,
		"voice":            voice,
		"lang":             lang,
		"max_chunk_length": 80,
		"response_format":  "wav",
	})
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, "POST", supertonicServeURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("serve retornou %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return io.ReadAll(resp.Body)
}

func synthSupertonicCLI(voice, lang, text string) ([]byte, error) {
	tmpDir, err := os.MkdirTemp("", "eva-tts-*")
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	outPath := filepath.Join(tmpDir, "output.wav")

	supertonicMu.Lock()
	defer supertonicMu.Unlock()

	args := []string{"tts", "-o", outPath, "--lang", lang, "--voice", voice, "--max-chunk-length", "80", text}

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

// ── Piper (voz neural pt-BR local, sidecar portado da Bonequinha) ──────────

// Caminhos do sidecar Piper. Os padrões apontam para a instalação da
// Bonequinha (~/.local/share/bonequinha/python); startVoice pode
// sobrescrevê-los via chaves voice_piper_* do ~/.eva/config.json.
// Speed/pause padrão = a fala da Bonequinha (lenta e pausada, pedido
// do usuário em 2026-12-19): speed <1 estica os fonemas via
// length_scale do Piper; pause insere silêncio real entre frases.
var (
	piperMu     sync.Mutex
	PiperPython string
	PiperScript string
	PiperModels string
	PiperSpeed  = 0.85
	PiperPause  = 0.5
)

// findPiper resolve os caminhos padrão do sidecar (python, script, modelos).
// Devolve strings vazias quando a instalação da Bonequinha não existe.
func findPiper() (python, script, models string) {
	python, script, models = PiperPython, PiperScript, PiperModels
	if python != "" && script != "" && models != "" {
		return
	}
	home, _ := os.UserHomeDir()
	base := filepath.Join(home, ".local", "share", "bonequinha", "python")
	if python == "" {
		python = filepath.Join(base, ".venv", "bin", "python")
	}
	if script == "" {
		script = filepath.Join(base, "tts_sidecar.py")
	}
	if models == "" {
		models = filepath.Join(base, "models")
	}
	if _, err := os.Stat(script); err != nil {
		return "", "", ""
	}
	return python, script, models
}

// piperModelPath escolhe o modelo .onnx pela voz pedida ("cadu" masculina,
// padrão "dii" feminina) dentro do diretório de modelos.
func piperModelPath(modelsDir, voice string) (string, error) {
	name := "pt_BR-dii.onnx"
	if strings.Contains(strings.ToLower(voice), "cadu") {
		name = "pt_BR-cadu-medium.onnx"
	}
	path := filepath.Join(modelsDir, name)
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("modelo Piper não encontrado: %s", path)
	}
	return path, nil
}

// SynthesizePiper gera um WAV pt-BR offline chamando o sidecar da Bonequinha.
func SynthesizePiper(req TTSRequest) ([]byte, error) {
	if strings.TrimSpace(req.Text) == "" {
		return nil, fmt.Errorf("text is empty")
	}
	python, script, models := findPiper()
	if script == "" {
		return nil, fmt.Errorf("piper sidecar não encontrado (instale a Bonequinha ou configure voice_piper_*)")
	}
	model, err := piperModelPath(models, req.Voice)
	if err != nil {
		return nil, err
	}

	piperMu.Lock()
	defer piperMu.Unlock()

	tmpDir, err := os.MkdirTemp("", "eva-piper-*")
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)
	outPath := filepath.Join(tmpDir, "output.wav")

	speed, pause := PiperSpeed, PiperPause
	if speed <= 0 {
		speed = 1
	}
	if pause < 0 {
		pause = 0
	}
	cmd := exec.Command(python, script,
		"--model", model,
		"--output", outPath,
		"--speed", fmt.Sprintf("%.2f", speed),
		"--pause", fmt.Sprintf("%.2f", pause),
		"--", req.Text)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("piper sidecar: %w: %s", err, strings.TrimSpace(string(out)))
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		return nil, fmt.Errorf("read piper output: %w", err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("piper gerou áudio vazio")
	}
	return data, nil
}
