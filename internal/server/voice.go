package server

// Ouvido do EVA: wake word + VAD + STT (pacotes portados da Bonequinha)
// alimentando o agente, com a resposta falada via TTS local (Piper pt-BR,
// fallback supertonic). O ouvinte liga junto com o servidor web e é
// religado automaticamente se a captura cair (ex.: PipeWire reiniciado).
//
// Configuração em ~/.eva/config.json, chaves flat "voice_*" (todas
// opcionais — os padrões abaixo casam com a instalação da Bonequinha):
//
//	voice_enabled            bool   (padrão true)
//	voice_wake_word          string ("hey_jarvis" — a Bonequinha usa "alexa";
//	                                palavras diferentes evitam resposta dupla)
//	voice_wake_words         []string (nomes extras aceitos além de
//	                                voice_wake_word, p.ex. "eva" registrado em
//	                                ~/.eva/wake.json com modelo próprio)
//	voice_followup_ms        int    (8000 — depois de um "não entendi", escuta
//	                                a repetição sem exigir a palavra de chamada)
//	voice_wake_python        string (~/.local/share/bonequinha/python/.venv/bin/python)
//	voice_wake_script        string (~/.local/share/bonequinha/python/wake_sidecar.py)
//	voice_wake_threshold     float  (0.5)
//	voice_wake_vad_threshold float  (0.5)
//	voice_wake_hold_ms       int    (1000)
//	voice_wake_trim_ms       int    (150)
//	voice_stt_binary         string (/usr/lib/voxtype/voxtype-onnx-avx2)
//	voice_stt_engine         string ("parakeet"; use "transcribe-cpp" para o
//	                               sidecar ggml do ditado do Orca, que roda em
//	                               CPUs sem AVX — padrão do binário vira
//	                               ~/.local/share/eva-speech/eva-stt e do
//	                               modelo o gguf em ~/.config/orca/speech-models)
//	voice_stt_model          string (~/.local/share/voxtype/models/parakeet-tdt-0.6b-v3-int8)
//	voice_stt_threads        int    (8)
//	voice_stt_language       string ("pt-BR")
//	voice_capture_binary     string ("pw-record")
//	voice_capture_args       []string (pw-record 16 kHz mono s16 raw)
//	voice_vad_frame_ms       int    (20)
//	voice_vad_start          float  (0.12)
//	voice_vad_end            float  (0.05)
//	voice_vad_silence_ms     int    (400)
//	voice_vad_min_speech_ms  int    (250)
//	voice_vad_max_speech_ms  int    (8000)
//	voice_play_binary        string ("pw-play")
//	voice_play_args          []string (["-"])
//	voice_volume             float  (1.0)
//	voice_piper_python       string (caminho do python do sidecar Piper)
//	voice_piper_script       string (caminho do tts_sidecar.py)
//	voice_piper_models       string (diretório dos modelos .onnx)
//	voice_piper_voice        string ("dii")
//	voice_piper_speed        float  (0.85 — fala lenta da Bonequinha)
//	voice_piper_pause        float  (0.5 s de silêncio entre frases)

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/eva/agent/internal/agent"
	"github.com/evandrojr/vox/audio"
	"github.com/evandrojr/vox/audioout"
	"github.com/evandrojr/vox/listener"
	"github.com/evandrojr/vox/stt"
	"github.com/evandrojr/vox/wake"
)

// voiceSessionID é a sessão do agente compartilhada pelo ouvido. A mesma
// conversa fica visível na UI web (arquivo ~/.eva/conversations/voz.json).
const voiceSessionID = "voz"

type voiceSettings struct {
	Enabled bool

	WakeWord         string
	WakeWords        []string
	WakePython       string
	WakeScript       string
	WakeThreshold    float64
	WakeVADThreshold float64
	WakeHoldMS       int
	WakeTrimMS       int
	FollowUpMS       int

	STTBinary   string
	STTEngine   string
	STTModel    string
	STTThreads  int
	STTLanguage string

	CaptureBinary string
	CaptureArgs   []string

	VADFrameMS     int
	VADStart       float64
	VADEnd         float64
	VADSilenceMS   int
	VADMinSpeechMS int
	VADMaxSpeechMS int

	PlayBinary string
	PlayArgs   []string
	Volume     float64

	PiperPython string
	PiperScript string
	PiperModels string
	PiperVoice  string
	PiperSpeed  float64
	PiperPause  float64
}

