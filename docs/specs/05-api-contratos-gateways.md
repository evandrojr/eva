# 05 — APIs e contratos (Eva Core, Mobile, gateways, Telegram e Alexa)

## 1. Convenções gerais

- **Base URL:** `https://<eva-core>/api/v1`. No **modo standalone padrão**
  aponta para o Eva Core **hospedado** (serviço gerenciado) e o endpoint é
  descoberto pelo QR/código de pareamento — o usuário comum nunca digita URL.
  No modo avançado/legado pode apontar para host remoto/A56 via HTTPS com
  certificado válido ou Tailnet; nunca expor Web UI/terminal. O app é **thin
  client**: não embute Core, OpenCode, Hermes, LLM nem runtime de IA.
- **Endpoint remoto de IA:** além do Eva Core, o app pode ser configurado
  (Modo Cuidador ou pareamento) para chamar diretamente um endpoint remoto
  OpenAI-compatível (gateway/OpenGate/HermesGate/backend hospedado) com
  `base_url`, modelo, modo de autenticação e token no Keychain/Keystore. O
  contrato está nas seções 2.8 e 4.6; nunca há fallback para IA local.
- **Formato:** JSON UTF-8; campos em `snake_case`; datas em ISO 8601 com
  offset; IDs string; erros padronizados.
- **Autenticação de dispositivo:** `Authorization: Bearer <device_access_token>`
  (JWT ou token opaco) + `X-Device-Id: <device_id>`. Tokens de dispositivo têm
  escopo (`mobile:read`, `mobile:write`, `mobile:help`, `mobile:location`,
  `mobile:ai`, `mobile:admin`) e podem ser revogados no Core. Comparação em
  tempo constante. No endpoint direto `openai_compatible`, o segredo é o token
  do próprio endpoint (Bearer) guardado no cofre do SO, nunca embutido no app.
- **Autenticação do cuidador remoto:** `Authorization: Bearer <caregiver_session_token>`
  (sessão de conta, separada do token de dispositivo) + escopo derivado do
  papel (`caregiver:read`, `caregiver:config`, `caregiver:admin`) e step-up
  (reautenticação/OTP) para ações administrativas. Tokens de dispositivo não
  acessam contas de outras famílias; isolamento por `workspace_id`.
- **Idempotência:** `Idempotency-Key` obrigatório em `POST` de efeito externo
  (incidente, localização de alerta, resumo, sync de lembrete). Reenvio com a
  mesma chave devolve o mesmo resultado (`200/201`), não duplica.
- **Limites:** corpo JSON ≤ 64 KB (exceto upload de áudio ≤ 10 MB), rate limit
  por dispositivo (ex.: 120 req/min; ajuda/emergência 10/min), timeouts de
  servidor e validação de tamanho antes de processar.
- **Erros:**

```json
{
  "error": {
    "code": "invalid_request",
    "message": "schedule não pode ser a partir das 21:00",
    "request_id": "req_..."
  }
}
```

Códigos HTTP: `400` validação, `401` token ausente/inválido, `403` escopo/
dispositivo revogado, `404` não encontrado, `409` conflito de versão,
`422` regra de negócio, `429` limite, `503` dependência indisponível
(ex.: gateway/Telegram), `500` erro interno (sem detalhes sensíveis).

- **Segredos:** respostas nunca incluem tokens completos, chaves de API,
  telefones completos de contatos (mascarar no máximo 4 dígitos quando
  necessário) nem conteúdo de áudio de terceiros.

## 2. API Mobile Eva v1

### 2.1 Saúde, pareamento e conta do cuidador

| Método | Caminho | Descrição |
|---|---|---|
| `GET` | `/api/v1/health` | status público mínimo: `{status:"ok", version, time, min_app_version?}` (sem segredos) |
| `POST` | `/api/v1/auth/pair` | pareia dispositivo com código temporário/QR gerado pelo cuidador (ou Core legado) |
| `POST` | `/api/v1/auth/refresh` | renova access token com refresh token |
| `POST` | `/api/v1/auth/logout` | revoga o dispositivo/tokens e apaga sessão local |
| `GET` | `/api/v1/device` | dados do dispositivo, permissões reportadas, versão do app, `management_mode` |
| `PATCH` | `/api/v1/device` | atualiza `name`, `push_token`, `permissions_json`, `app_version` |

**`POST /api/v1/auth/pair`**

```json
{
  "pairing_code": "482913",
  "qr_token": null,
  "device": {
    "name": "Celular da Dona Zete",
    "platform": "android",
    "model": "SM-A566E",
    "os_version": "15",
    "app_version": "1.0.0"
  }
}
```

Resposta `200`:

```json
{
  "device_id": "0c7f...",
  "workspace_id": "ws_...",
  "profile_id": "zete",
  "management_mode": "hosted",
  "access_token": "eva_at_...",
  "refresh_token": "eva_rt_...",
  "expires_in": 3600,
  "core_time": "2026-12-27T11:00:00-03:00",
  "ai_endpoint": {
    "kind": "eva_core",
    "provider_hint": "hosted_backend",
    "base_url": "https://eva.example.app",
    "model": null,
    "auth_mode": "device_token",
    "allow_sensitive": false,
    "timeout_ms": 20000,
    "source": "pairing"
  },
  "features": {
    "remote_ai": true,
    "local_ai": false,
    "voice_capture_on_demand": true,
    "remote_stt": true,
    "auto_call": true,
    "auto_sms": true,
    "background_location": true,
    "alexa": true,
    "daily_summary": true,
    "remote_caregiver": true
  }
}
```

