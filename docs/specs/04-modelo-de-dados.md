# 04 — Modelo de dados

## 1. Princípios

- **IDs:** string estável. Para novos registros usar UUID v7 (ou `evt_`/`inc_`/
  `rem_` + timestamp/sequência). Nunca reutilizar ID de solicitação de ajuda
  no mesmo milissegundo.
- **Tempo:** timestamps ISO 8601 com offset (`2026-12-25T10:57:41-03:00`) ou
  UTC `Z` na API; o fuso de exibição é o do aparelho (`America/Bahia` por
  padrão). Guardar `tz_offset` no formato do EVA atual (minutos, positivo =
  oeste de UTC) apenas onde for necessário compatibilidade com JSONs antigos.
- **Offline-first:** app guarda cópia local; Core/endpoint remoto é durável e
  autoritativo para configuração/segredos/IA. Toda entidade sincronizável tem
  `updated_at` e `version` (incremento monotônico) para resolver conflitos.
- **Minimização:** não guardar áudio bruto além do necessário; transcrição
  completa tem retenção curta; localização tem precisão e finalidade
  registradas; tokens nunca em modelo de negócio (apenas cofre seguro).
- **Thin client (QA-16):** não existem entidades de modelo/runtime de IA local;
  o app guarda apenas o **descritor do endpoint remoto de IA** (URL, tipo,
  modelo, política) e a referência ao segredo no cofre do SO.

## 2. Entidades

### 2.1 `Profile` — perfil da usuária principal

| Campo | Tipo | Observação |
|---|---|---|
| `id` | string | ex.: `zete` |
| `workspace_id` | string | família/workspace (suporte a outras pessoas além da Dona Zete) |
| `display_name` | string | `Dona Zete` (tratamento) |
| `full_name` | string | `Maria José` (opcional, restrito) |
| `birth_date` | date? | opcional |
| `city` | string | `Salvador` |
| `timezone` | string | `America/Bahia` |
| `hearing_note` | string? | ex.: `ouve menos do lado esquerdo` |
| `speech_rate` | number | 0.85 (referência) |
| `persona_version` | string | versão da memória/persona |
| `created_at` / `updated_at` | timestamp | |

### 2.2 `Device` — aparelho pareado

| Campo | Tipo | Observação |
|---|---|---|
| `id` | string | UUID do dispositivo |
| `profile_id` | string | FK `Profile` |
| `workspace_id` | string | família/workspace dono do perfil (isolamento multiusuário) |
| `platform` | enum | `android` / `ios` |
| `model` / `os_version` / `app_version` | string | diagnóstico |
| `name` | string | ex.: `A56 da dona Zete` |
| `role` | enum | `principal` (pessoa cuidada) / `cuidador` |
| `management_mode` | enum | `hosted` (padrão standalone) / `self_hosted` (host remoto da família, acessado por rede) / `legacy_termux` (A56 atual). Nunca `embedded`: o app não embute Core/IA |
| `ai_endpoint` | `RemoteAiEndpointConfig?` | endpoint remoto de IA efetivo (URL/tipo/modelo; segredo só no cofre) |
| `enrollment_id` | string? | vínculo criado pelo pareamento QR/código |
| `push_token` | string? | token FCM/APNs (não logar) |
| `last_seen_at` | timestamp? | |
| `permissions_json` | object | estado das permissões (sem dados) |
| `revoked_at` | timestamp? | revogação pelo Core |
| `created_at` | timestamp | |

### 2.3 `EmergencyContact` — contatos de confiança

Equivalente ao `EmergencyContact` atual de `help.json`.