func defaultVoiceSettings() voiceSettings {
	home, _ := os.UserHomeDir()
	bonequinha := filepath.Join(home, ".local", "share", "bonequinha", "python")
	return voiceSettings{
		Enabled: true,
		// "hey_jarvis" é um dos modelos pré-treinados do openWakeWord.
		// A Bonequinha usa "alexa" — palavras diferentes evitam que as
		// duas apps respondam à mesma chamada quando rodam juntas.
		WakeWord:         "hey_jarvis",
		WakePython:       filepath.Join(bonequinha, ".venv", "bin", "python"),
		WakeScript:       filepath.Join(bonequinha, "wake_sidecar.py"),
		WakeThreshold:    0.5,
		WakeVADThreshold: 0.5,
		WakeHoldMS:       1000,
		WakeTrimMS:       150,
		FollowUpMS:       8000,
		STTBinary:        "/usr/lib/voxtype/voxtype-onnx-avx2",
		STTEngine:        "parakeet",
		STTModel:         filepath.Join(home, ".local", "share", "voxtype", "models", "parakeet-tdt-0.6b-v3-int8"),
		STTThreads:       8,
		STTLanguage:      "pt-BR",
		CaptureBinary:    "pw-record",
		CaptureArgs:      []string{"--rate", "16000", "--channels", "1", "--format", "s16", "--raw", "-"},
		VADFrameMS:       20,
		VADStart:         0.12,
		VADEnd:           0.05,
		VADSilenceMS:     400,
		VADMinSpeechMS:   250,
		VADMaxSpeechMS:   8000,
		PlayBinary:       "pw-play",
		PlayArgs:         []string{"-"},
		Volume:           1,
		PiperVoice:       "dii",
		PiperSpeed:       0.85, // fala lenta e pausada da Bonequinha
		PiperPause:       0.5,
	}
}

// loadVoiceSettings lê as chaves voice_* do ~/.eva/config.json sobre os
// padrões. Também propaga os caminhos do Piper para os globais do tts.go.
func loadVoiceSettings() voiceSettings {
	s := defaultVoiceSettings()
	home, _ := os.UserHomeDir()
	data, err := os.ReadFile(filepath.Join(home, ".eva", "config.json"))
	if err != nil {
		return s
	}
	var raw map[string]any
	if json.Unmarshal(data, &raw) != nil {
		return s
	}
	str := func(key string, dst *string) {
		if v, ok := raw[key].(string); ok && strings.TrimSpace(v) != "" {
			*dst = v
		}
	}
	num := func(key string, dst *float64) {
		if v, ok := raw[key].(float64); ok {
			*dst = v
		}
	}
	integer := func(key string, dst *int) {
		if v, ok := raw[key].(float64); ok && v > 0 {
			*dst = int(v)
		}
	}
	strList := func(key string, dst *[]string) {
		v, ok := raw[key].([]any)
		if !ok {
			return
		}
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		if len(out) > 0 {
			*dst = out
		}
	}
	boolFrom := func(key string, dst *bool) {
		if v, ok := raw[key].(bool); ok {
			*dst = v
		}
	}

	boolFrom("voice_enabled", &s.Enabled)
	str("voice_wake_word", &s.WakeWord)
	strList("voice_wake_words", &s.WakeWords)
	str("voice_wake_python", &s.WakePython)
	str("voice_wake_script", &s.WakeScript)
	num("voice_wake_threshold", &s.WakeThreshold)
	num("voice_wake_vad_threshold", &s.WakeVADThreshold)
	integer("voice_wake_hold_ms", &s.WakeHoldMS)
	integer("voice_wake_trim_ms", &s.WakeTrimMS)
	integer("voice_followup_ms", &s.FollowUpMS)
	str("voice_stt_binary", &s.STTBinary)
	str("voice_stt_engine", &s.STTEngine)
	str("voice_stt_model", &s.STTModel)
	integer("voice_stt_threads", &s.STTThreads)
	str("voice_stt_language", &s.STTLanguage)
	str("voice_capture_binary", &s.CaptureBinary)
	strList("voice_capture_args", &s.CaptureArgs)
	integer("voice_vad_frame_ms", &s.VADFrameMS)
	num("voice_vad_start", &s.VADStart)
	num("voice_vad_end", &s.VADEnd)
	integer("voice_vad_silence_ms", &s.VADSilenceMS)
	integer("voice_vad_min_speech_ms", &s.VADMinSpeechMS)
	integer("voice_vad_max_speech_ms", &s.VADMaxSpeechMS)
	str("voice_play_binary", &s.PlayBinary)
	strList("voice_play_args", &s.PlayArgs)
	num("voice_volume", &s.Volume)
	str("voice_piper_python", &s.PiperPython)
	str("voice_piper_script", &s.PiperScript)
	str("voice_piper_models", &s.PiperModels)
	str("voice_piper_voice", &s.PiperVoice)
	num("voice_piper_speed", &s.PiperSpeed)
	num("voice_piper_pause", &s.PiperPause)

	// Engine "transcribe-cpp" (ggml, o mesmo do ditado do Orca; não exige
	// AVX): quando binário/modelo ainda são os padrões do voxtype, cai nos
	// caminhos do sidecar e do modelo gguf baixado pelo Orca.
	if strings.EqualFold(strings.TrimSpace(s.STTEngine), "transcribe-cpp") {
		d := defaultVoiceSettings()
		if s.STTBinary == d.STTBinary {
			s.STTBinary = filepath.Join(home, ".local", "share", "eva-speech", "eva-stt")
		}
		if s.STTModel == d.STTModel {
			s.STTModel = filepath.Join(home, ".config", "orca", "speech-models",
				"parakeet-tdt-0.6b-v3-int8", "parakeet-tdt-0.6b-v3-Q8_0.gguf")
		}
	}

	// Repassa os caminhos configurados para o provider Piper do tts.go.
	if s.PiperPython != "" {
		PiperPython = s.PiperPython
	}
	if s.PiperScript != "" {
		PiperScript = s.PiperScript
	}
	if s.PiperModels != "" {
		PiperModels = s.PiperModels
	}
	if s.PiperSpeed > 0 {
		PiperSpeed = s.PiperSpeed
	}
	if s.PiperPause >= 0 {
		PiperPause = s.PiperPause
	}
	return s
}