- `management_mode` ∈ `hosted`/`self_hosted`/`legacy_termux`; não existe
  `embedded`. `features.local_ai` é sempre `false` (QA-16). O descritor
  `ai_endpoint` não contém segredo; quando `auth_mode = "bearer"`, o token é
  entregue por canal autenticado ou configurado no Modo Cuidador e guardado no
  Keychain/Keystore.

**QR de pareamento (conteúdo mínimo):**

```json
{
  "v": 1,
  "core_url": "https://eva.example.app",
  "pairing_code": "482913",
  "qr_token": "evapair_...",
  "expires_at": "2026-12-27T11:10:00-03:00",
  "ai_endpoint": {
    "kind": "eva_core",
    "base_url": "https://eva.example.app",
    "model": null,
    "auth_mode": "device_token",
    "allow_sensitive": false
  }
}
```

- O código/QR é gerado pelo **cuidador autenticado** em
  `POST /api/v1/workspaces/{workspace_id}/pairing-codes` (ou pelo Core legado
  em `POST /api/v1/admin/pairing-codes`, escopo `mobile:admin`), expira em
  10 min, é de uso único e pode ser exibido como QR. No app, o usuário comum
  escaneia ou digita os 6 dígitos; o `core_url`/`qr_token` são preenchidos
  automaticamente.
- O QR nunca contém senha, token de bot, chave/token de LLM/gateway ou dados
  de saúde; apenas o descritor público do endpoint remoto de IA. O cuidador
  pode trocar o endpoint remoto no Modo Cuidador (seção 2.1.2).
- Falha/expiração: `401 invalid_pairing_code`; bloquear após 5 tentativas.
- O `POST /api/v1/auth/pair` devolve apenas credenciais de dispositivo com
  escopo mínimo; a conta do cuidador não é criada nem logada no aparelho da
  pessoa cuidada (o cuidador pode desbloquear o Modo Cuidador local por
  PIN/biometria, e opcionalmente logar a própria conta se for o mesmo dono).

**Conta do cuidador e configuração remota (standalone primeiro):**

| Método | Caminho | Descrição |
|---|---|---|
| `POST` | `/api/v1/caregiver/auth/register` | cria conta (e-mail/telefone; envia OTP/verificação) |
| `POST` | `/api/v1/caregiver/auth/otp/request` | envia/reenvia código de login |
| `POST` | `/api/v1/caregiver/auth/verify` | valida OTP e cria sessão (access+refresh) |
| `POST` | `/api/v1/caregiver/auth/login` | login por senha/passkey (se habilitado) |
| `POST` | `/api/v1/caregiver/auth/refresh` / `/logout` | renova/encerra sessão do cuidador |
| `GET/POST` | `/api/v1/workspaces` | lista/cria família (workspace) |
| `GET/PATCH` | `/api/v1/workspaces/{id}` | dados/ajustes da família |
| `GET/POST` | `/api/v1/workspaces/{id}/members` | lista/convida cuidadores (papel `owner`/`caregiver`) |
| `PATCH/DELETE` | `/api/v1/workspaces/{id}/members/{member_id}` | altera papel/remove acesso |
| `GET/POST` | `/api/v1/workspaces/{id}/profiles` | lista/cria perfis de pessoas cuidadas |
| `POST` | `/api/v1/workspaces/{id}/pairing-codes` | gera QR/código de pareamento para um perfil |
| `GET` | `/api/v1/devices` / `/api/v1/workspaces/{id}/devices` | dispositivos pareados/status/último contato |
| `POST` | `/api/v1/devices/{id}/revoke` | revoga dispositivo/tokens |
| `POST` | `/api/v1/support/sessions` / `GET /{id}` / `DELETE /{id}` | sessão de suporte temporária (≤ 30 min, auditada) |

- Todas as rotas de configuração remota exigem sessão de cuidador com
  permissão no workspace e device alvo autorizado; o isolamento por
  `workspace_id` é verificado em toda consulta.
- Ações administrativas (remover cuidador, revogar dispositivo, apagar dados,
  mexer em canais/gateways) exigem passo de reautenticação (`step_up`) e
  gravam `AuditLog`.
- Tailscale/SSH não são rotas desta API e não aparecem no caminho do usuário
  comum; sessões de suporte expõem apenas diagnóstico/status e nunca terminal.

### 2.1.1 Configuração remota e sincronização

- O cuidador remoto usa os mesmos endpoints `/profile`, `/reminders`,
  `/contacts`, `/settings/*`, `/channels/*`, `/gateways/*`, `/device-alerts/*`,
  `/settings/ai` com sessão de cuidador + `X-Workspace-Id`/`X-Profile-Id` (ou
  escopo no token); o aparelho da pessoa cuidada usa token de dispositivo.
- Alterações incrementam `version` e `updated_at`; o aparelho sincroniza por
  `GET ...?since=`/`If-None-Match` e recebe `config_changed` por SSE/polling/
  push. Conflitos seguem last-write-wins por campo com log de auditoria.
- O modo legado/Termux mantém os mesmos endpoints `/api/v1` (sem exigir
  Tailscale obrigatório nem conta de cuidador hospedada); o pareamento pode ser
  feito por QR/código do Core legado e o app mostra
  `management_mode: "legacy_termux"` no diagnóstico avançado.

### 2.1.2 Endpoint remoto de IA (configuração e teste)

| Método | Caminho | Descrição |
|---|---|---|
| `GET` | `/api/v1/settings/ai` | descriptor do endpoint de IA efetivo (sem token; `token_masked`/`configured`) + status do último teste |
| `PUT` | `/api/v1/settings/ai` | cuidador configura endpoint: `kind` (`eva_core`/`openai_compatible`), `provider_hint`, `base_url`, `model`, `auth_mode`, `token` (write-only; nunca devolvido), `extra_headers` não sensíveis, `allow_sensitive`, `timeout_ms`; grava `AuditLog` e incrementa `version` |
| `POST` | `/api/v1/settings/ai/test` | testa conexão/autenticação (health/`/v1/models`/`/healthz` ou modelo leve) e devolve `{ok, latency_ms, route, model, error_code?}` sem vazar segredo |
| `DELETE` | `/api/v1/settings/ai` | volta ao endpoint padrão do Core/pareamento |

