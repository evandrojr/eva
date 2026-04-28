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
| 🎙 Voz | Reconhecimento (STT) e síntese (TTS) em pt-BR no browser |

---

## Pré-requisitos

- Go 1.21+
- [AI-gatiator](https://github.com/evandrojr/AI-gatiator) rodando em `http://localhost:1313` (gateway LLM)

---

## Instalação

```bash
git clone https://github.com/evandrojr/eva
cd eva
go build -o eva .
cp eva ~/bin/eva   # ou outro diretório no PATH
```

---

## Uso

```bash
eva                          # inicia Web UI (padrão) em http://localhost:11313
eva -e "liste os arquivos"   # executa tarefa e sai
eva -i                       # modo REPL interativo
eva -web -lan                # Web UI acessível na rede local
eva -web -port 8080          # porta customizada
eva -setup                   # configura chaves de API
eva -install                 # instala como serviço systemd
```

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

## Estrutura do Código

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