| Campo | Tipo | Observação |
|---|---|---|
| `id` | string | UUID |
| `profile_id` | string | |
| `name` | string | `Evandro`, `Ana Paula`, `Amanda` |
| `phone` | string | E.164 ou formato local; **nunca no repositório** |
| `priority` | int | 1, 2, 3 (ordem de ligação) |
| `pending` | bool | `true` = número a confirmar; não liga |
| `can_receive_summary` | bool | destinatário do resumo 21h30 |
| `relation` | string? | filho, nora, etc. |
| `consent` | `ConsentRecord`? | consentimento de contato para alertas |

### 2.4 `Medication` e `Reminder` — rotina de remédios/agendamentos

Compatível com `ScheduledTask` atual (`kind = "reminder"`).

**Reminder:**

| Campo | Tipo | Observação |
|---|---|---|
| `id` | string | ex.: `mae-06h` (upsert seguro) |
| `name` | string | ex.: `Remédio 6h: Meclin e Hyabak` |
| `kind` | enum | `reminder` (sem LLM) ou `agent_task` |
| `schedule` | string | `daily@HH:MM`, `weekly@DDD-HH:MM`, `every@N`, `every@Nh` |
| `message` | string | texto falado/notificado |
| `message_before` | string? | antes da janela (se vazio, não dispara antes) |
| `message_after` | string? | depois da janela (se vazio, para) |
| `start_date` | date? | `AAAA-MM-DD` |
| `days` | int? | duração (0/ausente = sem fim) |
| `enabled` | bool | |
| `tz_offset` | int | compatibilidade (minutos, positivo = oeste) |
| `workspace_id` | string? | apenas tarefas de agente |
| `task` | string? | prompt (somente `agent_task`) |
| `last_run` / `next_run` | timestamp? | |
| `last_result` / `last_error` | string? | |
| `created_at` / `updated_at` | timestamp | novos |
| `version` | int | sync |
| `created_by` | string | `system`, `caregiver:<id>` |

**Medication** (separado para permitir evoluir sem misturar com agendador):

| Campo | Tipo | Observação |
|---|---|---|
| `id` | string | ex.: `meclin` |
| `name` | string | Meclin |
| `dose_text` | string | `1 comprimido` |
| `instructions` | string? | `1 gota em cada olho`, `depois do café` |
| `schedule_times` | string[] | `["06:00","14:00"]` |
| `start_date` / `end_date` | date? | Prednisona/Labirin: janela de 5 dias |
| `active` | bool | |
| `notes` | string? | nunca prescrever/alterar dose automaticamente |

**Regra:** o app pode exibir `Medication` + `Reminder` fundidos para o
cuidador, mas o disparo usa `Reminder` (determinístico, sem LLM).

**Exemplo da rotina inicial (normalizada, sem dados reais de telefone):**

```json
[
  {
    "id": "mae-06h",
    "name": "Remédio 6h: Meclin e Hyabak",
    "kind": "reminder",
    "schedule": "daily@06:00",
    "message": "Zete, bom dia! São 6 horas. Agora é o Meclin, 1 comprimido, e o colírio Hyabak, 1 gota em cada olho.",
    "enabled": true,
    "tz_offset": 180
  },
  {
    "id": "mae-08h",
    "name": "Remédio 8h: Prednisona, Labirin e Nebilet",
    "kind": "reminder",
    "schedule": "daily@08:00",
    "message": "Zete, são 8 horas. Agora é a Prednisona, 3 comprimidos depois do café, o Labirin e o Nebilet.",
    "message_before": "Zete, são 8 horas. Agora é o Nebilet, depois do café.",
    "message_after": "Zete, são 8 horas. Agora é o Nebilet, depois do café.",
    "start_date": "2026-12-21",
    "days": 5,
    "enabled": true,
    "tz_offset": 180
  },
  {
    "id": "mae-12h",
    "name": "Remédio 12h: AAS Protect e Plavix",
    "kind": "reminder",
    "schedule": "daily@12:00",
    "message": "Zete, são 12 horas. Depois do almoço, é o AAS Protect e o Plavix.",
    "enabled": true,
    "tz_offset": 180
  },
  {
    "id": "mae-14h",
    "name": "Remédio 14h: Meclin e Hyabak",
    "kind": "reminder",
    "schedule": "daily@14:00",
    "message": "Zete, são 14 horas. Agora é o Meclin, 1 comprimido, e o colírio Hyabak, 1 gota em cada olho.",
    "enabled": true,
    "tz_offset": 180
  },
  {
    "id": "mae-20h",
    "name": "Remédio 20h: Labirin e Crestor",
    "kind": "reminder",
    "schedule": "daily@20:00",
    "message": "Zete, são 20 horas. Agora é o Labirin e o Crestor.",
    "message_before": "Zete, são 20 horas. Agora é o Crestor.",
    "message_after": "Zete, são 20 horas. Agora é o Crestor.",
    "start_date": "2026-12-21",
    "days": 5,
    "enabled": true,
    "tz_offset": 180
  }
]
```