- Validação de URL: apenas `https://` fora de rede privada/Tailnet; `http://`
  em IP privado/Tailnet exige `allow_insecure_private=true` explícito e aviso
  no Modo Cuidador; bloquear `file://`, loopback do próprio aparelho e
  redirecionamentos para destinos não permitidos.
- O token é write-only/mascarado; nunca aparece em resposta, log, auditoria ou
  exportação. `auth_mode="none"` só permitido em rede privada explícita.
- Se o endpoint for direto (`openai_compatible`), o aparelho pode usar o
  descriptor recebido por pareamento/`settings/ai` sem depender do Core em cada
  mensagem; o Core continua fonte de verdade de configuração/auditoria. Dados
  sensíveis respeitam `allow_sensitive` (bloqueados em HermesGate/`:free`).
- Não existe endpoint para instalar/baixar modelo, OpenCode, Hermes ou runtime
  de IA no aparelho.

### 2.2 Perfil, consentimento e configuração

| Método | Caminho | Descrição |
|---|---|---|
| `GET` | `/api/v1/profile` | perfil da Dona Zete + `persona_version` |
| `PUT` | `/api/v1/profile` | atualiza campos editáveis (cuidador) |
| `GET` | `/api/v1/consents` | lista consentimentos e versões |
| `POST` | `/api/v1/consents` | registra consentimento |
| `POST` | `/api/v1/consents/{id}/revoke` | revoga consentimento e aplica efeitos |
| `GET` | `/api/v1/settings/mobile` | flags do app (`voice_enabled`, `wake_word`, `tts_voice`, etc.) |
| `PUT` | `/api/v1/settings/mobile` | atualiza flags (cuidador) |

### 2.3 Lembretes e medicamentos

| Método | Caminho | Descrição |
|---|---|---|
| `GET` | `/api/v1/reminders` | lista `Reminder[]` (aceita `?since=`/`if-none-match`) |
| `POST` | `/api/v1/reminders` | cria lembrete; valida corte das 21:00 e janela |
| `PUT` | `/api/v1/reminders/{id}` | atualiza (upsert idempotente para `mae-*`) |
| `DELETE` | `/api/v1/reminders/{id}` | remove/desativa |
| `POST` | `/api/v1/reminders/seed-mae` | aplica rotina padrão da mãe (upsert; remove 21h/22h) |
| `GET` | `/api/v1/reminders/log` | histórico paginado (`?limit=50&before=`) |
| `POST` | `/api/v1/reminders/{id}/ack` | ack manual opcional (`tomou`), nunca solicitado à usuária |
| `POST` | `/api/v1/reminders/{id}/delivered` | app informa disparo local (idempotente por `log_id`) |
| `GET/PUT` | `/api/v1/settings/reminders` | `reminders_enabled` global |

**Validação obrigatória no Core (e no app):**
- `kind = "reminder"` com `schedule` `daily@HH:MM` ou `weekly@...` cuja hora
  local ≥ 21 → `422 schedule_after_cutoff` (“lembretes não podem ser a partir
  das 21:00”).
- `start_date` inválida → `400`; `days` < 0 → `400`.
- `GET /api/v1/reminders` devolve `next_run` calculado no fuso local do
  perfil/aparelho e `version`/`updated_at`.

**Exemplo `POST /api/v1/reminders/{id}/delivered`:**

```json
{
  "log_id": "remlog_01J...",
  "task_id": "mae-08h",
  "sent_at": "2026-12-25T08:00:03-03:00",
  "delivered_at": "2026-12-25T08:00:04-03:00",
  "channel": "notification+tts",
  "message": "Zete, são 8 horas...",
  "status": "enviado",
  "late": false,
  "device_id": "0c7f..."
}
```

### 2.4 Resumo diário

| Método | Caminho | Descrição |
|---|---|---|
| `GET` | `/api/v1/daily-summary?date=YYYY-MM-DD` | consulta resumo do dia (ou 404) |
| `POST` | `/api/v1/daily-summary/generate` | gera/reenvia sob demanda (cuidador; `dry_run` possível) |
| `GET/PUT` | `/api/v1/settings/daily-summary` | horário (padrão `21:30`), ativo, destinatários, canais |
| `POST` | `/api/v1/daily-summary/{id}/delivered` | app confirma entrega/atraso quando gerado localmente |

Config padrão:

```json
{
  "enabled": true,
  "time": "21:30",
  "timezone": "America/Bahia",
  "channels": ["telegram", "app"],
  "recipients": ["telegram:<chat_id_mascarado>"],
  "include_location": true,
  "speak": false
}
```

### 2.5 Ajuda, emergência e recados

| Método | Caminho | Descrição |
|---|---|---|
| `POST` | `/api/v1/help/incidents` | registra e dispara incidente (`recado`/`ajuda`/`emergencia`) |
| `GET` | `/api/v1/help/incidents?limit=&status=` | lista incidentes (cuidador) |
| `GET` | `/api/v1/help/incidents/{id}` | detalhe com eventos |
| `POST` | `/api/v1/help/incidents/{id}/events` | eventos do aparelho (ligação iniciada/atendida/não atendeu, SMS, localização, duplicado) |
| `POST` | `/api/v1/help/incidents/{id}/ack` | resposta/ack do cuidador (cancela escalonamento) |
| `POST` | `/api/v1/help/incidents/{id}/cancel` | cancela (autenticado) |
| `POST` | `/api/v1/help/test` | simulação segura (`dry_run` padrão; sem ligar para contatos reais) |
| `GET` | `/api/v1/help/status` | `telegram_ready`, `phone_set`, `matrix_ready`, `listening`, `ajuda_escalate`, `open_request`, `emergency_192:false`, `contacts_configured` (nomes + pending, sem telefone completo) |