// check verifica se as dependências do pipeline existem; retorna uma
// descrição do problema ("" quando está tudo pronto).
func (s voiceSettings) check() string {
	if _, err := exec.LookPath(s.CaptureBinary); err != nil {
		return fmt.Sprintf("comando de captura %q não encontrado no PATH", s.CaptureBinary)
	}
	if _, err := exec.LookPath(s.PlayBinary); err != nil {
		return fmt.Sprintf("comando de reprodução %q não encontrado no PATH", s.PlayBinary)
	}
	if _, err := os.Stat(s.WakeScript); err != nil {
		return fmt.Sprintf("sidecar de wake word não encontrado: %s", s.WakeScript)
	}
	if _, err := os.Stat(s.WakePython); err != nil {
		return fmt.Sprintf("python do sidecar de wake word não encontrado: %s", s.WakePython)
	}
	if _, err := os.Stat(s.STTBinary); err != nil {
		return fmt.Sprintf("binário STT não encontrado: %s", s.STTBinary)
	}
	if _, err := os.Stat(s.STTModel); err != nil {
		return fmt.Sprintf("modelo STT não encontrado: %s", s.STTModel)
	}
	return ""
}

var (
	voiceMu sync.Mutex // serializa as falas transcritas (agente + TTS)

	// Geração do pipeline: spawnVoice compara a configuração atual com a
	// em vigor e reinicia o ouvido quando algo muda (hot-reload do
	// watchConfig) ou quando voice_enabled desliga.
	voiceRunMu  sync.Mutex
	voiceCur    *voiceSettings
	voiceCancel context.CancelFunc

	voicePlayerMu sync.Mutex
	voicePlayer   *audioout.CommandPlayer
)

// startVoice liga o ouvido do EVA. Chamado em goroutine pelo servidor web;
// se algo essencial faltar, apenas loga e devolve (o servidor segue).
func startVoice() {
	spawnVoice()
}