> IDs `mae-21h` e `mae-22h` são removidos/desativados: nenhum lembrete a partir
> das 21:00. Os horários de 21h e 22h da planilha permanecem documentados na
> memória (para perguntas da usuária) mas **não** geram lembrete.

### 2.5 `ReminderLogEntry` — histórico de lembretes

Compatível com `~/.eva/reminders_log.json` atual:

```json
{
  "id": "remlog_...",
  "task_id": "mae-08h",
  "name": "Remédio 8h: Prednisona, Labirin e Nebilet",
  "message": "Zete, são 8 horas...",
  "sent_at": "2026-12-25T08:00:03-03:00",
  "delivered_at": "2026-12-25T08:00:04-03:00",
  "channel": "notification+tts",
  "status": "enviado",
  "acked_at": null,
  "retries": 0,
  "device_id": "uuid",
  "source": "mobile",
  "late": false
}
```

Status permitidos: `enviado`, `tomou` (ack manual opcional), `sem_resposta`,
`falhou`. **Nunca** existe fluxo que cobre `tomou` da usuária.

### 2.6 `HelpIncident` e `HelpEvent` — pedidos de ajuda

Compatível com `HelpLogEntry` de `help_log.json`:

```json
{
  "id": "help-20261225-105741-000-1",
  "level": "emergencia",
  "transcript": "Só Corvo!",
  "origin": "voz",
  "channel": "voice",
  "battery": "67% (na bateria)",
  "device_name": "A56 da dona Zete",
  "sent_at": "2026-12-25T10:57:41-03:00",
  "status": "chamada_atendida",
  "events": [
    {"at": "2026-12-25T10:57:42-03:00", "type": "telegram_text_sent"},
    {"at": "2026-12-25T10:57:45-03:00", "type": "call_started", "contact": "Evandro", "phone_masked": "…4766"},
    {"at": "2026-12-25T10:58:03-03:00", "type": "location_sent", "lat": -12.97, "lon": -38.50, "accuracy": 81, "source": "network"}
  ],
  "call_id": "matrix-call-id-opcional",
  "acked_at": "2026-12-25T10:58:10-03:00",
  "reply": "Estou ligando",
  "escalate_at": "2026-12-25T11:02:41-03:00",
  "idempotency_key": "device_id:uuid",
  "created_at": "2026-12-25T10:57:41-03:00",
  "updated_at": "2026-12-25T10:58:10-03:00"
}
```

`origin`: `voz`, `texto`, `botao`, `teste`. `level`: `recado`, `ajuda`,
`emergencia`. Status: `iniciado`, `enviado`, `aguardando_resposta`,
`respondido`, `chamada_atendida`, `fallback_celular`, `falhou`, `duplicado`,
`cancelado`, `pendente_offline` (gerado localmente sem rede e aguardando fila/
retry; ao reconectar vira `enviado`/`atrasado` com `sent_at` original).
Campos adicionais de fila local no app: `delivery_status`
(`pending`/`sent`/`failed`/`acked`), `attempts`, `next_retry_at`,
`offline_warned_at`, `queued_at`. O incidente é persistido localmente antes de
qualquer tentativa de rede; nenhum campo representa IA local.