**`POST /api/v1/help/incidents`** (chamado pelo app; o Core dispara
Telegram/Matrix e responde; o app cuida das ligações/SMS locais):

```json
{
  "id": "help-20261225-105741-000-1",
  "level": "emergencia",
  "transcript": "Só Corvo!",
  "origin": "voz",
  "battery": {"pct": 67, "charging": false},
  "device_name": "A56 da dona Zete",
  "audio_base64": null,
  "audio_mime": "audio/ogg",
  "location": null,
  "platform": "android"
}
```

Resposta `201`:

```json
{
  "id": "help-20261225-105741-000-1",
  "status": "enviado",
  "duplicate": false,
  "alert": {
    "reply_voice": "Calma, dona Zete, estou aqui com a senhora. Já avisei seu filho agora mesmo. Se for algo grave, ligue para o SAMU, um nove dois.",
    "escalate_after_sec": 0,
    "call_contacts": [
      {"name": "Evandro", "phone": "+55...", "pending": false, "priority": 1},
      {"name": "Ana Paula", "phone": "+55...", "pending": false, "priority": 2},
      {"name": "Amanda", "phone": "+55...", "pending": true, "priority": 3}
    ],
    "send_sms_fallback": true
  }
}
```

Regras:
- O servidor aplica cooldown de 60 s por nível e dedupe de texto de 120 s
  (`dedupe_sec`); se duplicado devolve `200` com `duplicate: true` e o mesmo
  `alert.reply_voice` para o app falar.
- Para `recado`: o app só envia depois da confirmação “sim/pode mandar”;
  `escalate_after_sec = 0`, `call_contacts = []`, nunca SMS/ligação por
  sucesso.
- Para `ajuda`: `escalate_after_sec` = `ajuda_escalate_sec` (padrão 300) — o
  app aguarda resposta do cuidador (evento/ack) antes de iniciar ligações.
- Para `emergencia`: `escalate_after_sec = 0`, ligar imediatamente em sequência.
- O Core envia Telegram no formato de texto puro já existente (título, nível,
  “Ela disse”, hora, bateria, aparelho, instrução de resposta) e áudio se
  enviado; Matrix opcional; localização chega em evento separado.
- `contacts` só são devolvidos para dispositivo com escopo `mobile:help`,
  porque o app precisa discar offline; não retornar em logs/telemetria.
- **Offline/fila:** o app persiste o incidente localmente (status
  `pendente_offline`) antes de tentar a rede, com `Idempotency-Key` =
  `incident_id`; ao reconectar envia `POST /api/v1/help/incidents` com
  `sent_at` original e campo aditivo `queued_offline: true`/`attempts`. O Core
  devolve `200/201` sem duplicar alerta, marca `atrasado` pelo horário original
  e não reativa ligações que já terminaram. Enquanto offline, a UX avisa com
  clareza que o aviso remoto está pendente e que SMS/ligação local estão sendo
  tentados; `/api/v1/help/status` expõe `offline_queue_count` no Modo Cuidador.

**Eventos do incidente** (`POST .../events`):

```json
{
  "event_id": "evt_01J...",
  "type": "call_result",
  "contact_name": "Evandro",
  "phone_masked": "…4766",
  "result": "no_answer",
  "duration_sec": 0,
  "started_at": "2026-12-25T10:57:45-03:00",
  "platform": "android"
}
```

Tipos: `telegram_sent`, `sms_sent`, `call_started`, `call_result`
(`answered`/`no_answer`/`failed`/`in_progress`), `location_sent`,
`location_failed`, `escalated`, `cancelled`, `spoken`. O Core atualiza o log,
avisa o Telegram (“liguei para Evandro … não atendeu. Ligando para o próximo.”)
e para a sequência se o Júnior responder/cancelar.

### 2.6 Localização

| Método | Caminho | Descrição |
|---|---|---|
| `POST` | `/api/v1/location` | envia fix (do botão, `/loc`, alerta ou resumo) |
| `GET` | `/api/v1/location/latest` | última localização conhecida (`stale`, `captured_at`) |
| `GET` | `/api/v1/location/history?limit=` | histórico (cuidador) |
| `POST` | `/api/v1/location/request` | pede ao aparelho uma nova coleta (`trigger=telegram_loc`) |
| `GET` | `/api/v1/location/requests/{id}` | resultado de um pedido pendente |

Fluxo do `/loc` no Telegram (Core):
1. Recebe comando de usuário em `allowed_users`.
2. Se o aparelho estiver conectado a SSE/push, envia `location.request` e
   aguarda até 55 s (`POST /api/v1/location` de volta).
3. Senão/expirou, responde com `GET /latest` marcando
   “pode estar desatualizado” e registra que o aparelho estava offline.
4. Com fix: responde texto (latitude 6 casas, longitude 6 casas, precisão ±m,
   fonte, horário `dd/mm/aaaa hh:mm:ss`, link Google Maps) e `sendLocation`
   nativo. Nunca inventar coordenadas.

**Payload `POST /api/v1/location`:**