// spawnVoice (re)configura o ouvido: compara as settings carregadas com as
// da geração corrente e, se mudaram, cancela o pipeline antigo e sobe um
// novo. Barato o suficiente para rodar a cada ciclo do watchConfig.
func spawnVoice() {
	settings := loadVoiceSettings()

	voiceRunMu.Lock()
	defer voiceRunMu.Unlock()
	if voiceCur != nil && reflect.DeepEqual(*voiceCur, settings) {
		return
	}
	if voiceCancel != nil {
		log.Printf("[VOICE] configuração mudou; reiniciando o ouvido")
		voiceCancel()
	}
	voiceCur = &settings

	// Player segue as settings vigentes; recria lazily no próximo uso.
	voicePlayerMu.Lock()
	voicePlayer = nil
	voicePlayerMu.Unlock()

	if !settings.Enabled {
		voiceCancel = nil
		log.Printf("[VOICE] desabilitado (voice_enabled=false)")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	voiceCancel = cancel
	go voiceLoop(ctx, settings)
}

// voiceLoop mantém o pipeline no ar com backoff (2s → 30s) até o contexto
// ser cancelado (troca de configuração ou fim do servidor).
func voiceLoop(ctx context.Context, settings voiceSettings) {
	if problem := settings.check(); problem != "" {
		log.Printf("[VOICE] ouvido desligado: %s", problem)
		return
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	backoff := 2 * time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err := runVoicePipeline(ctx, settings, logger)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Printf("[VOICE] pipeline terminou: %v", err)
		}
		if time.Since(started) > time.Minute {
			backoff = 2 * time.Second // rodou bem; reinicia sem castigo
		}
		log.Printf("[VOICE] reiniciando em %s", backoff)
		select {
		case <-time.After(backoff):
		case <-ctx.Done():
			return
		}
		if backoff < 30*time.Second {
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
		}
	}
}

// currentVoicePlayer devolve o player global, criando-o lazily com as
// settings dadas.
func currentVoicePlayer(s voiceSettings) *audioout.CommandPlayer {
	voicePlayerMu.Lock()
	defer voicePlayerMu.Unlock()
	if voicePlayer != nil {
		return voicePlayer
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	p, err := audioout.NewCommandPlayer(audioout.CommandPlayerConfig{
		Binary: s.PlayBinary,
		Args:   s.PlayArgs,
		Volume: s.Volume,
	}, logger)
	if err != nil {
		log.Printf("[VOICE] player indisponível: %v", err)
		return nil
	}
	voicePlayer = p
	return voicePlayer
}

// stopVoicePlayback interrompe a fala em andamento (endpoint /api/voice/stop).
func stopVoicePlayback() {
	voicePlayerMu.Lock()
	p := voicePlayer
	voicePlayerMu.Unlock()
	if p != nil {
		p.Stop()
	}
}

// registerVoiceHandlers registra os endpoints HTTP do ouvido.
func registerVoiceHandlers() {
	http.HandleFunc("/api/voice/stop", func(w http.ResponseWriter, r *http.Request) {
		stopVoicePlayback()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"ok": true})
	})
}

// newTranscriber escolhe o adaptador de STT pelo voice_stt_engine:
// "transcribe-cpp" usa o sidecar ggml (roda em CPUs sem AVX); qualquer
// outro valor ("parakeet", "whisper", vazio) usa o CLI voxtype, como antes.
func newTranscriber(s voiceSettings, logger *slog.Logger) (stt.Transcriber, error) {
	if strings.EqualFold(strings.TrimSpace(s.STTEngine), "transcribe-cpp") {
		return stt.NewTranscribeCpp(stt.TranscribeCppConfig{
			Binary:   s.STTBinary,
			Model:    s.STTModel,
			Language: s.STTLanguage,
		}, logger)
	}
	return stt.NewVoxtype(stt.VoxtypeConfig{
		Binary:   s.STTBinary,
		Language: s.STTLanguage,
		Engine:   s.STTEngine,
		Model:    s.STTModel,
		Threads:  s.STTThreads,
	}, logger)
}