### 2.7 `LocationFix` — localização

| Campo | Tipo | Observação |
|---|---|---|
| `id` | string | |
| `device_id` | string | |
| `incident_id` | string? | se veio de alerta |
| `latitude` / `longitude` | number | validadas [-90,90]/[-180,180] |
| `accuracy_m` | number | |
| `provider` | string | `gps`/`network`/`passive` |
| `source` | enum | `gps`, `network`, `last` |
| `captured_at` | timestamp | |
| `stale` | bool | true para `last` ou idade > limite |
| `trigger` | enum | `/loc`, `botao`, `ajuda`, `emergencia`, `resumo` |
| `shared_with` | string[] | `telegram`, `matrix`, `app` |

### 2.8 `DeviceAlertConfig` e `DeviceAlertEvent`

Compatível com `~/.eva/device_alert.json`:

```json
{
  "enabled": true,
  "low_pct": 15,
  "critical_pct": 5,
  "rearm_pct": 20,
  "idle_hours": 4,
  "day_start_hour": 8,
  "day_end_hour": 21,
  "motion_threshold": 0.8,
  "check_sec": 60,
  "cooldown_min": 60,
  "speak_start_hour": 7,
  "speak_end_hour": 21,
  "speak_cooldown_min": 30,
  "speak_text": "Dona Zete, a bateria do celular está acabando. Por favor, coloque o celular para carregar.",
  "speak_off": false,
  "telegram_chat_id": 0
}
```

Evento (novo, para log/Telegram):

```json
{
  "id": "dev_...",
  "type": "battery_low",
  "value": 14,
  "charging": false,
  "occurred_at": "2026-12-25T15:10:00-03:00",
  "notified": true,
  "spoke": false,
  "device_id": "uuid"
}
```

Tipos: `battery_low`, `battery_critical`, `phone_idle`, `battery_rearmed`.

### 2.9 `DailySummary` — resumo diário 21h30

| Campo | Tipo | Observação |
|---|---|---|
| `id` | string | `summary:YYYY-MM-DD` (idempotente por dia) |
| `profile_id` / `device_id` | string | |
| `summary_date` | date | dia local |
| `generated_at` | timestamp | |
| `scheduled_for` | timestamp | 21:30 local |
| `status` | enum | `gerado`, `enviado`, `atrasado`, `falhou` |
| `channels` | string[] | `telegram`, `app` |
| `reminders_sent` | object[] | `{task_id,name,time,status}` |
| `help_incidents` | object[] | resumo dos incidentes |
| `device_alerts` | object[] | |
| `last_location` | `LocationFix?` | se compartilhada/opt-in |
| `conversations_summary` | string? | curto, sem transcrição longa |
| `next_day_first_reminder` | object? | `{task_id,time}` |
| `delivered_to` | string[] | IDs mascarados/chat |
| `error` | string? | |

### 2.10 `Conversation`, `Message` e `ChatJob`

- `Conversation`: `id` (ex.: `voz:<device_id>`, `tg:<chat_id>`, `app:<device_id>`), `channel`, `profile_id`, `created_at`, `updated_at`.
- `Message`: `id`, `conversation_id`, `role` (`user`/`assistant`/`system`), `content`, `source` (`text`/`voice`), `created_at`, `meta` (modelo/gateway usado, sem chave), `sanitized_for_voice` (bool).
- `ChatJob` (para canais com orçamento curto, igual Alexa): `session_id`, `status` (`pending`/`done`/`error`), `request_text`, `reply`, `created_at`, `expires_at` (2 min), `error`.

### 2.11 `GatewayProfile` / `GatewayRoute` e `RemoteAiEndpointConfig`