```json
{
  "id": "loc_01J...",
  "device_id": "0c7f...",
  "incident_id": null,
  "latitude": -12.9714,
  "longitude": -38.5014,
  "accuracy_m": 81,
  "provider": "gps",
  "source": "gps",
  "captured_at": "2026-12-25T10:58:03-03:00",
  "trigger": "botao",
  "shared_with": ["telegram"]
}
```

Validação: latitude ∈ [-90, 90], longitude ∈ [-180, 180], não aceitar
(0,0) como fix válido, `accuracy_m >= 0`, `source ∈ {gps,network,last}`.
`last` deve vir com `stale: true` se idade > 10 min (ou sempre marcado como
último conhecido).

### 2.7 Alertas do aparelho (bateria/parado)

| Método | Caminho | Descrição |
|---|---|---|
| `GET` | `/api/v1/device-alerts/config` | configuração efetiva (defaults aplicados) |
| `PUT` | `/api/v1/device-alerts/config` | atualiza (cuidador) |
| `POST` | `/api/v1/device-alerts/events` | app reporta alerta gerado localmente (idempotente) |
| `GET` | `/api/v1/device-alerts/events?limit=` | histórico |

Payload de evento:

```json
{
  "id": "dev_01J...",
  "device_id": "0c7f...",
  "type": "battery_low",
  "value": 14,
  "charging": false,
  "occurred_at": "2026-12-25T15:10:00-03:00",
  "notified": true,
  "spoke": false,
  "message": "🔋 EVA: bateria baixa no celular da dona Zete: 14% e sem carregar. Vale pedir para ligar na tomada."
}
```

O Core envia ao Telegram (chat configurado) e devolve `200 {ok:true}`. Se o
app estiver offline, guarda na fila; ao reconectar, envia com o `occurred_at`
original e o Core deduplica por `id`/janela (não alarma duas vezes pelo mesmo
episódio).

### 2.8 Conversa, voz e endpoint remoto de IA

| Método | Caminho | Descrição |
|---|---|---|
| `POST` | `/api/v1/chat` | envia texto/transcrição; resposta síncrona curta ou `pending` |
| `GET` | `/api/v1/chat/result?session_id=&wait_ms=` | busca resposta pendente (modelo Alexa) |
| `POST` | `/api/v1/chat/stream` | opcional: SSE de resposta incremental |
| `POST` | `/api/v1/voice/transcribe` | STT remoto opcional: áudio temporário (≤ 10 MB, ≤ 30 s) → `{text, confidence?}`; nunca fonte de verdade de ajuda/emergência |
| `GET` | `/api/v1/conversations` | lista conversas/sessões (cuidador) |
| `GET` | `/api/v1/conversations/{id}/messages` | mensagens paginadas |
| `POST` | `/api/v1/voice/stop` | sinaliza parada de TTS (também controle local) |

**`POST /api/v1/chat`:**

```json
{
  "session_id": "app:0c7f...",
  "channel": "voice",
  "text": "que horas são",
  "wait_ms": 6000
}
```

Resposta:

```json
{
  "session_id": "app:0c7f...",
  "reply": "Agora são três horas da tarde.",
  "pending": false,
  "route": "opengate",
  "model": "deepseek/deepseek-flash",
  "voice_text": "Agora são três horas da tarde."
}
```

Regras:
- `reply` já sanitizado para fala quando `channel = voice` (sem markdown,
  links, emojis; máx. 600 caracteres para canais de orçamento curto como
  Alexa; para o app, resposta completa sanitizada).
- Trabalho por sessão: se já houver job ativo dentro de 2 min, devolve
  `pending: true` sem cancelar o socorro; ajuda/emergência nunca passa por
  aqui.
- `route`/`model` auxiliam diagnóstico, sem expor chave.
- `wait_ms` padrão 6000, máximo 7000 para voz/Alexa; o app pode usar
  `wait_ms` maior (ex.: 20000) ou SSE se preferir.
- **Cliente do endpoint remoto direto (`kind = openai_compatible`):** quando o
  cuidador configurou gateway/OpenGate/HermesGate remoto, o app chama
  `POST <ai_base_url>/v1/chat/completions` (JSON OpenAI, `model` configurado,
  `messages` com persona/regras da Dona Zete fornecidas pelo Core/contrato,
  `stream: false`; se `stream: true`, tratar chunk único para HermesGate),
  com `Authorization: Bearer <token no cofre>`, `X-Session-Id` quando
  aplicável e **sem `X-Auto-Approve` por padrão**. Trata `429/5xx/timeout`
  com mensagem calma, timeout padrão 20 s (voz 7–10 s) e nunca executa
  ferramentas/OpenCode/Hermes no aparelho. Para testar conexão: `GET
  <base>/v1/models` (OpenGate/HermesGate) ou `GET <base>/healthz`
  (HermesGate). Dados sensíveis não são enviados a endpoint
  `allow_sensitive=false`/HermesGate `:free`.
- **`POST /api/v1/voice/transcribe`:** multipart/áudio temporário ≤ 10 MB/30 s;
  auth de dispositivo com escopo `mobile:ai`; resposta `{"text":"...",
  "confidence":0.9}`; áudio apagado após transcrição (retenção curta só se
  opt-in explícito); erro `503 voice_unavailable` → app orienta repetir/usar
  botão de ajuda, sem STT local por modelo embutido.
- **Offline/erros:** sem rede/endpoint indisponível o app mostra aviso claro e
  não chama IA local; `chat` não é replicado automaticamente como mensagem
  nova ao voltar a rede (o usuário decide “Tentar de novo”); eventos de
  cuidado (ajuda, localização, adesão, alertas de aparelho, resumo) usam a
  fila `outbox` idempotente.

### 2.9 Eventos em tempo real