// runVoicePipeline monta capture + VAD + wake + STT e escuta até o contexto
// acabar ou a captura falhar.
func runVoicePipeline(ctx context.Context, s voiceSettings, logger *slog.Logger) error {
	capture, err := audio.NewCommandCapture(ctx, s.CaptureBinary, s.CaptureArgs, nil, logger)
	if err != nil {
		return fmt.Errorf("captura: %w", err)
	}
	detector, err := audio.NewDetector(audio.DefaultFormat(), audio.VADConfig{
		FrameMS:        s.VADFrameMS,
		StartThreshold: s.VADStart,
		EndThreshold:   s.VADEnd,
		MinSilenceMS:   s.VADSilenceMS,
		MinSpeechMS:    s.VADMinSpeechMS,
		MaxSpeechMS:    s.VADMaxSpeechMS,
	}, logger)
	if err != nil {
		capture.Close()
		return fmt.Errorf("vad: %w", err)
	}
	transcriber, err := newTranscriber(s, logger)
	if err != nil {
		capture.Close()
		return fmt.Errorf("stt: %w", err)
	}
	wakeDetector, err := wake.New(wake.Config{
		Word:         s.WakeWord,
		Words:        s.WakeWords,
		Command:      s.WakePython,
		Args:         []string{s.WakeScript},
		Threshold:    s.WakeThreshold,
		VADThreshold: s.WakeVADThreshold,
		HoldMS:       s.WakeHoldMS,
		TrimMS:       s.WakeTrimMS,
	}, logger)
	if err != nil {
		capture.Close()
		return fmt.Errorf("wake: %w", err)
	}

	l := &listener.Listener{
		Capture: capture,
		VAD:     detector,
		STT:     transcriber,
		Handler: handleVoiceUtterance,
		Logger:  logger,
		Wake:    wakeDetector,
		OnWake: func(word string, score float64) {
			log.Printf("[VOICE] chamada detectada: %s (score %.2f)", word, score)
			// Bipe curto de confirmação ("te ouvi") — sem GUI, o ouvido
			// precisa dar feedback sonoro. Em goroutine para não atrasar
			// a captura da fala seguinte.
			theHelp.markWake()
			go playEarcon(s, earconWAV(880, 120, 0.35))
		},
		StayAwake:   theHelp.stayAwake,
		WakeTrim:    time.Duration(s.WakeTrimMS) * time.Millisecond,
		WakeTimeout: 5 * time.Second,
		// Antes, STT vazio/erro só virava log: o dono falava e não recebia
		// resposta nem aviso. Agora leva retorno sonoro e escrito.
		OnTranscribeFail: func(ctx context.Context, reason error, dur time.Duration) bool {
			return handleVoiceMiss(ctx, s, reason, dur)
		},
		FollowUpTimeout: time.Duration(s.FollowUpMS) * time.Millisecond,
	}

	// Diagnóstico opcional (EVA_VOICE_DEBUG=1): loga o pico de RMS por segundo,
	// o estado do VAD e o momento da chamada. Serve para calibrar os limiares do
	// VAD quando a chamada é detectada mas nenhuma fala é transcrita.
	if os.Getenv("EVA_VOICE_DEBUG") != "" {
		var peak float64
		next := time.Now().Add(time.Second)
		l.OnLevel = func(level float64) {
			if level > peak {
				peak = level
			}
			if now := time.Now(); !now.Before(next) {
				log.Printf("[VOICE-DBG] rms pico=%.4f limiar_inicio=%.3f limiar_fim=%.3f vad_ativo=%v",
					peak, s.VADStart, s.VADEnd, detector.Active())
				peak = 0
				next = now.Add(time.Second)
			}
		}
	}
	log.Printf("[VOICE] ouvido ligado: diga %q e fale", s.WakeWord)
	return l.Run(ctx, false)
}

// voiceMessage decide o que fazer com o texto transcrito: com wake word
// configurada, só aceita falas capturadas após a chamada (o texto chega
// integral, sem precisar remover o prefixo); sem wake word, remove um
// prefixo de chamada que o STT porventura tenha transcrito junto. extraWords
// são os nomes de voice_wake_words: valem junto com a palavra principal
// (ex.: "Oi Eva" e "hey jarvis"), inclusive no prefixo transcrito.
func voiceMessage(text, wakeWord string, wakeTriggered bool, extraWords ...string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if wakeWord == "" {
		return text
	}
	if wakeTriggered {
		return text
	}
	// Fala sem chamada: ignora, a menos que comece com uma das palavras de
	// chamada (caso em que o STT a transcreveu junto — remove o prefixo). O
	// nome do modelo pode usar underscore ("hey_jarvis", "oi_eva") enquanto o
	// STT transcreve com espaço ("hey jarvis", "oi eva").
	lower := strings.ToLower(text)
	for _, word := range append([]string{wakeWord}, extraWords...) {
		wakeLower := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(word, "_", " ")))
		if wakeLower == "" {
			continue
		}
		if idx := strings.Index(lower, wakeLower); idx >= 0 && idx <= 1 {
			rest := text[idx+len(wakeLower):]
			return strings.TrimSpace(strings.TrimLeft(rest, ",.:;!?-–— "))
		}
	}
	return ""
}

