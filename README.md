# EVA 👩‍🦰

**Execution & Voice Assistant** — agente de IA local, escrito em Go.

EVA executa tarefas complexas no terminal, gera código, lê e escreve arquivos, faz buscas na web e expõe uma interface web com suporte a voz, workspaces, upload de arquivos e bot Telegram.

---

## Funcionalidades

| Área | Detalhe |
|------|---------|
| 🤖 Agente | Loop de raciocínio + execução via LLM (DeepSeek / qualquer OpenAI-compat) |
| 🌐 Web UI | Chat com markdown, TTS, histórico de conversas, drag-drop de arquivos |
| 🗂 Áreas de trabalho | Workspaces isolados com memória, kanban e requisitos próprios |
| 📁 Arquivos | Upload/download, browser de arquivos, editor inline |
| 🔒 Permissões | Controle granular: internet, leitura, escrita, deleção, exec, root |
| 🔍 Web Search | Integração com Firecrawl |
| 📱 Telegram | Bot com polling longo, usuários permitidos, token mascarado |
| 🎙 Voz | Ouvido sempre ativo: wake word + STT local → agente → resposta falada; TTS no browser |

---

## Pré-requisitos

- Go 1.21+
- Um gateway LLM compatível com OpenAI API (ex.: [AI-gatiator](https://github.com/evandrojr/AI-gatiator) em `http://localhost:1313`, ou llama.cpp, Ollama, vLLM, etc.)

---

## Instalação

### Compilação manual

```bash
git clone https://github.com/evandrojr/eva
cd eva
go build -o eva .
sudo cp eva /usr/local/bin/eva
```

### Instalação como serviço systemd

```bash
eva -install
```

Isso cria o usuário de sistema `eva` (home `/var/lib/eva`), instala o binário em
`/usr/local/bin/eva`, cria `/etc/systemd/system/eva.service` e (re)inicia o serviço.

O serviço roda como usuário **`eva`** (não root) na porta **11333** com HTTPS
auto-assinado. O `NoNewPrivileges=true` impede escalonamento de privilégio.

> **Para usar a voz**, prefira um **serviço de usuário** do systemd
> (`~/.config/systemd/user/eva.service`, `Wants=pipewire.service`): o
> ouvido precisa do PipeWire da sessão e do `~/.eva/config.json` do seu
> usuário — coisas que o usuário de sistema `eva` (`/var/lib/eva`) não
> tem. Nesta máquina é assim que está:
>
> ```bash
> systemctl --user enable --now eva.service   # sobe no boot via linger
> journalctl --user -u eva -f                 # logs do ouvido ([VOICE])
> ```

### Desinstalação

```bash
sudo systemctl stop eva
sudo systemctl disable eva
sudo rm /etc/systemd/system/eva.service
sudo systemctl daemon-reload
sudo rm /usr/local/bin/eva
rm -rf ~/.eva
```

---

## Uso

```bash
eva -web                     # inicia Web UI em https://localhost:11333
eva -e "liste os arquivos"   # executa tarefa e sai
eva -i                       # modo REPL interativo
eva -web -lan                # Web UI acessível na rede local
eva -web -port 8080          # porta customizada
eva -web -http               # HTTP puro (sem TLS)
eva -setup                   # configura chaves de API
eva -install                 # instala como serviço systemd
```

### Gerenciando o serviço

```bash
sudo systemctl start eva
sudo systemctl stop eva
sudo systemctl restart eva
sudo systemctl status eva
journalctl -u eva -f         # logs em tempo real
```

### Desenvolvimento com hot-reload (air)

Durante o desenvolvimento, use [air](https://github.com/air-verse/air) para live-reload:

```bash
air
```

O `air` monitora mudanças em arquivos `.go`, `.html`, `.svg` e automaticamente:
1. Para o serviço (`sudo systemctl stop eva`)
2. Recompila (`go build -o eva .`)
3. Copia o binário (`sudo cp eva /usr/local/bin/eva`)
4. Reinicia o serviço (`sudo systemctl start eva`)

> O `sudo` só é necessário aqui porque o binário fica em `/usr/local/bin/`
> e o serviço é gerenciado pelo systemd. O processo do EVA em si roda
> como usuário **`eva`** (não root).

Caso o `air` não esteja rodando, execute `make dev-reload`.

---

## HTTPS

Por padrão, a Web UI roda com HTTPS auto-assinado na porta **11333**.  
Os certificados são gerados automaticamente na primeira execução em `~/.eva/ssl/`.

Para usar HTTP puro (sem TLS), execute com a flag `-http`:

```bash
eva -web -http
```

> O certificado auto-assinado é inevitável quando o servidor roda em um IP puro
> (sem domínio), o que inviabiliza Let's Encrypt.

---

## Configuração

Todos os arquivos de configuração ficam em `~/.eva/`:

| Arquivo | Conteúdo |
|---------|---------|
| `config.json` | Modelo, gateway, permissões, Firecrawl |
| `telegram.json` | Token do bot e IDs de usuários permitidos |
| `conversations/` | Histórico de conversas (JSON por sessão) |
| `workspaces/<id>/` | Config, memória, kanban, requisitos de cada workspace |
| `uploads/` | Arquivos enviados via Web UI |

As configurações também podem ser ajustadas pela aba **Configurações** na Web UI.

---

## Áreas de Trabalho (Workspaces)

Cada workspace tem:
- **Caminho** — diretório onde o agente executa comandos
- **Memória** (`memory.md`) — contexto persistente injetado no system prompt
- **Kanban** (`kanban.md`) — quadro de tarefas
- **Requisitos** (`requirements.md`) — especificação do projeto
- **Permitir acesso fora da área** — controla se o agente pode ler/escrever fora do path

---

## Bot Telegram

1. Crie um bot via [@BotFather](https://t.me/BotFather) e copie o token
2. Abra **Configurações → Telegram Bot** na Web UI
3. Cole o token, adicione seu ID de usuário Telegram
4. Clique **▶ Iniciar Bot**

Comandos disponíveis no Telegram:
```
/start     — ajuda
/new       — nova conversa
/status    — status do bot
```
Qualquer outro texto é enviado ao agente.

---

## Voz (mãos livres)

Quando o servidor sobe, o EVA liga o **ouvido** (portado da Bonequinha):
wake word → detecção de fala (VAD) → transcrição local (STT) → agente →
resposta falada (TTS local). Tudo offline, sem depender do browser.

- Diga **"hey jarvis"** e em seguida o pedido (ex.: "hey jarvis, que horas
  são?"). A Bonequinha continua com "alexa" — palavras diferentes evitam
  que as duas respondam à mesma chamada
- Um **bipe curto** confirma a chamada; um tom suave anuncia a resposta
- Se o STT não reconhecer a fala (silencio/ruído, `UnknownValueError`) ou
  falhar (rede), o EVA **não fica mudo**: toca um bipe grave, avisa na
  conversa "voz", fala "Não entendi. Pode repetir, por favor?" e grava o
  motivo no log. Nos 8 s seguintes (`voice_followup_ms`) ele aceita a
  repetição **sem exigir a palavra de chamada** de novo. Falha passageira
  de rede é tentada mais uma vez antes do aviso
- A resposta sai pela caixa de som com voz pt-BR (Piper, sidecar da
  instalação da Bonequinha; fallback: supertonic), já **sanitizada para
  fala** (sem markdown/emojis/código) e limitada a 3 frases — a versão
  completa fica na Web UI
- **🔇 Parar voz** na Web UI (ou `POST /api/voice/stop`) interrompe a
  fala no meio
- A conversa fica em `~/.eva/conversations/voz.json`, visível na Web UI,
  e compartilha a sessão `voz` do agente
- Mudou algo em `voice_*` no config? O ouvido **reinicia sozinho** em até
  5 s (hot-reload), sem restart do servidor

Dependências (verificadas na subida; se faltarem, o servidor segue sem o
ouvido e registra o motivo no log):

| Componente | Padrão |
|------------|--------|
| Captura/reprodução | `pw-record` / `pw-play` (PipeWire) |
| Wake word | openWakeWord via `~/.local/share/bonequinha/python/wake_sidecar.py` |
| STT | `/usr/lib/voxtype/voxtype-onnx-avx2` + modelo parakeet-tdt-0.6b-v3-int8 |
| TTS | Piper (`~/.local/share/bonequinha/python/tts_sidecar.py`) |

Os pacotes de voz (`audio`, `audioout`, `wake`, `stt`, `listener`) vivem
em `vox/` — módulo Go compartilhado com a Bonequinha
(`github.com/evandrojr/vox`), para que correções valham para as duas.

Configuração em `~/.eva/config.json` (chaves `voice_*`, todas opcionais):
`voice_enabled` (padrão `true` — use `false` para desligar o ouvido),
`voice_wake_word` (padrão `hey_jarvis`; modelos pré-treinados do
openWakeWord: alexa, hey_jarvis, hey_mycroft, hey_rhasspy, timer, weather),
`voice_wake_words` (lista de nomes extras aceitos, ex.: `["eva"]` — veja
abaixo), `voice_followup_ms` (padrão 8000 — janela para repetir a fala
depois de um "não entendi", sem nova chamada), `voice_stt_binary`,
`voice_stt_model`, `voice_capture_binary`, `voice_play_binary`,
`voice_volume`, `voice_piper_voice` (`dii` ou `cadu`),
`voice_piper_speed` (padrão 0.85) e `voice_piper_pause` (0.5 s) etc. — a
lista completa está em `internal/server/voice.go`. A voz é a mesma da
Bonequinha: Dii, fala lenta e pausada.

**Palavra "Eva"**: o openWakeWord não tem modelo pré-treinado para "Eva"
(só os seis nomes acima), então o padrão é "hey jarvis". Dá para usar uma
palavra própria sem recompilar nada: treine um modelo `eva_v0.1.onnx` com
o openWakeWord, ponha em `~/.local/share/eva-voice/models/`, registre em
`~/.eva/wake.json` (`{"palavras": {"eva": {"modelo": "...eva_v0.1.onnx"}}}`)
e acrescente `"voice_wake_words": ["eva"]` no config — o sidecar já lê o
`wake.json` e o Go passa a aceitar o nome novo. O passo a passo e a
alternativa pré-treinada ("alexa") estão em
`scripts/eva-voice/README.md`.

Os wrappers locais da voz (`voxtype`, `eva-play`, `eva-capture`,
`eva-voice`, `wake_sidecar.py`, `tts_sidecar.py`, `evanotice.py`) também
são versionados em `scripts/eva-voice/`; para atualizar a instalação em
`~/.local/share/eva-voice` rode `scripts/eva-voice/install.sh` (faz backup
antes) e reinicie o EVA.

Dica de teste sem microfone: o VAD calibrado espera voz real (RMS ≥ ~0.12);
áudio reproduzido por caixa de som costuma chegar fraco demais (~0.05) e
não dispara a chamada — fale perto do microfone.

---

## Permissões do Agente

| Flag | O que permite |
|------|--------------|
| Internet | Busca na web via Firecrawl |
| Ler Arquivos | `read_file` tool |
| Escrever | `write_file` tool |
| Apagar | `delete_file` tool |
| Executar Shell | `execute_command` tool |
| Root | comandos com `sudo` |

---

## Arquitetura

EVA funciona como um **agente autônomo com loop de raciocínio**:

1. O usuário envia um comando pela Web UI, Telegram ou CLI
2. Um LLM (DeepSeek / OpenAI-compat) decide sequencialmente quais ferramentas chamar
3. O agente executa as ferramentas (ler arquivos, buscar na web, rodar comandos, etc.)
4. O resultado de cada ferramenta realimenta o LLM para o próximo passo
5. Quando o LLM julga a tarefa concluída, retorna a resposta final ao usuário

As ferramentas disponíveis incluem: `read_file`, `write_file`, `edit_file`, `delete_file`,
`execute_command`, `websearch`, `webfetch`, `get_time`, `send_telegram`,
`browser_navigate`, `browser_click`, `browser_type`, `browser_extract`.

---

Estrutura do Código

```
eva/
├── main.go                     # entry point + embed
├── internal/
│   ├── agent/
│   │   ├── executor.go         # loop do agente, tools, LLM calls
│   │   └── executor_test.go
│   ├── server/
│   │   ├── web.go              # handlers HTTP, file transfer, telegram endpoints
│   │   ├── config.go           # ParseArgs, SetupAPIKeys, InstallService
│   │   ├── workspace.go        # CRUD de workspaces
│   │   └── config_test.go
│   └── telegram/
│       ├── bot.go              # polling loop, API calls
│       ├── handler.go          # roteamento de comandos
│       └── formatter.go        # markdown → Telegram HTML + ANSI strip
└── web/
    ├── index.html              # Web UI (single-page)
    ├── favicon.svg
    └── marked.min.js
```

---

## Desenvolvimento

```bash
go test ./internal/...   # roda todos os testes
go build -o eva .        # compila
```

---

## Licença

MIT