| Método | Caminho | Descrição |
|---|---|---|
| `GET` | `/api/v1/events` | SSE de eventos do Core para o dispositivo (`text/event-stream`) |
| `GET` | `/api/v1/events/poll?since=<cursor>` | fallback polling para redes que bloqueiam SSE |

Eventos mínimos:
- `caregiver_reply` `{incident_id, text, from_name}` → app fala “Recado do
  Júnior: …” e cancela ligações;
- `location_request` `{request_id, incident_id?}` → app coleta e envia;
- `config_changed` `{kind:"reminders"|"contacts"|"device_alert"|"ai_endpoint"|...}`
  → app ressincroniza (inclusive descritor do endpoint remoto de IA);
- `reminder_test` `{task_id}` → app simula aviso (dry-run, sem tocar contatos);
- `incident_cancelled` `{incident_id}`;
- `daily_summary_ready` `{summary_date}`;
- `ping` heartbeat a cada 25 s.

Autenticação por Bearer no header (ou `?token=` apenas para SSE se o cliente
não permitir header; token de curta duração/uso único melhor). Reconexão com
`Last-Event-ID`.

### 2.10 Telegram, Alexa e administração

| Método | Caminho | Descrição |
|---|---|---|
| `GET` | `/api/v1/channels/telegram/status` | `{running, bot_username, allowed_users_count, error}`; token mascarado |
| `PUT` | `/api/v1/channels/telegram/config` | salva token/allowed_users (escopo `mobile:admin`; token em write-only) |
| `POST` | `/api/v1/channels/telegram/test` | chama `getMe`, devolve username |
| `POST` | `/api/v1/channels/telegram/start` / `/stop` | controla polling no Core |
| `GET` | `/api/v1/channels/alexa/status` | `{configured, token_masked, memory_configured, last_test_ok}` |
| `POST` | `/api/v1/channels/alexa/test` | testa endpoint interno/Alexa com texto de teste |
| `GET` | `/api/v1/gateways` | lista rotas configuradas (sem tokens) + saúde |
| `PUT` | `/api/v1/gateways/{id}` | atualiza rota/modelo/prioridade (`mobile:admin`) |
| `POST` | `/api/v1/gateways/test` | testa conexão (`GET /v1/models`, `/healthz` ou modelo) |
| `GET` | `/api/v1/logs/technical?limit=` | logs técnicos sem PII/token (cuidador) |
| `GET` | `/api/v1/audit?limit=` | auditoria de ações administrativas |
| `POST` | `/api/v1/privacy/export` | gera export JSON e devolve link assinado temporário |
| `POST` | `/api/v1/privacy/delete` | solicita exclusão (confirmação + política de retenção legal) |

**Config Telegram (write-only):**

```json
{
  "token": "123456:ABC...",
  "allowed_users": [123456789],
  "default_chat_id": 123456789
}
```

Resposta nunca devolve o token; `masked_token` no máximo
`123456:••••••••••••••••••••••••••ABC4`.

## 3. Compatibilidade com endpoints internos existentes

Os endpoints atuais do EVA Go continuam existindo nos modos **legado/Termux**
(A56 atual) e **auto-hospedado remoto** para Web UI/scripts/testes no host,
mas **não devem ser expostos diretamente à internet** nem usados pelo app como
API pública. No **Core hospedado padrão** eles não fazem parte do produto
standalone; o app nunca depende deles:

| Endpoint atual | Uso atual | Como a API Mobile v1 se relaciona |
|---|---|---|
| `GET /scheduler/status` | running, reminders_enabled, tasks | `/api/v1/reminders` + `/api/v1/settings/reminders` |
| `GET/POST/PUT/DELETE /scheduler/tasks` | CRUD `ScheduledTask` | `/api/v1/reminders` (mesma validação de corte 21h) |
| `GET /scheduler/reminders` | `reminders_log.json` | `/api/v1/reminders/log` |
| `GET/POST /scheduler/ack?id=` | ack manual opcional | `/api/v1/reminders/{id}/ack` |
| `GET /help/status`, `GET /help/log` | status/log de ajuda | `/api/v1/help/status`, `/api/v1/help/incidents` |
| `POST /help/test?level=` | teste real | `/api/v1/help/test` com `dry_run` padrão |
| `GET/POST /api/alexa/chat`, `/api/alexa/result` | skill Alexa | mantidos no Core; app consulta status/teste, não usa como cliente |
| `GET/PUT /device_alert` (se exposto) / arquivo `device_alert.json` | alertas de aparelho | `/api/v1/device-alerts/*` (adaptador) |
| `GET /config`, `/config/save` | Web UI/config | edição de segredos via `/api/v1/admin` e nunca via app público |
| `POST /telegram/*` | bot Telegram | `/api/v1/channels/telegram/*` |
| `/files`, `/upload`, `/download`, `/terminal` | Web UI/terminal | **bloqueados** para o app/API mobile; não expandir escopo |

## 4. Integração com OpenGate, HermesGate e gateway OpenAI-compatível

> **Onde rodam (QA-16):** OpenCode, Hermes, OpenGate, HermesGate, LLM e
> qualquer runtime de IA rodam **somente no servidor/host remoto** (Eva Core
> hospedado, host da família ou A56 legado), nunca no celular. O app é thin
> client: ou fala com o Eva Core (`/api/v1/chat`), ou, quando o cuidador
> configurar um endpoint remoto direto, fala com o gateway/OpenGate/HermesGate
> por HTTPS usando o contrato OpenAI-compatível (seção 2.8/4.6).

### 4.1 Camada de roteamento no Eva Core