**`GatewayProfile` (servidor/Core, nunca modelo local no app):** representa
configuração de LLM/gateways no Eva Core ou host remoto; o app nunca carrega
OpenCode/Hermes/LLM.

| Campo | Tipo | Observação |
|---|---|---|
| `id` | string | |
| `kind` | enum | `gateway`, `direct`, `opengate`, `hermesgate` |
| `base_url` | string | ex.: `http://127.0.0.1:2211` (no host remoto) |
| `token_secret_ref` | string | referência ao cofre/arquivo, nunca valor na API |
| `model` / `models_fallback` | string / string[] | ex.: `opencode/big-pickle`, `auto-free`, `deepseek/deepseek-flash` |
| `headers` | object | ex.: `X-Session-Id`, `X-Auto-Approve` (só sessão confiável; app não envia por padrão) |
| `timeout_ms` / `total_timeout_ms` | int | |
| `allow_sensitive` | bool | padrão `false` para `hermesgate`/`:free` |
| `enabled` | bool | |
| `priority` | int | ordem de fallback |

**`RemoteAiEndpointConfig` (app — thin client):** configuração do endpoint
remoto de IA usado pelo aparelho; o segredo fica no Keychain/Keystore e é
referenciado por `secret_ref`, nunca no banco/log/QR.

| Campo | Tipo | Observação |
|---|---|---|
| `id` | string | UUID/local |
| `device_id` | string | dono no aparelho |
| `kind` | enum | `eva_core` (padrão) / `openai_compatible` |
| `provider_hint` | enum? | `gateway`, `opengate`, `hermesgate`, `hosted_backend` (só informativo/UI) |
| `base_url` | string | ex.: `https://eva.example.app` ou `https://gateway.casa.example`; validada (HTTPS ou Tailnet/privada com aviso) |
| `model` | string? | modelo preferido (ex.: `auto-free`, `deepseek/deepseek-flash`) |
| `auth_mode` | enum | `device_token` (Core) / `bearer` (gateway/OpenGate/HermesGate) / `none` (rede privada explícita) |
| `token_secret_ref` | string | referência no cofre; valor nunca persistido na tabela |
| `allow_sensitive` | bool | padrão `false` se `hermesgate`/`:free` |
| `extra_headers` | object? | apenas não sensíveis (ex.: `X-Session-Id`); nunca `X-Auto-Approve` por padrão |
| `timeout_ms` | int | padrão 20000 (voz 7000–10000) |
| `source` | enum | `pairing` / `caregiver_remote` / `caregiver_local` |
| `last_test_at` / `last_test_ok` / `last_error_code` | timestamp/bool/string? | diagnóstico sem segredo |
| `version` / `updated_at` | int/timestamp | sync/auditoria |
| `created_by` / `updated_by` | string | `caregiver:<id>` / `system` |

Regras: não há fallback para IA local; endpoint marcado como `:free`/
`allow_sensitive=false` bloqueia transcrição de saúde/localização (envia só
perguntas genéricas ou mostra aviso). Trocar endpoint/URL/token é ação
auditada no Modo Cuidador; `Sair e apagar`/revogação remove o segredo e o
descritor local.

### 2.12 `ConsentRecord`

| Campo | Tipo | Observação |
|---|---|---|
| `id` | string | |
| `subject_type` | enum | `titular` (Dona Zete) / `contato` / `cuidador` |
| `subject_name` | string | |
| `purpose` | string[] | `lembretes`, `ajuda`, `localizacao_alerta`, `resumo_diario`, `telegram`, `alexa`, `endpoint_ia_remoto`, `stt_remoto` |
| `version` | string | versão do texto |
| `granted_at` | timestamp | |
| `granted_by` | string | quem registrou |
| `channel` | enum | `app`, `papel`, `verbal_registrado` |
| `revoked_at` | timestamp? | |
| `evidence_ref` | string? | caminho/ID de comprovante (não áudio bruto no repo) |

