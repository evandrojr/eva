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

## Gateway da Eva (OpenAI-compatível)

O EVA sobe junto com o servidor web um **gateway interno OpenAI-compatible** em
`127.0.0.1:2213` (configurável). Ele fica entre o EVA (e qualquer cliente
OpenAI) e os proxies locais:

```
EVA Web/Telegram/Voz/Agendador ──► gateway da Eva :2213 ──► OpenGate :2211 (modelos principais)
                                                         └──► HermesGate :2212 (auto-free / :free / fallback)
```

- Rotas: `GET /v1/models` (lista agregada dos dois proxies + `auto-free`),
  `POST /v1/chat/completions` (JSON ou SSE), `GET /healthz`.
- Roteamento por modelo:
  - `auto-free`, ids terminados em `:free`, ou prefixo `hermesgate/` / `hermes/`
    → HermesGate (o prefixo é removido).
  - `opengate/...` e demais modelos (inclusive vazio) → OpenGate, que decide o
    modelo padrão/prefixo.
- Se um upstream falhar (`429`/`5xx`/rede) e `eva_gateway_fallback` estiver
  ligado (padrão), o gateway tenta o outro: OpenGate cai para `auto-free` no
  HermesGate; HermesGate cai para o modelo padrão do OpenGate.
- O EVA usa esse gateway automaticamente (`eva_gateway_client`, padrão `true`)
  sem precisar reescrever o `config.json`: o campo `gateway` existente continua
  sendo o upstream do OpenGate (ex.: `http://127.0.0.1:2211/v1/chat/completions`)
  e `llm_api_key` é encaminhada como Bearer. `gateway_mode: "direct"` e um
  `alexa_gateway` explícito continuam sendo respeitados.
- Diagnóstico: `GET /gateway/status` na Web UI (porta 11313/11333) mostra o
  gateway ativo e a saúde de OpenGate/HermesGate.

Chaves opcionais em `~/.eva/config.json` (também aceitam variáveis de ambiente):

| Chave | Padrão | Uso |
|-------|--------|-----|
| `eva_gateway_enabled` | `true` | liga/desliga o gateway interno |
| `eva_gateway_listen` | `127.0.0.1:2213` | endereço de escuta do gateway |
| `eva_gateway_client` | `true` | faz os canais do EVA usarem o gateway |
| `eva_gateway_fallback` | `true` | failover entre OpenGate e HermesGate |
| `eva_gateway_token` | vazio | Bearer exigido dos clientes do gateway (`EVA_GATEWAY_TOKEN`) |
| `eva_gateway_opengate_url` | campo `gateway` salvo, ou `127.0.0.1:2211/v1` | upstream OpenGate (`EVA_GATEWAY_OPENGATE_URL`) |
| `eva_gateway_opengate_token` | `$OPENGATE_TOKEN` ou `llm_api_key` | Bearer do OpenGate |
| `eva_gateway_hermesgate_url` | `http://127.0.0.1:2212/v1` | upstream HermesGate (`EVA_GATEWAY_HERMESGATE_URL`) |
| `eva_gateway_hermesgate_token` | `$HERMESGATE_TOKEN` | Bearer do HermesGate |
| `eva_gateway_hermes_model` | `auto-free` | modelo usado no fallback para o HermesGate (`EVA_GATEWAY_HERMES_MODEL`) |

Se a porta não estiver disponível, o EVA registra o erro no log e continua
usando diretamente o `gateway` do `config.json`.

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
- Ao detectar a chamada ("oi Eva"), o volume da caixa de som sobe para 80%
  (se estiver abaixo) antes de escutar/falar; no notebook/desktop o volume
  não é alterado
- A resposta sai pela caixa de som com voz pt-BR (Piper, sidecar da
  instalação da Bonequinha; fallback: supertonic), já **sanitizada para
  fala** (sem markdown/emojis/código) e falada **por inteiro** — sem corte
  em 3 frases e sem remeter à Web UI; a mesma resposta fica salva na
  conversa/Web UI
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
`voice_wake_word` (padrão `hey_jarvis`; modelos disponíveis: alexa,
hey_jarvis, hey_mycroft, timer, weather), `voice_stt_binary`,
`voice_stt_model`, `voice_capture_binary`, `voice_play_binary`,
`voice_volume`, `voice_piper_voice` (`dii` ou `cadu`),
`voice_piper_speed` (padrão 0.85) e `voice_piper_pause` (0.5 s) etc. — a
lista completa está em `internal/server/voice.go`. A voz é a mesma da
Bonequinha: Dii, fala lenta e pausada.

Dica de teste sem microfone: o VAD calibrado espera voz real (RMS ≥ ~0.12);
áudio reproduzido por caixa de som costuma chegar fraco demais (~0.05) e
não dispara a chamada — fale perto do microfone.

---

## Alexa (conversa por voz)

O EVA expõe `POST /api/alexa/chat` (token Bearer em `EVA_ALEXA_TOKEN`) para uma skill da Alexa em pt-BR.
Guia completo, código da skill e limitações em [`alexa/README.md`](alexa/README.md).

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

### Build para Termux (Android)

Use `GOOS=android`, não `linux`. Um binário `GOOS=linux` roda no Termux, mas sem `$USER` no ambiente a lookup de usuário falha:

```bash
CGO_ENABLED=0 GOOS=android GOARCH=arm64 go build -o eva-arm64 .
```

`./serve-arm64.sh` já faz esse build.

---

## Licença

MIT