No modo standalone padrão, a configuração de gateways/chaves fica no **Core
hospedado** e é editada pelo cuidador autenticado (com aviso de privacidade e
`allow_sensitive=false` por padrão); no modo auto-hospedado/legado, fica em
`~/.eva/config.json` do host remoto. Em ambos, o app nunca recebe chaves de
provedor embutidas; no endpoint direto opcional, o token fica no cofre do
aparelho e pode ser revogado.

```
chatRequest(session, channel, purpose)
  └─ resolve perfil/rota por prioridade:
       1. rota explícita do canal (alexa_gateway/alexa_model/alexa_api_key
          para Alexa; perfil "voz" para voz; padrão para app/Web)
       2. gateway configurado em ~/.eva/config.json:
          - gateway_mode = "direct": deriva URL do modelo
          - senão: gateway OpenAI-compatível (ex.: AI-gatiator)
       3. OpenGate (se habilitado e acessível)
       4. HermesGate (se habilitado, acessível e permitido para o conteúdo)
  └─ tenta na ordem; em 429/5xx/timeout/recusa → próximo (circuit breaker,
     cooldown, probe) e registra rota/modelo/duração/uso
```

- Timeouts: gateway/OpenGate até `fallback_attempt_timeout` (padrão 5 min)
  para tarefas longas; para voz/Alexa usar orçamento curto (≤ 7–10 s) e
  modelo rápido; nunca deixar ajuda/emergência dependendo do LLM.
- Circuit breaker: cooldown 5 min por modelo/rota com falha; probe 60 s;
  resposta de erro padronizada ao app (`503 gateway_unavailable`).
- Saúde: `GET /api/v1/gateways` testa `GET /v1/models` (OpenGate/HermesGate) ou
  endpoint base; para HermesGate `GET /healthz`.

### 4.2 Contrato com gateway OpenAI-compatível (AI-gatiator/API direta)

`POST <gateway>/v1/chat/completions` (ou URL completa configurada em
`gateway`, ex.: `http://localhost:1313/v1/chat/completions`):

```json
{
  "model": "modelo-configurado",
  "messages": [
    {"role": "system", "content": "persona/memória do EVA"},
    {"role": "user", "content": "texto"}
  ],
  "stream": false
}
```

Cabeçalho `Authorization: Bearer <llm_api_key>` quando houver chave; sem
chave em gateway local. Resposta extrai `choices[0].message.content`;
erros `429/5xx/timeout` disparam fallback. Nunca logar corpo inteiro com PII
em produção.

### 4.3 Contrato com OpenGate

Base: `opengate_url` (ex.: `http://127.0.0.1:2211` ou tailnet
`http://100.84.89.38:2211`), token `OPENGATE_TOKEN`/`-token`.

- `GET /v1/models` → lista de modelos disponíveis (`data[].id`).
- `POST /v1/chat/completions` (JSON OpenAI):
  - headers: `Authorization: Bearer <OPENGATE_TOKEN>` (se configurado),
    `X-Session-Id: <session_id>` (continuidade por sessão; `last` só para
    uso explícito), `X-Auto-Approve: true` **apenas** em sessão confiável do
    aparelho da Dona Zete (o OpenGate executa ferramentas no host; não usar
    em sessões de terceiros);
  - modelo pode usar prefixo `opengate/...`; OpenGate aplica `modelOrder`
    com fallback `attemptTimeout`/`cooldown`/`probeTimeout`/`totalTimeout`;
  - `stream: false` para voz/Alexa; SSE suportado para texto se desejado;
  - resposta OpenAI padrão; erros 401/403/429/5xx ou timeout disparam próxima
    rota do Eva Core.
- Segurança: OpenGate é poderoso (executa ferramentas/arquivos no host);
  expor somente na tailnet/localhost com token, nunca na internet pública.
  No modo padrão o app **não** chama OpenGate diretamente (só o Eva Core); no
  modo avançado `openai_compatible` configurado pelo cuidador, o app pode
  chamá-lo remotamente por HTTPS/Tailnet com Bearer no cofre, sem
  `X-Auto-Approve` por padrão e sem expor o host na internet.

### 4.4 Contrato com HermesGate

Base: `hermesgate_url` (padrão `http://127.0.0.1:2212`), token
`HERMESGATE_TOKEN`/`-token`.

- `GET /healthz` → `ok`.
- `GET /v1/models` → somente IDs terminados em `:free`; com `-pick
  round-robin` o HermesGate rotaciona; `auto-free` escolhe um.
- `POST /v1/chat/completions`:
  - `model: "auto-free"` ou id `:free` específico;
  - `stream: false` preferido; `stream: true` devolve SSE com um único chunk
    no final (um disparo `hermes -z` só imprime resposta final), então o app
    deve tratar como resposta única;
  - `Authorization: Bearer <HERMESGATE_TOKEN>` se configurado;
  - `usage` vem do ledger `--usage-file` do hermes.
- **Política de dados:** modelos `:free` podem passar por provedor externo.
  `allow_sensitive` deve ser `false` por padrão; o Core só usa HermesGate
  para perguntas genéricas quando o dono habilitar explicitamente. Nunca
  enviar transcrição de ajuda/emergência, localização, rotina de remédios,
  telefone ou histórico de saúde para HermesGate. O app também aplica esse
  bloqueio quando configurado para endpoint direto HermesGate/`:free`.

### 4.5 Cadeia e observabilidade

- Registrar por requisição: `request_id`, `channel`, `route`, `model`,
  `latency_ms`, `fallback_from`, `tokens` (se disponível), `status`; sem
  conteúdo sensível e sem chaves.
- Usar `alexa_gateway/alexa_model/alexa_api_key` (ou perfil rápido de voz)
  para cumprir ~8 s da Alexa; no A56 o caminho é OpenGate no host via tailnet
  com modelo rápido (ex.: `deepseek/deepseek-flash`), como já verificado.