### 2.13 `AuditLog`

`id`, `at`, `actor` (`caregiver:<id>`, `device:<id>`, `system`), `action`
(`reminder.create/update/delete`, `contact.update`, `privacy.export/delete`,
`consent.grant/revoke`, `gateway.update`, `help.test`, `caregiver.invite/remove`,
`device.pair/revoke`, `support.start/end`), `target`, `result`,
`ip_hash`/`request_id`, sem segredos/conteúdo sensível desnecessário.

### 2.14 `Workspace`, conta do cuidador e pareamento

Compatível com o modelo standalone (QA-01 decidida): várias famílias/pessoas
cuidadas no mesmo Core hospedado, com isolamento por workspace.

**Workspace (família):**

| Campo | Tipo | Observação |
|---|---|---|
| `id` | string | UUID |
| `name` | string | ex.: `Família Zete` |
| `owner_caregiver_id` | string | proprietário |
| `plan/status` | string | `ativo`, `suspenso` (operacional, sem dados de pagamento no MVP se não houver) |
| `created_at` / `updated_at` | timestamp | |

**CaregiverAccount (cuidador autenticado):**

| Campo | Tipo | Observação |
|---|---|---|
| `id` | string | UUID |
| `email` / `phone` | string? | login (um deles obrigatório; nunca expor em log/lista pública) |
| `auth_methods` | string[] | `otp_email`, `otp_sms`, `password`, `passkey` (MFA opcional) |
| `mfa_enabled` | bool | padrão recomendado para proprietário |
| `status` | enum | `ativo`, `convidado`, `removido` |
| `last_login_at` | timestamp? | |
| `created_at` / `updated_at` | timestamp | |

**CaregiverMembership:**

| Campo | Tipo | Observação |
|---|---|---|
| `id` | string | UUID |
| `workspace_id` / `caregiver_id` | string | |
| `role` | enum | `owner` / `caregiver` (máx. 3 cuidadores no MVP; QA-10) |
| `permissions` | string[] | ex.: `profile.edit`, `reminders.edit`, `contacts.edit`, `channels.edit`, `logs.view`, `privacy.delete` |
| `invited_by` / `accepted_at` | string / timestamp? | |
| `revoked_at` | timestamp? | |

**PairingCode:**

| Campo | Tipo | Observação |
|---|---|---|
| `id` | string | UUID |
| `workspace_id` / `profile_id` | string | destino |
| `created_by` | string | `caregiver:<id>` (ou `system`/Core legado) |
| `code_hash` | string | só hash do código de 6 dígitos; nunca em claro |
| `qr_token_hash` | string | hash do token opaco do QR |
| `expires_at` | timestamp | 10 min |
| `used_at` / `used_by_device_id` | timestamp? / string? | uso único |
| `attempts` | int | bloqueia após 5 |
| `revoked_at` | timestamp? | |

O QR contém apenas endpoint do Core/backend, descritor do endpoint remoto de
IA (tipo/URL/modelo/auth_mode, sem segredos), `pairing_code`/token opaco e
versão mínima; nunca contém senha, token de bot, chave de LLM/Bearer ou dados
de saúde. O token do endpoint direto, se houver, é entregue autenticado no
pareamento ou configurado pelo cuidador e guardado no cofre do aparelho.

**SupportSession (suporte técnico remoto opcional):**

| Campo | Tipo | Observação |
|---|---|---|
| `id` | string | UUID |
| `workspace_id` / `device_id` | string | |
| `requested_by` / `approved_by` | string | cuidador que pediu/aprovou |
| `scopes` | string[] | ex.: `diagnostics.read`, `logs.technical.read` (sem terminal) |
| `expires_at` | timestamp | ≤ 30 min, renovável com nova aprovação |
| `revoked_at` | timestamp? | |
| `audit_ref` | string | `AuditLog.id` |

