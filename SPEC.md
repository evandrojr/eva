# SPEC - EVA Agent

## 1. Project Overview

**Project Name:** EVA (Execution & Voice Assistant)

**Type:** CLI Agent Tool written in Go

**Core Functionality:** A terminal-based AI agent that reads task descriptions from files or command-line arguments, uses the AI-gatiator gateway to process tasks, generates sub-agents to solve problems, creates requirements documents and kanban boards to track project evolution.

**Target Users:** Developers who want to delegate complex tasks to an AI agent that can execute shell commands and track progress.

---

## 2. Technical Architecture

### 2.1 Gateway Integration
- Uses `/home/j/AI-gatiator` as LLM gateway (HTTP API on port 1313)
- Provider priority: opencode → openrouter → groq → google → ollama (fallback)
- API endpoint: `http://localhost:1313/v1/chat/completions`

### 2.2 System Flow
```
User Input (CLI)
    ↓
Task Parser
    ↓
AI-gatiator Gateway (LLM)
    ↓
Response Parser (JSON + Commands)
    ↓
Execute Commands (Shell)
    ↓
Generate Artifacts (requirements.md, kanban.md)
    ↓
Output Result
```

### 2.3 JSON Response Format
```json
{
  "response": "Human-readable response",
  "commands": [
    {"type": "bash", "command": "ls -la"},
    {"type": "create_file", "path": "requirements.md", "content": "..."},
    {"type": "update_kanban", "task": "Implement X", "status": "in_progress"}
  ],
  "artifacts": {
    "requirements": "path/to/requirements.md",
    "kanban": "path/to/kanban.md"
  }
}
```

---

## 3. UI/UX Specification

### 3.1 CLI Interface

**Command-line Options:**
| Flag | Description | Required |
|------|-------------|----------|
| `-e` | Execute command/task as string | No (mutual exclusive with `-ef`) |
| `-ef` | Execute command from file path | No (mutual exclusive with `-e`) |
| `-m` | Model to use (default: from gateway) | No |
| `-v` | Verbose mode | No |
| `-h` | Show help | No |

**Usage Examples:**
```bash
eva -e "Create a web API in Go that reads from PostgreSQL"
eva -ef task.txt
eva -e "Add authentication to the API" -v
```

### 3.2 Terminal Output
- Color-coded output using ANSI codes
- Success: Green (`\033[32m`)
- Error: Red (`\033[31m`)
- Info: Cyan (`\033[36m`)
- Warning: Yellow (`\033[33m`)

### 3.3 Interactive Mode (future)
- REPL-style input for continuous commands

---

## 4. Functional Specification

### 4.1 Core Features

#### F1: CLI Parser
- Parse `-e` flag as task string
- Parse `-ef` flag as file path, read content
- Validate mutual exclusivity
- Validate required arguments

#### F2: Task Processor
- Send task to LLM via AI-gatiator
- Build system prompt with:
  - Agent capabilities (shell access, file creation, kanban management)
  - Output format requirements (JSON)
  - Context (current directory, environment)

#### F3: Command Executor
- Execute `bash` commands from response
- Capture stdout/stderr
- Report results back to LLM for context

#### F4: Artifact Generator

**Requirements File** (`requirements.md`):
```markdown
# Project: [Name]

## Overview
[Description]

## Functional Requirements
- [ ] FR1: [Requirement]

## Non-Functional Requirements
- Performance: [Metrics]
- Security: [Requirements]

## Technical Stack
- Language: [Go]
- Database: [PostgreSQL]
- etc.
```

**Kanban File** (`kanban.md`):
```markdown
# Kanban - [Project]

## To Do
- [ ] Task 1

## In Progress
- [ ] Task 2

## Done
- [x] Task 3
```

#### F5: Kanban Tracker
- Read/update kanban.md file
- Support status transitions: todo → in_progress → done
- Track task evolution over time

#### F6: Goal Command
- Implement iterative loop until objective is achieved
- Accessible via Web and Telegram
- See [requirements/goal-command.md](requirements/goal-command.md) for details

### 4.2 System Prompt Template

```
You are EVA, an AI agent that can execute commands in a terminal and create files.

## Capabilities
1. Execute bash/zsh commands
2. Create and update files
3. Generate requirements documents
4. Manage kanban boards

## Output Format (STRICT JSON)
{
  "response": "Explanation of actions taken",
  "commands": [
    {"type": "bash", "command": "command to execute"},
    {"type": "create_file", "path": "file.md", "content": "..."},
    {"type": "update_kanban", "task": "task name", "status": "todo|in_progress|done"}
  ],
  "artifacts": {
    "requirements": "requirements.md",
    "kanban": "kanban.md"
  }
}

## Context
- Current directory: {pwd}
- User: {user}
- Shell: {shell}

## Task
{task}
```