// handleVoiceUtterance é o Handler do listener: serializa as falas, manda
// para o agente, responde falando e registra na conversa persistida.
func handleVoiceUtterance(ctx context.Context, text string) error {
	voiceMu.Lock()
	defer voiceMu.Unlock()

	settings := loadVoiceSettings()
	msg := voiceMessage(text, settings.WakeWord, listener.WakeTriggered(ctx), settings.WakeWords...)
	if msg == "" {
		return nil
	}
	log.Printf("[VOICE] ouvido: %s", msg)

	// Pedido de ajuda ao filho: regras determinísticas, antes do agente.
	if reply, handled := helpVoiceHook(ctx, msg); handled {
		if reply != "" {
			appendVoiceConversation(msg, reply)
			helpSpeak(reply)
		}
		return nil
	}

	reply := runVoiceAgent(msg)
	appendVoiceConversation(msg, reply)
	speakVoice(speakable(reply, 3), settings)
	return nil
}

// handleVoiceMiss dá retorno ao dono quando o STT não entende a fala (antes
// só um log INFO/WARN aparecia e o EVA ficava em silêncio): registra o motivo
// no log, escreve um aviso na conversa "voz" (visível na Web UI), toca um
// bipe grave de erro e fala "Não entendi, pode repetir?". Devolve true para o
// listener manter a escuta aberta por voice_followup_ms, de modo que a pessoa
// só repita a fala, sem chamar a palavra de chamada de novo.
func handleVoiceMiss(ctx context.Context, s voiceSettings, reason error, dur time.Duration) bool {
	// Ruído/TV que disparou a chamada por engano não deve fazer o EVA falar
	// sozinho: sem chamada de verdade, só registra.
	if s.WakeWord != "" && !listener.WakeTriggered(ctx) {
		log.Printf("[VOICE] fala ignorada (sem chamada): %v", reason)
		return false
	}
	log.Printf("[VOICE] não entendi a fala (%.1fs): %v", dur.Seconds(), reason)

	followUp := s.FollowUpMS > 0
	msg := voiceMissMessage(reason, followUp)
	appendVoiceNotice(msg)
	// Bipe grave duplo = deu errado (o bipe agudo confirma a chamada).
	playEarcon(s, earconWAV(330, 140, 0.3))
	playEarcon(s, earconWAV(262, 180, 0.3))
	speakVoice(msg, s)
	return followUp
}

// voiceMissMessage escolhe a frase dita e escrita quando o STT não entendeu.
// Fala não reconhecida pede repetição; falha de rede/serviço pede nova
// tentativa. Com follow-up ativo, deixa claro que não precisa chamar de novo.
func voiceMissMessage(reason error, followUp bool) string {
	if errors.Is(reason, stt.ErrNoSpeech) {
		if followUp {
			return "Não entendi. Pode repetir, por favor?"
		}
		return "Não entendi o que você disse."
	}
	if followUp {
		return "Tive um problema para ouvir. Pode repetir, por favor?"
	}
	return "Tive um problema para ouvir você. Tente de novo."
}

var voiceNoticeMu sync.Mutex

// appendVoiceNotice escreve um aviso na conversa "voz" no mesmo formato do
// evanotice.py dos wrappers Python, no máximo um a cada 60 s (marca em
// ~/.eva/voice_notice_at, compartilhada com o evanotice).
func appendVoiceNotice(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	voiceNoticeMu.Lock()
	defer voiceNoticeMu.Unlock()
	home, _ := os.UserHomeDir()
	stamp := filepath.Join(home, ".eva", "voice_notice_at")
	if info, err := os.Stat(stamp); err == nil && time.Since(info.ModTime()) < time.Minute {
		return
	}
	path := voiceConversationPath()
	os.MkdirAll(filepath.Dir(path), 0755)
	var msgs []agent.Message
	if data, err := os.ReadFile(path); err == nil {
		json.Unmarshal(data, &msgs)
	}
	msgs = append(msgs, agent.Message{Role: "assistant", Content: "⚠️ " + text})
	if data, err := json.Marshal(msgs); err == nil {
		os.WriteFile(path, data, 0644)
	}
	os.WriteFile(stamp, nil, 0644)
}