Tailscale/SSH não fazem parte deste modelo de sessão; quando usados em host
legado/local são ferramenta externa de suporte avançado, sempre com
autorização explícita e fora do caminho do usuário comum.

## 3. Armazenamento local (app)

- **Banco:** SQLite criptografado no app KMP (SQLCipher com SQLDelight ou Room
  KMP, conforme decisão de implementação), chave aleatória 256 bits guardada no
  Keychain/Keystore.
- **Tabelas mínimas:** `profiles`, `devices_local`, `contacts_cache`,
  `reminders`, `reminder_logs`, `medications`, `incidents`, `incident_events`,
  `location_fixes`, `device_alert_config`, `device_alert_events`,
  `daily_summaries`, `conversations`, `messages`, `outbox`, `consents`,
  `audit_log`, `caregiver_session_meta` (só metadados; tokens no cofre),
  `update_state`, `support_session_cache`, `ai_endpoint_config` (descritor sem
  segredo; tokens no Keychain/Keystore), `kv_meta` (versões/etags).
- **Sem dados de IA local:** não há tabela/arquivo de modelo, pesos,
  vocabulário, embeddings, índice vetorial ou cache de inferência no aparelho;
  apenas histórico de mensagens/respostas dentro da retenção e `outbox`.
- **Modo de gestão local:** `management_mode` (`hosted`, `self_hosted`,
  `legacy_termux`), `core_url` e o descritor do endpoint remoto de IA
  descobertos no pareamento ficam em `kv_meta`/config cifrada; o usuário comum
  nunca digita URL ou token (o cuidador pode configurar endpoint remoto de IA
  no Modo Cuidador).
- **Fila offline:** `outbox` guarda eventos de cuidado (incidente de ajuda,
  localização, log de adesão, evento de aparelho, resumo) com payload cifrado,
  `attempts`, `next_attempt_at` e `Idempotency-Key`; limite de tamanho e
  expurgo de itens antigos com marcação `atrasado`, sem reenvio como novo.
- **Arquivos temporários:** áudio gravado em diretório temporário privado,
  apagado após envio/transcrição ou em até 24 h; nunca em pasta pública e nunca
  acumulado em fila grande (limite de tamanho/expurgo).
- **Backup:** excluir dados sensíveis de backup automático não criptografado
  (`NSURLIsExcludedFromBackupKey`/`android:allowBackup=false` ou regras de
  exclusão); exportação só manual e autenticada; token de endpoint direto nunca
  vai para backup não criptografado.

## 4. Armazenamento no Eva Core

### 4.1 Compatibilidade com arquivos atuais e modo hospedado

No **modo standalone padrão (Core hospedado)**, a fonte de verdade é o banco
relacional do operador, particionado por `workspace_id`/`profile_id` (contas,
cuidadores, dispositivos, pareamento, suporte, auditoria, retenção,
configuração de gateways/endpoint de IA) com segredos em cofre/arquivo `0600` e
isolamento entre famílias. Os arquivos abaixo continuam sendo lidos/gravados no
**modo legado/Termux** (A56 atual) e no **modo auto-hospedado remoto**, para
não quebrar o EVA em Termux/Web. Nenhum desses arquivos/segredos de servidor é
copiado para o app:

| Arquivo | Uso | Migração/nota |
|---|---|---|
| `~/.eva/config.json` | gateway/modelo/chaves, `voice_*`, `reminders_enabled`, `alexa_*` | manter chaves; nunca retornar segredos na API |
| `~/.eva/scheduler.json` | `[]ScheduledTask` | manter formato; adicionar `updated_at`/`version` opcionais |
| `~/.eva/reminders_log.json` | `[]ReminderLogEntry` | manter campos; adicionar `id`/`delivered_at`/`channel`/`device_id` opcionais |
| `~/.eva/help.json` | tempos, contatos, `device_name`, `telegram_*` | manter; contatos de emergência normalizados |
| `~/.eva/help_log.json` | `[]HelpLogEntry` | manter; eventos estruturados opcionais |
| `~/.eva/device_alert.json` | configuração dos alertas | manter |
| `~/.eva/telegram.json` | token + `allowed_users` | nunca expor token completo |
| `~/.eva/matrix.json` | opcional Matrix | manter |
| `~/.eva/alexa/memory.md` | persona/memória da mãe | única fonte de persona |
| `~/.opengate/config.json` / `~/.hermesgate/config.json` | gateways no host remoto | nunca vão para o app; endpoint direto configurado no Modo Cuidador usa apenas URL/token no cofre |