---

## 5. File Structure

```
eva/
├── cmd/eva/
│   └── main.go        # Entry point
├── internal/
│   ├── cli/
│   │   └── parser.go # CLI argument parsing
│   ├── agent/
│   │   ├── task.go    # Task processing
│   │   └── executor.go # Command execution
│   ├── gateway/
│   │   └── client.go # AI-gatiator integration
│   └── artifacts/
│       ├── requirements.go # Requirements generator
│       └── kanban.go        # Kanban manager
├── go.mod
└── main.go (wrapper)
```

---

## 6. Acceptance Criteria

### AC1: CLI Parsing
- [ ] `eva -e "test"` executes task from string
- [ ] `eva -ef file.txt` executes task from file
- [ ] `eva` without arguments shows help
- [ ] `eva -e "x" -ef "y"` shows error (mutual exclusion)

### AC2: Gateway Communication
- [ ] Request sent to AI-gatiator on port 1313
- [ ] JSON response parsed correctly
- [ ] Fallback to secondary provider on failure

### AC3: Command Execution
- [ ] Bash commands executed successfully
- [ ] Output captured and displayed
- [ ] Errors reported properly

### AC4: Artifact Generation
- [ ] requirements.md created with correct format
- [ ] kanban.md created with correct format
- [ ] Both files updated on subsequent runs

### AC5: Kanban Tracking
- [ ] Tasks move between todo/in_progress/done
- [ ] Status persisted to file

### AC7: Self-Evaluation Loop
- [ ] After executing a tool call (bash, websearch), evaluate the result
- [ ] Send result back to LLM for evaluation
- [ ] If result is not acceptable, retry with adjustments
- [ ] Max 3 retry iterations to prevent infinite loops

### AC6: Edge Cases
- [ ] Empty task shows helpful message
- [ ] Gateway unreachable shows error
- [ ] Invalid JSON from LLM handled gracefully
- [ ] File permission errors handled

---

## 8. Workspace

### 8.1 Overview

Each **workspace** is an isolated context that scopes Eva's working directory, memory, kanban, and requirements to a specific project. The user can create and switch between multiple workspaces from the Web UI.

### 8.2 Workspace Data Model

Todos os arquivos de configuração e dados de Eva ficam em `~/.eva/`. O `path` do workspace é apenas o diretório de trabalho onde Eva executa comandos — os metadados ficam separados em `~/.eva/`.

```
~/.eva/
├── config.json                          # configuração global de Eva
├── conversations/                       # histórico de conversas
│   └── <session-id>.json
└── workspaces/
    └── <workspace-id>/
        ├── config.json                  # nome, path de trabalho, timestamps
        ├── memory.md                    # memória persistente do workspace
        ├── kanban.md                    # kanban do workspace
        └── requirements.md             # requisitos do workspace
```

`config.json` schema:
```json
{
  "id": "uuid",
  "name": "My Project",
  "path": "/home/eva/my-project",
  "created_at": "2026-04-28T00:00:00Z",
  "updated_at": "2026-04-28T00:00:00Z"
}
```

> **Regra:** Eva nunca cria arquivos de configuração fora de `~/.eva/`. O `path` do workspace é somente o diretório de execução de comandos bash/ferramentas.

### 8.3 Web UI — Workspace Tab

New tab **"Workspace"** added alongside existing tabs.

**Workspace selector (top of sidebar):**
- Dropdown or list showing all workspaces
- "New workspace" button
- Active workspace highlighted
- Switching workspace reloads: working path, memory, kanban, requirements

**Workspace configuration form:**
| Field | Type | Description |
|-------|------|-------------|
| Name | text | Human-readable label |
| Working path | text + folder-picker button | Absolute path Eva will operate in |
| Memory | textarea | Free-text persistent notes Eva reads before each message |
| Kanban | link/inline viewer | Opens/edits `kanban.md` for this workspace |
| Requirements | link/inline viewer | Opens/edits `requirements.md` for this workspace |