// runVoiceAgent espelha o telegramAgentFn: cria/reaproveita o agente da
// sessão "voz" com a configuração salva e devolve a resposta em texto.
func runVoiceAgent(text string) string {
	savedCfg := map[string]any{}
	home, _ := os.UserHomeDir()
	if cfgData, err := os.ReadFile(filepath.Join(home, ".eva", "config.json")); err == nil {
		json.Unmarshal(cfgData, &savedCfg)
	}
	gateway, _ := savedCfg["gateway"].(string)
	model, _ := savedCfg["model"].(string)
	apiKey, _ := savedCfg["llm_api_key"].(string)
	firecrawl, _ := savedCfg["firecrawl"].(string)
	onlyGoalAi := false
	if v, ok := savedCfg["only_goal_on_aigatiator"].(bool); ok {
		onlyGoalAi = v
	}
	maxCtx := 0
	if v, ok := savedCfg["max_context_tokens"].(float64); ok && v > 0 {
		maxCtx = int(v)
	}

	agCfg := agent.Config{
		Yes:                  true,
		PermRead:             true,
		PermWrite:            true,
		PermInternet:         true,
		Gateway:              gateway,
		Model:                model,
		APIKey:               apiKey,
		FirecrawlKey:         firecrawl,
		MaxContextTokens:     maxCtx,
		OnTelegramMsg:        telegramMsgFn(),
		OnlyGoalOnAiGatiator: onlyGoalAi,
	}

	sessionMutex.Lock()
	ag, ok := sessions[voiceSessionID]
	if !ok {
		ag = agent.New(agCfg)
		// Recarrega o histórico persistido (sobrevive a restart do servidor).
		var msgs []agent.Message
		if data, err := os.ReadFile(voiceConversationPath()); err == nil {
			if json.Unmarshal(data, &msgs) == nil && len(msgs) > 0 {
				ag.SetMessages(msgs)
			}
		}
		sessions[voiceSessionID] = ag
	}
	sessionMutex.Unlock()

	if err := ag.Execute(text, false); err != nil {
		log.Printf("[VOICE] erro do agente: %v", err)
		return "Desculpe, tive um problema para processar seu pedido."
	}
	out := strings.TrimSpace(ag.GetOutput())
	if out == "" {
		out = "Pronto."
	}
	return out
}

func voiceConversationPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".eva", "conversations", voiceSessionID+".json")
}

// appendVoiceConversation grava o turno (usuário + resposta) no mesmo
// formato dos outros diálogos do EVA, visível na UI web.
func appendVoiceConversation(userText, reply string) {
	path := voiceConversationPath()
	os.MkdirAll(filepath.Dir(path), 0755)
	var msgs []agent.Message
	if data, err := os.ReadFile(path); err == nil {
		json.Unmarshal(data, &msgs)
	}
	msgs = append(msgs,
		agent.Message{Role: "user", Content: userText},
		agent.Message{Role: "assistant", Content: reply},
	)
	data, err := json.Marshal(msgs)
	if err != nil {
		return
	}
	os.WriteFile(path, data, 0644)
}

// speakVoice sintetiza e reproduz a resposta. Provider automático: Piper
// (pt-BR offline, sidecar da Bonequinha) quando disponível; senão
// supertonic. Providers que não devolvem WAV (ex.: htgo/mp3) são pulados,
// pois o pw-play espera PCM/WAV na stdin.
func speakVoice(text string, s voiceSettings) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	var data []byte
	var err error
	if _, script, _ := findPiper(); script != "" {
		data, err = SynthesizePiper(TTSRequest{Text: text, Voice: s.PiperVoice})
		if err != nil {
			log.Printf("[VOICE] piper falhou (%v); tentando supertonic", err)
			data, err = SynthesizeSupertonic(TTSRequest{Text: text})
		}
	} else {
		data, err = SynthesizeSupertonic(TTSRequest{Text: text})
	}
	if err != nil {
		log.Printf("[VOICE] TTS falhou: %v", err)
		return
	}

	p := currentVoicePlayer(s)
	if p == nil {
		return
	}
	ensureSpeakVolume(minSpeakVolume)
	// Tom suave anunciando que a resposta vai ser falada (earcon).
	playEarcon(s, earconWAV(660, 90, 0.3))
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := p.Play(ctx, data); err != nil {
		log.Printf("[VOICE] reprodução falhou: %v", err)
	}
}

