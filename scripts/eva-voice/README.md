# Voz do EVA — wrappers locais (fonte versionada)

Cópia versionada dos wrappers que ficam instalados em
`~/.local/share/eva-voice/` (o diretório apontado pelas chaves `voice_*` de
`~/.eva/config.json`). O código Go que conversa com esses wrappers está em
`vox/` e `internal/server/voice.go`; aqui ficam só os scripts externos, para
que correções não se percam no home do usuário.

## Instalar / atualizar

```sh
scripts/eva-voice/install.sh
# e depois reiniciar o EVA:
sudo sv restart eva      # ou: systemctl --user restart eva
```

O `install.sh` faz backup em `~/.local/share/eva-voice/backup-<data>/`,
troca o shebang pelo python do venv (`~/.local/share/eva-voice/venv/bin/python`)
e preserva as permissões.

## Wrappers

| Arquivo | Papel |
|---------|-------|
| `bin/voxtype` | STT: `sr.recognize_google` pt-BR via `venv` |
| `bin/eva-capture` | captura PCM 16 kHz do `pw-record` e silencia a escuta durante fala/playback |
| `bin/eva-play` | toca WAV no `pw-play`; marca `~/.eva/speaking` |
| `bin/eva-voice` | liga/desliga a voz no config (`on`/`off`/`status`) |
| `wake_sidecar.py` | openWakeWord (ONNX) sobre o PCM; palavras em `~/.eva/wake.json` |
| `tts_sidecar.py` | TTS edge-tts (pt-BR Francisca) com fallback gTTS |
| `evanotice.py` | aviso na conversa "voz" (no máx. 1/60 s) |
| `skstub.py` | stub de `sklearn` para o openWakeWord importar sem scikit-learn |

## Correções de 20/12 (incidente "Eva, você está bem?")

1. **`voxtype`**: `sr.UnknownValueError` virava `return 1` sem nenhuma mensagem.
   O EVA só registrava `voxtype: exit status 1: ` e ficava em silêncio. Agora o
   wrapper escreve `google stt: fala nao reconhecida (UnknownValueError)` no
   stderr; o Go (`vox/stt`) converte isso em `stt.ErrNoSpeech` e o EVA responde
   "Não entendi. Pode repetir, por favor?" (bipe grave + aviso na conversa
   "voz", e continua escutando sem exigir a palavra de chamada por
   `voice_followup_ms`, padrão 8 s). Falha de rede continua com aviso
   `evanotice` e agora leva uma nova tentativa automática no Go.
2. **`eva-play`**: quando `/tmp/eva-voice-timing.log` não existia, a última
   linha (`[ -f ... ] && echo`) fazia o script terminar com status 1 mesmo
   tendo tocado o áudio — origem do `[VOICE] reprodução falhou: player ...
   eva-play: exit status 1:` às 14:05:51. Agora o script termina com `exit 0`
   no sucesso, registra o stderr do `pw-play` em `~/.eva/eva-play.log` e tenta
   tocar uma segunda vez antes de reportar falha.

## Palavra de chamada ("Eva")

O openWakeWord 0.6 instalado só traz os modelos pré-treinados `alexa`,
`hey_mycroft`, `hey_jarvis`, `hey_rhasspy`, `timer` e `weather` — **não existe
modelo pré-treinado para "Eva"**, e nenhum deles é foneticamente próximo.
Por isso o padrão continua `hey_jarvis` (funciona bem: scores 0.86–0.99 nos
logs). Um modelo `eva` precisa ser treinado (openWakeWord `train.py` ou o
notebook de treino com dados sintéticos) e registrado sem tocar no código:

1. Gere `eva_v0.1.onnx` (saída do treino do openWakeWord).
2. Copie para `~/.local/share/eva-voice/models/eva_v0.1.onnx`.
3. Crie `~/.eva/wake.json` com o nome do modelo **sem extensão**:
   ```json
   {"palavras": {"eva": {"modelo": "~/.local/share/eva-voice/models/eva_v0.1.onnx", "limiar": 0.5}}}
   ```
4. Em `~/.eva/config.json` (pela Web UI), adicione `"voice_wake_words": ["eva"]`
   ao lado de `"voice_wake_word": "hey_jarvis"` — o Go só aceita o nome do
   modelo principal e os listados em `voice_wake_words`, para que o sidecar
   compartilhado não dispare a chamada de outra app.
5. Reinicie o EVA (ou espere o hot-reload de até 5 s).

Sem modelo próprio, a alternativa pré-treinada mais curta é `alexa`
(`python -m openwakeword.utils download_models` e `voice_wake_word: "alexa"`),
mas exige dizer "Alexa", não "Eva".