**Behavior:**
- When a workspace is active, Eva's `pwd` in system prompt = workspace `path`
- Memory content is prepended to system prompt as `## Workspace Memory\n<content>`
- Conversations are tagged with `workspace_id`; sidebar can filter by workspace
- Kanban e requirements ficam em `~/.eva/workspaces/<id>/kanban.md` e `requirements.md`
- Deleting a workspace prompts confirmation; removes `~/.eva/workspaces/<id>/` but NOT the working path files

### 8.4 Backend Endpoints

| Method | Path | Description |
|--------|------|-------------|
| GET | `/workspaces` | List all workspaces |
| POST | `/workspaces` | Create workspace (name, path) |
| GET | `/workspace?id=X` | Get workspace config + memory |
| PUT | `/workspace?id=X` | Update config/memory/name/path |
| DELETE | `/workspace?id=X` | Delete workspace |
| GET | `/workspace/kanban?id=X` | Get kanban.md content |
| GET | `/workspace/requirements?id=X` | Get requirements.md content |

### 8.5 Acceptance Criteria

- [ ] WS1: Create workspace with name + path; `config.json` written to disk
- [ ] WS2: Switch workspace updates system prompt `pwd` and memory
- [ ] WS3: Memory saved per workspace; changes persist across sessions
- [ ] WS4: Kanban and requirements files scoped to workspace directory
- [ ] WS5: Conversations tagged with `workspace_id`; visible in sidebar filter
- [ ] WS6: Delete workspace removes config dir; working-path files untouched
- [ ] WS7: Default workspace created on first launch (path = `$HOME`)

---

## 9. File Transfer

### 9.1 Overview

Allow the user to upload files to Eva's working directory and download files from it directly through the Web UI, without needing SSH or filesystem access.

### 9.2 Upload (User → Eva)

- Drag-and-drop area or file picker button in the chat toolbar
- Files saved to the active workspace `path` (or a configurable `uploads/` subdirectory)
- Multiple files in one upload supported
- Max file size: 50 MB per file (configurable in settings)
- After upload, Eva receives a system message: `File uploaded: <filename> (<size>)`
- Eva can then read/process the file using `read_file` tool

**Backend endpoint:**
```
POST /upload
Content-Type: multipart/form-data
Fields: file (multipart), workspace_id, path (optional subdirectory)
Response: {"filename": "...", "path": "...", "size": N}
```

**Security:**
- Destination path validated against workspace `path` (same `isAllowedPath` logic)
- Filename sanitized: strip path separators, null bytes; reject `..` sequences
- MIME type checked; disallowed types rejected (configurable blocklist)

### 9.3 Download (Eva → User)