### 4.2 Modelo relacional recomendado no Core (SQLite/Postgres)

Para a API Mobile v1, recomenda-se um banco relacional (SQLite no aparelho/host
pequeno/legado, Postgres no Core hospedado multiusuário) com tabelas
espelhando as entidades acima — incluindo `workspaces`, `caregiver_accounts`,
`caregiver_memberships`, `pairing_codes` e `support_sessions` — e
**adaptadores de compatibilidade** que leem/escrevem os JSONs existentes no
modo auto-hospedado remoto/legado. Regras:

1. Toda escrita via API Mobile v1 atualiza o banco e os arquivos de
   compatibilidade na mesma transação lógica (ou job idempotente de outbox).
2. IDs de tarefas (`mae-06h` etc.) permanecem os mesmos para upsert não
   duplicar rotina.
3. Logs são append-only; expurgo por retenção configurável (ver seção 5).
4. Segredos (`telegram_token`, `alexa_token`, `llm_api_key`, tokens OpenGate/
   HermesGate, `recipient_phone` etc.) ficam em arquivos 0600 ou variáveis de
   ambiente/cofre; a API retorna apenas metadados (`configured: true`,
   `masked: "123456:••••ABC4"`). Quando o cuidador configurar um endpoint
   remoto de IA direto no aparelho, o token desse endpoint é um segredo de
   dispositivo no Keychain/Keystore (referenciado por `token_secret_ref`), nunca
   incluído em exportação, log, QR ou banco de negócio.

## 5. Retenção e expurgo (proposta)

| Dado | Retenção padrão | Configurável? |
|---|---|---|
| Lembretes (definições) | enquanto ativos + 1 ano após desativação | sim |
| Log de lembretes | 500 entradas / 12 meses | sim |
| Incidentes de ajuda (metadados) | 300 entradas / 12 meses | sim |
| Transcrição/áudio de pedido de ajuda | 90 dias (metadados 12 meses) | sim; mínimo para auditoria |
| Fixes de localização | 90 dias (último fix sempre disponível para `/loc`) | sim |
| Eventos de alerta do aparelho | 90 dias | sim |
| Resumos diários | 12 meses | sim |
| Conversas | 90 dias ou limite de tamanho | sim |
| Logs técnicos | 30 dias, sem PII/token | sim |
| Consentimentos/auditoria | 5 anos após revogação (obrigação legal) | não |
| Códigos de pareamento | 24 h após expiração/uso (depois só hash/auditoria) | não |
| Contas de cuidador e sessões | enquanto ativas + 90 dias após remoção (auditoria) | sim |
| Sessões de suporte | 30 dias de trilha (metadados), expiram em ≤ 30 min | não |

Expurgo deve rodar diariamente no Core e no app (job local idempotente) e
respeitar pedidos de exclusão LGPD (ver documento 07).

## 6. Migrações e versionamento

- `schema_version` no Core e no app; migrações SQL incrementais e backup
  antes de migrar.
- Exportação/importação JSON com `schema_version`, validação de campos e
  recusa de segredos em claro.
- Ao atualizar o app, nunca perder lembretes/contatos/consentimentos; se uma
  migração falhar, manter backup e iniciar em modo seguro exibindo aviso no
  Modo Cuidador (sem apagar dados).