- Testes de contrato devem simular gateway, OpenGate e HermesGate com servidores
  HTTP locais/fake; nunca chamar APIs reais em teste automatizado.

### 4.6 Modo `openai_compatible` direto no app (opcional)

- Habilitado só no Modo Cuidador (local/remoto autenticado) ou por descritor de
  pareamento; padrão é `eva_core`.
- Campos: `base_url`, `model`, `auth_mode` (`bearer`/`none` só rede privada),
  `token` (write-only, cofre), `extra_headers` não sensíveis (ex.:
  `X-Session-Id`), `timeout_ms`, `allow_sensitive`, `provider_hint`.
- Requisição: `POST <base_url>/v1/chat/completions` com `messages` contendo
  persona/regras de saúde da Dona Zete (versão do Core/contrato), `stream:
  false`; headers `Authorization: Bearer …` quando `bearer`; `X-Session-Id`
  quando aplicável; **não** enviar `X-Auto-Approve` por padrão.
- Resposta: extrai `choices[0].message.content`; sanitiza para fala/TTS;
  `429/5xx/timeout` → mensagem calma + `503 ai_endpoint_unavailable` local,
  sem retry infinito; `401/403` → avisar cuidador e pedir reconfiguração.
- `GET <base_url>/v1/models`/`/healthz` para o botão “Testar conexão”; status
  e `latency_ms` exibidos no Modo Cuidador. STT no modo direto usa o
  reconhecimento nativo do sistema ou, se o endpoint oferecer,
  `POST <base_url>/v1/audio/transcriptions` com áudio temporário; se não
  houver nenhum dos dois, o app avisa e oferece botões de cuidado (sem modelo
  local).
- `X-Session-Id` e `X-Auto-Approve`: ver seção 4.3; o app nunca envia
  `X-Auto-Approve` por padrão e não executa ferramentas no aparelho.
- Segurança: TLS validado; URL sem redirecionamento arbitrário; token mascarado
  e fora de logs/backups/exportação; endpoint `:free` bloqueado para dados
  sensíveis; sem OpenCode/Hermes/LLM no aparelho.

## 5. Contrato da skill Alexa (mantido no Core)

- `POST /api/alexa/chat`
  - Auth: `Authorization: Bearer <token>` (constante; token `EVA_ALEXA_TOKEN`
    ou `alexa_token` em `config.json`; < 24 caracteres → 503).
  - Corpo ≤ 8 KB, `text` ≤ 500 caracteres, `session_id` sanitizado
    `[A-Za-z0-9._:-]` até 64, `wait_ms` padrão 6000/máx 7000.
  - Resposta `{reply, pending, session_id?, error?}`; `reply` limpo para voz
    (sem markdown/links/emojis, máx. 600 caracteres).
- `GET /api/alexa/result?session_id=&wait_ms=` → mesma resposta para job
  pendente (job expira em 2 min; resultado antigo não lido é descartado).
- Listener dedicado `EVA_ALEXA_ADDR` (ex.: `0.0.0.0:11314`) só com essas
  duas rotas; exposto via relay + Tailscale Funnel (host ligado) ou outro
  túnel HTTPS. A Web UI/terminal nunca nesse listener.
- Persona/memória: `EVA_ALEXA_MEMORY` > `alexa_memory` no config >
  `~/.eva/alexa/memory.md` > memória padrão. Modelo rápido via `alexa_*`.
- Lembretes Alexa: skill cria via Reminders API somente dentro de sessão aberta
  e após permissão no app Alexa; horários fixos em `alexa/lambda/config.js`
  (08:00, 14:00, 22:00) — não confundir com a rotina local do app (que corta
  às 21:00). Documentar para o dono que são conjuntos separados.
- Limitações: frase de abertura obrigatória, ~8 s por resposta, sessão fecha
  após silêncio, pendente não sobrevive a restart do Core.

## 6. Contrato do Telegram (mantido no Core)

- Bot API via long polling (`getUpdates`), cliente IPv4, timeout 75 s,
  retry, texto puro (sem `parse_mode`), divisão 4096 caracteres, sem logar
  token (scrub `bot<token>`).
- `allowed_users` vazio = ninguém; comandos só para autorizados; comandos
  desconhecidos logam e respondem ajuda.
- Comandos e respostas: ver FR-10. Interceptor de ajuda lê resposta do Júnior
  (texto/áudio) somente com pedido aberto (< 30 min) e cancela escalonamento.
- Envio de localização nativa via `sendLocation(chat_id, latitude, longitude,
  horizontal_accuracy)`; voz via `sendVoice` multipart OGG/Opus; documento
  via `sendDocument` (fallback WAV).
- O Core expõe status/config via API Mobile v1; o app não faz polling do
  Telegram diretamente e nunca recebe o token do bot.

## 7. Versionamento e compatibilidade

- URL versionada `/api/v1`; campos novos são aditivos; clientes devem ignorar
  campos desconhecidos. Quebra de contrato exige `/api/v2` ou negociação de
  `X-Eva-Api-Version`.
- Respostas incluem `X-Eva-Core-Version`; app registra e bloqueia funções
  incompatíveis com mensagem clara no modo Cuidador.
- Testes de contrato em `docs/specs`/`contract/` (fixtures JSON) devem rodar
  contra servidor fake e contra o Core real em modo teste/dry-run, cobrindo
  tanto o **Core hospedado** (conta do cuidador, pareamento, sync remoto)
  quanto o **modo legado/Termux** (pareamento por código/QR do Core) com o
  mesmo `/api/v1`, e o **endpoint remoto de IA direto**
  (`openai_compatible`) incluindo configuração/teste/segredo mascarado e
  bloqueio de dados sensíveis em `:free`.