- Any file Eva creates or that exists in the workspace can be downloaded
- "Download" button appears next to file paths mentioned in chat (pattern: absolute/relative paths in Eva's responses)
- Explicit download button in the Files tab for any listed file
- Files streamed with `Content-Disposition: attachment` header

**Backend endpoint:**
```
GET /download?path=<absolute-path>
Response: file stream with Content-Disposition: attachment
```

**Security:**
- Path validated with `isAllowedPath` against workspace path + home dir
- No symlink traversal: `filepath.EvalSymlinks` check before serving

### 9.4 UI Elements

| Element | Location | Description |
|---------|----------|-------------|
| 📎 Upload button | Chat toolbar | Opens file picker; uploads to workspace path |
| Drop zone | Chat area | Drag file onto chat to upload |
| ⬇ Download link | Chat messages | Auto-detected file paths become download links |
| Files tab | Sidebar tabs | File browser with download button per file |

### 9.5 Acceptance Criteria

- [ ] FT1: Upload file via button; file appears in workspace path
- [ ] FT2: Upload via drag-and-drop into chat area
- [ ] FT3: Eva receives notification message after upload
- [ ] FT4: Download any file from Files tab
- [ ] FT5: File paths in chat become clickable download links
- [ ] FT6: Path traversal rejected on both upload and download
- [ ] FT7: Files > 50 MB rejected with clear error message
- [ ] FT8: Filename sanitization strips `..` and path separators

---

## 10. Telegram Bot

### 10.1 Overview

Eva is accessible via a Telegram bot, allowing the user to send messages and receive responses on mobile or desktop without opening the Web UI. Each Telegram user is mapped to a session; conversation history is shared with the Web UI.

### 10.2 Configuration

**Settings tab — Telegram section:**
- **Bot Token** field: text input for `123456:ABC-DEF...` token from BotFather
- After saving, token is stored encrypted (or at minimum not echoed)
- Display: only first 6 and last 4 characters shown, rest replaced with `•`
  - Example: `123456:••••••••••••••••••••••••••••ABC4`
- "Test connection" button: calls Telegram API `getMe` and shows bot username if valid
- "Start bot" / "Stop bot" toggle: controls whether the bot process is running
- Bot status indicator: 🟢 running / 🔴 stopped / 🟡 connecting

**Storage:** token saved to `~/.eva/config.json` field `telegram_token` (value stored as-is; masking is UI-only)

### 10.3 Bot Behavior

**Supported commands:**
| Command | Description |
|---------|-------------|
| `/start` | Welcome message + brief help |
| `/new` | Start a new conversation (new session ID) |
| `/workspace <name>` | Switch active workspace |
| `/status` | Show current workspace, model, permissions |
| Any text | Sent to Eva as a chat message; response returned |

**Message flow:**
```
Telegram user → Telegram API → Eva bot handler
    → agent.Execute(msg, sessionID)
    → response text
    → Telegram API → Telegram user
```

- Each Telegram `chat_id` maps to a persistent `session_id` in `~/.eva/conversations/`
- Markdown responses formatted for Telegram (`parse_mode=MarkdownV2`)
- Long responses split into multiple messages (Telegram 4096-char limit)
- File uploads in Telegram: Eva receives file, saves to workspace, confirms with path
- Eva can send files back via `sendDocument` API call

**Permissions:** Telegram bot uses the same permission model as Web UI. Default permissions for bot are read from `~/.eva/config.json` `telegram_permissions` section.

**Security:**
- Bot only responds to `allowed_users` list (Telegram user IDs) configurable in settings
- Empty `allowed_users` = bot responds to nobody (safe default)
- Token never logged or included in error messages

### 10.4 Backend Architecture

```
internal/telegram/
├── bot.go        # Bot lifecycle: start, stop, polling loop
├── handler.go    # Message routing and command handling
└── formatter.go  # Markdown → Telegram MarkdownV2 conversion
```

Bot runs as a goroutine started/stopped via `/telegram/start` and `/telegram/stop` endpoints. Uses `getUpdates` long-polling (no webhook required, simpler deployment).

### 10.5 Backend Endpoints

| Method | Path | Description |
|--------|------|-------------|
| GET | `/telegram/status` | Returns `{running, bot_username, error}` |
| POST | `/telegram/start` | Starts the bot polling goroutine |
| POST | `/telegram/stop` | Stops the bot polling goroutine |
| POST | `/telegram/test` | Calls `getMe`; returns bot info or error |

### 10.6 Acceptance Criteria

- [ ] TG1: Token saved to config; displayed masked after entry
- [ ] TG2: "Test connection" validates token and shows bot username
- [ ] TG3: Start/Stop bot toggle works; status indicator updates
- [ ] TG4: Text messages to bot reach Eva and response returned
- [ ] TG5: `/new` command creates fresh session
- [ ] TG6: `/status` returns current workspace + model
- [ ] TG7: Long responses split correctly at 4096 chars
- [ ] TG8: Bot ignores messages from users not in `allowed_users`
- [ ] TG9: Token never appears in logs or error responses
- [ ] TG10: File sent to bot saved to workspace; confirmation returned
- [ ] TG11: Eva can send files back via Telegram `sendDocument`


1. **Phase 1:** CLI parser + basic gateway call
2. **Phase 2:** Command execution
3. **Phase 3:** Artifact generation (requirements.md, kanban.md)
4. **Phase 4:** Kanban tracking
5. **Phase 5:** Interactive mode (future)

---

## 11. Voice and Wake (Voz e Ouvido)

EVA can run an always-open listening pipeline: wake word → VAD → local STT
→ agent → spoken reply. The same pipeline runs on Android/Termux and on the
desktop (PipeWire).

- Wake word: configurable (`voice_wake_word`; Android uses `oi_eva`).
- **Volume on wake:** when the wake word is detected, the EVA raises the
  media/speaker volume to 80% before capturing/answering, if it is below
  80% (`termux-volume music` on Android/Termux). The raise happens at wake
  detection, not only when the reply starts. On desktop it does not change
  the user's volume.
- If the LLM gateway is unavailable, the EVA still detects the wake word and
  transcribes speech, but answers that it could not process the request.
  OpenGate must be running separately; the voice pipeline depends on it.
- Spoken replies are the agent's full answer, sanitized for speech (no
  markdown/emojis/code), never truncated to three sentences or replaced by a
  pointer to the Web UI; the same text is stored in the conversation.