// ── Earcons (feedback sonoro sem GUI) ─────────────────────────────────────

// earconWAV gera um WAV senoidal curto com fade-in/out (sem clique).
func earconWAV(freqHz float64, ms int, amplitude float64) []byte {
	const rate = 16000
	n := rate * ms / 1000
	fade := rate / 100 // 10 ms
	if fade > n/2 {
		fade = n / 2
	}
	samples := make([]int16, n)
	for i := range samples {
		env := 1.0
		if i < fade {
			env = float64(i) / float64(fade)
		} else if i > n-fade {
			env = float64(n-i) / float64(fade)
		}
		samples[i] = int16(amplitude * env * 32767 * math.Sin(2*math.Pi*freqHz*float64(i)/rate))
	}
	var buf bytes.Buffer
	if err := audio.WriteWAV(&buf, samples, rate, 1); err != nil {
		return nil
	}
	return buf.Bytes()
}

// playEarcon reproduz um aviso sonoro curto sem bloquear o chamador por
// muito tempo (o bipe de chamada roda em goroutine).
func playEarcon(s voiceSettings, wav []byte) {
	if len(wav) == 0 {
		return
	}
	p := currentVoicePlayer(s)
	if p == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p.Play(ctx, wav)
}

// ── Texto falável ──────────────────────────────────────────────────────────

var (
	reCodeBlock = regexp.MustCompile("(?s)```.*?```|`[^`\n]*`")
	reMarkdown  = regexp.MustCompile(`(?m)^\s{0,3}(#{1,6}\s*|\s*[-*+]\s+|\s*\d+[.)]\s+|>\s?|\|)|[*_~]{1,3}`)
	reLink      = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	reImage     = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	reEmoji     = regexp.MustCompile(`[\x{1F000}-\x{1FAFF}\x{2600}-\x{27BF}\x{2B00}-\x{2BFF}\x{FE00}-\x{FE0F}\x{2190}-\x{21FF}]`)
	reSpace     = regexp.MustCompile(`\s+`)
)

// splitSentences divide o texto em frases após ". ! ? …" seguidos de
// espaço. Heurística simples e sem dependências (Go regexp não tem
// lookbehind); abreviações pontuais são aceitáveis aqui.
func splitSentences(text string) []string {
	var out []string
	var cur strings.Builder
	runes := []rune(text)
	for i, r := range runes {
		cur.WriteRune(r)
		if (r == '.' || r == '!' || r == '?' || r == '…') && i+1 < len(runes) &&
			(runes[i+1] == ' ' || runes[i+1] == '\n' || runes[i+1] == '\t') {
			if s := strings.TrimSpace(cur.String()); s != "" {
				out = append(out, s)
			}
			cur.Reset()
		}
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		out = append(out, s)
	}
	return out
}

// speakable converte a resposta do agente (markdown, emojis, trechos de
// código) em texto agradável para o TTS e limita a fala a maxSentences
// frases — respostas longas demais para ouvir são resumidas e a versão
// completa fica na interface web.
func speakable(text string, maxSentences int) string {
	text = reImage.ReplaceAllString(text, "")
	text = reCodeBlock.ReplaceAllString(text, "")
	text = reLink.ReplaceAllString(text, "$1")
	text = reMarkdown.ReplaceAllString(text, "")
	text = reEmoji.ReplaceAllString(text, "")
	text = strings.TrimSpace(reSpace.ReplaceAllString(text, " "))
	if text == "" {
		return ""
	}
	if maxSentences <= 0 {
		maxSentences = 3
	}
	sentences := splitSentences(text)
	if len(sentences) <= maxSentences {
		return text
	}
	spoken := strings.Join(sentences[:maxSentences], " ")
	if utf8.RuneCountInString(spoken) > 400 {
		spoken = string([]rune(spoken)[:400])
		// Não corta no meio de palavra.
		if i := strings.LastIndexAny(spoken, " ,;."); i > 200 {
			spoken = spoken[:i]
		}
	}
	suffix := ". A resposta completa está na interface web."
	if strings.HasSuffix(spoken, ".") || strings.HasSuffix(spoken, "!") ||
		strings.HasSuffix(spoken, "?") || strings.HasSuffix(spoken, "…") {
		suffix = " A resposta completa está na interface web."
	}
	return strings.TrimSpace(spoken) + suffix
}
