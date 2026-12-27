# 10 — Prompts e tarefas prontos para geração de código

> Use estes prompts em ordem (um por PR/etapa). Cada prompt assume que o
> gerador leu os documentos 01–09. Sempre exigir: código compilando, testes
> unitários, nenhum segredo no repositório, nenhuma mudança fora do escopo e
> nenhum comando que instale algo em celular. Quando um prompt tocar o Eva
> Core Go, manter `go test ./...` passando; quando tocar o app KMP, manter
> `./gradlew :shared:allTests` (ou equivalente) e o build Android passando,
> com build/shell iOS validado na fase de iOS.

## Prompt 0 — Contexto comum (anexar a todos os prompts)

```text
Você é um engenheiro sênior gerando código para a Eva Mobile (Kotlin
Multiplatform + Compose Multiplatform no Android e iOS: Android nativo em
Kotlin primeiro, camada fina em Swift no iOS depois) e para a API Mobile v1 do
Eva Core (Go existente, com modo hospedado padrão e compatibilidade com o modo
legado/Termux no A56). Leia antes:
docs/specs/README.md, 01-visao-personas-rotina.md, 02-requisitos-funcionais.md,
03-arquitetura-plataformas.md, 04-modelo-de-dados.md, 05-api-contratos-gateways.md,
06-ux-acessibilidade.md, 07-seguranca-lgpd.md, 08-testes-criterios-aceite.md,
09-fases-marcos.md.

Regras invioláveis:
- Textos/UX em português do Brasil; persona da Dona Zete (87 anos, Salvador,
  pós-AVC, ouve menos do lado esquerdo): fala lenta, frases curtas, sem artigo
  antes de nomes, sem markdown/links/emojis na fala, resposta completa.
- Lembretes de remédio são determinísticos, sem LLM, envio único, sem
  perguntar "já tomei?", sem confirmação obrigatória; nenhum lembrete a partir
  das 21:00.
- Nada de detecção de queda por acelerômetro.
- Emergência/ajuda/recado são classificados por regras determinísticas
  (porte fiel de internal/help/classify.go); o LLM nunca decide emergência.
- O app não contém chaves de LLM, token de bot Telegram, token Alexa ou senha
  Matrix; tudo isso fica no Eva Core (hospedado por padrão no modo standalone,
  ou local/legado), exposto via /api/v1 autenticada.
- Usuário comum nunca precisa de Termux, terminal, scripts, SSH, URL de
  servidor, token ou edição de arquivos: instalação por loja/APK com onboarding
  guiado, pareamento por QR/código do cuidador, permissões explicadas passo a
  passo e atualização automática. Termux é apenas modo legado/avançado no A56
  atual e suporte técnico remoto.
- Configuração remota do cuidador é segura e autenticada (conta com OTP/senha,
  papéis, sincronização por HTTPS comum); Tailscale/SSH são opção avançada de
  suporte, nunca requisito.
- UI e domínio compartilhados em Kotlin Multiplatform + Compose Multiplatform;
  Android nativo em Kotlin primeiro, iOS depois com camada fina em Swift para
  chamadas/SMS, segundo plano, notificações, TTS, GPS e wake word. Flutter não
  é obrigatório.
- Não implemente o que não está no escopo da tarefa; não instale nada em
  celulares; não faça commit de arquivos de segredo (configs com token, .env,
  secrets.js, matrix.json).
- Preserve o comportamento existente testado no EVA atual; onde iOS/Android
  limitar, implemente fallback explícito e registre no diagnóstico.
- Escreva testes para regras de negócio e critérios de aceite da tarefa.
```

## Prompt 1 — Projeto KMP + Compose, tema acessível e navegação por modos (F0)

```text
Crie em `mobile/` o projeto Kotlin Multiplatform + Compose Multiplatform
inicial (Android 10+/API 29+ primeiro; shell iOS 16+ depois na fase de iOS)
com:
- `shared/` com domínio e UI Compose em `commonMain`, `androidMain`, `iosMain`
  e `commonTest`; `androidApp/` nativo Kotlin com MainActivity Compose;
  `iosApp/` com shell SwiftUI/Compose e camada Swift fina vazia.
- Estrutura de pastas do doc 03 (`core`, `domain`, `platform`, `features`,
  `ui` com textos pt_BR), build Android limpo e testes comuns passando.
- Telas iniciais: `OnboardingPage` (escolha “Sou cuidador”/“Vou usar a Eva”,
  QR/código, permissões passo a passo), `ZeteHomePage` (4 ações grandes:
  Falar com a Eva, Preciso de ajuda, Lembretes de hoje, Mandar minha
  localização; rodapé último recado/Parar voz) e `CaregiverGate` (PIN/biometria
  + placeholder das abas do doc 06 + “Adicionar aparelho”).
- Widgets reutilizáveis acessíveis: `BigActionButton` (ícone+rótulo+semântica
  TalkBack/VoiceOver), `StatusCard`, `EmergencyCard`, com testes de UI
  Compose verificando rótulos, tamanho mínimo e navegação por leitor de tela.
- Suporte a escala de fonte 200% sem overflow (teste de UI Compose).
- Gestão de estado/DI simples em `commonMain` (sem lógica de negócio ainda;
  dados fictícios marcados como demo).
Critério: testes comuns passam; build Android (debug) compila; nenhuma tela
do fluxo comum menciona Termux/terminal/SSH/URL/token; shell iOS compila ou
tem limitação registrada em ADR (iOS é fase seguinte).
```

## Prompt 2 — Camada de plataforma (Kotlin Android / Swift iOS fina) e interfaces KMP (F0)

```text
Implemente em `mobile/` as interfaces Kotlin esperadas em
`shared/src/commonMain/kotlin/platform/` (expect/actual) e implementações
nativas mínimas:
- `ReminderScheduler`: agendar/cancelar/reaplicar lembrete local (Android:
  AlarmManager exato + fallback WorkManager + BOOT_COMPLETED; iOS: Swift fino
  com UNUserNotificationCenter e ações "Ouvir de novo"/"Parar voz").
- `NotificationCenter`: canais Android ("Remédios", "Emergência", "Alertas do
  aparelho"), permissão runtime Android 13+; Swift para autorização/ações iOS.
- `SpeechEngine`: TTS pt-BR (Android TextToSpeech, stream MUSIC; iOS
  AVSpeechSynthesizer pt-BR, rate lento), volume relativo e evento de
  conclusão; no Android subir volume de mídia para 80% se abaixo.
- `LocationSource`: contrato getCurrent(policy gps→network→last, timeouts
  30/15/10s) com implementação nativa (FusedLocation/LocationManager; Swift
  CLLocationManager) e fake para testes.
- `Telephony`/`SmsSender`: interfaces + implementações Android (Intent
  ACTION_CALL/ACTION_DIAL, SmsManager) e iOS (tel:, sms: assistido em Swift).
- `MotionSource`: atividade/movimento apenas para celular parado; PROIBIDO
  detectar queda.
- `SecureStore`: Keychain/Keystore via expect/actual; `HttpClient` Ktor com
  TLS validado e `Idempotency-Key`/retry.
- `AppUpdateChecker`: verificação de versão/assinatura para APK sideload e
  link para loja; nunca baixar/executar código dinâmico.
Inclua testes unitários dos fakes/contratos e um teste de integração manual
documentado; não peça permissões ainda, apenas declare strings de uso em
Info.plist/AndroidManifest conforme doc 07. Android primeiro; iOS recebe
implementações Swift finas com stubs documentados para a fase de iOS.
Critério: testes comuns passam; build Android compila; interfaces isolam
100% do código de sistema.
```

## Prompt 3 — Domínio de ajuda (classificador) com paridade Go (F3)

```text
Porte fielmente `internal/help/classify.go` para Kotlin comum em
`mobile/shared/src/commonMain/kotlin/domain/help/classifier.kt`
(normalização sem acento/pontuação, remoção de wake "oi/ei/olá/boa eva",
prioridade emergência > recado > ajuda, frases de emergência/ajuda, tolerância
fonética de "socorro"/"só corro" em fala curta, "caí" acentuado, "me ajuda
a/com" não alerta, prefixos de recado incluindo "mas", ParseConfirm sim/não).
Crie `commonTest` com os vetores do doc 08 e todos os casos de
`internal/help/classify_test.go` (incluindo acentos, maiúsculas, ruído,
"primeiros socorros", "Só Corvo!", "emergência", "me socorre", "me ajuda a
ligar a TV"). Adicione um teste de paridade que lê um fixture JSON
compartilhado se possível.
Critério: 100% dos vetores passam; nenhuma chamada de rede/LLM no pacote;
sem dependência de Android/iOS.
```

## Prompt 4 — Domínio de lembretes: corte 21h, janela e cálculo de próximo disparo (F1)

```text
Implemente `mobile/shared/src/commonMain/kotlin/domain/reminders/scheduler.kt`
com:
- modelo `Reminder` do doc 04 (compatível com ScheduledTask do Go);
- `calcNextRun(schedule, tzOffset, now)` para daily@HH:MM, weekly@DDD-HH:MM,
  every@N, every@Nh, respeitando `start_date` e `days` e `message_before/after`
  (regras de internal/server/reminder.go);
- validação `scheduleAllowed`: nenhum lembrete de remédio (`kind=reminder`)
  com hora local ≥ 21:00;
- `reminderText(t, at)` para janela de datas;
- upsert idempotente por id; geração da rotina padrão da mãe
  (mae-06h/08h/12h/14h/20h; sem 21h/22h; Prednisona/Labirin 5 dias com
  mensagens before/after);
- política de atraso: no máximo 1 disparo perdido ao religar dentro de 15 min
  e antes das 21h.
Crie testes unitários extensos (virada de dia/ano/fuso -03:00, dias=5,
schedule blocked, reaplicação idempotente) equivalentes a
internal/server/reminder_test.go.
Critério: testes passam; domínio Kotlin comum sem dependência de Compose ou
Android/iOS.
```

## Prompt 5 — Notificações/TTS de lembretes e histórico (F1)

```text
Ligue o domínio de lembretes à camada de plataforma em
`mobile/shared/src/commonMain/kotlin/features/reminders/`:
- ao disparar, publicar notificação de prioridade alta com texto completo,
  tocar/vibrar, falar via TTS (se habilitado), registrar `ReminderLogEntry`
  local com `status=enviado` (sem "já tomei?", sem reenvio, sem confirmação);
- botão/ações "Ouvir de novo" e "Parar voz";
- salvar log em SQLite cifrado (SQLDelight/Room KMP + SQLCipher ou
  equivalente) e enfileirar `POST /api/v1/reminders/{id}/delivered` no outbox
  idempotente;
- rotina padrão da Dona Zete carregada no primeiro uso após consentimento
  (ou pelo pareamento/conta do cuidador);
- tela "Lembretes de hoje" acessível (texto grande + ouvir de novo) e tela
  do Modo Cuidador para editar/ativar/desativar/testar (teste local dry-run),
  funcionando local e sincronizada com o backend.
Crie testes de unidade com fakes (disparo único, log, corte 21h, janela de
5 dias, offline, retomada) e testes de UI Compose da tela.
Critério: AC-03.1–03.8 (exceto reboot real) cobertos; sem rede obrigatória.
```

## Prompt 6 — Alertas de bateria baixa e celular parado (F4)

```text
Implemente `mobile/shared/src/commonMain/kotlin/domain/device_alerts/monitor.kt`
portando a lógica de internal/server/devicealert.go:
- bateria: low_pct=15, critical_pct=5, rearm_pct=20, cooldown 60min,
  histerese ao carregar/≥20%; fala das 7h às 21h (cooldown 30min, texto padrão
  "Dona Zete, a bateria do celular está acabando. Por favor, coloque o celular
  para carregar.", speak_off);
- parado: idle_hours=4, janela 8–21h, noite não conta, dia novo zera,
  detecção por atividade/último uso (Android pode usar acelerômetro bruto se
  necessário; iOS CMMotionActivity; NUNCA detectar queda), uma notificação
  por episódio/cooldown 60min;
- eventos `DeviceAlertEvent` e envio ao Core `POST /api/v1/device-alerts/events`
  via outbox idempotente; Telegram é enviado pelo Core;
- tela de configuração no Modo Cuidador com defaults e explicação de
  limitações de background por plataforma (Android primeiro; iOS documentado).
Testes com relógio/estado injetáveis cobrindo todos os AC-09.1–09.6.
Critério: testes passam; nenhuma API de detecção de queda importada.
```

## Prompt 7 — Resumo diário 21h30 (F1/F4)

```text
Implemente:
- no Eva Core (Go): `GET /api/v1/daily-summary`, `POST /api/v1/daily-summary/generate`,
  `GET/PUT /api/v1/settings/daily-summary`, agendador diário 21:30 (fuso
  America/Bahia/configurável), composição com reminders_log (status enviado,
  sem adesão), help_log, device alerts, última localização se permitida,
  resumo curto de conversas, próximo lembrete do dia seguinte, ids
  `summary:YYYY-MM-DD`, envio Telegram ao(s) destinatário(s) e status
  gerado/enviado/atrasado/falhou; idempotente e fila se offline; funciona no
  Core hospedado padrão e no legado local;
- no app (Kotlin comum/Compose): tela do resumo no Modo Cuidador,
  configuração (ligar/desligar, horário 21h30, canais/destinatários, incluir
  localização, speak=false) e botão "Gerar resumo de teste" em dry_run.
Testes unitários com relógio fake e servidor fake; garantir que o corte 21h
dos remédios não bloqueia o resumo.
Critério: AC-04.1–04.5 cobertos.
```

## Prompt 8 — API Mobile v1 no Eva Core: conta do cuidador, pareamento, workspace e sync (F0/F1)

```text
No repo Go existente, adicione um pacote `internal/mobileapi` (ou equivalente)
e registre a API `/api/v1` conforme doc 05, sem quebrar endpoints atuais nem o
modo legado/Termux:
- **Modo hospedado padrão:** banco relacional (SQLite local/Postgres
  hospedado) com `workspaces`, `caregiver_accounts`, `caregiver_memberships`,
  `pairing_codes`, `support_sessions`, isolamento obrigatório por
  `workspace_id`; segredos fora do repo (arquivo 0600/env/cofre);
- auth de dispositivo: `/health`, `/auth/pair` (código 6 dígitos/QR token
  gerado pelo cuidador, expira 10min/5 tentativas), `/auth/refresh`,
  `/auth/logout`, `/device` (GET/PATCH); tokens com escopo/hash, comparação em
  tempo constante, rate limit;
- conta do cuidador: `/caregiver/auth/register`, `/otp/request`,
  `/otp/verify`, `/login`, `/refresh`, `/logout` (OTP/senha, MFA opcional,
  sessões revogáveis); `/workspaces` (lista/cria), membros (`owner`/
  `caregiver`, máximo 3 no MVP), perfis, `/pairing-codes` (gera QR + código de
  6 dígitos; hash no banco; uso único), `/devices`/revogação, `/support/sessions`
  (≤30min, auditada, sem terminal/SSH);
- perfil/consentimentos/settings; CRUD reminders com validação corte 21h,
  seed-mae idempotente, log, ack opcional, delivered; settings reminders
  travando com config.json existente;
- SSE `/events` (heartbeat 25s) + `/events/poll`; sync `version`/`ETag` para
  configuração remota; auditoria (`AuditLog`) e step-up em ações
  administrativas;
- **compatibilidade legado/Termux:** adaptadores que leem/escrevem
  `~/.eva/*.json`, `/admin/pairing-codes` e endpoints atuais continuam
  funcionando no A56/host; `management_mode` na resposta de pareamento;
- erros padronizados, `Idempotency-Key`, CORS desnecessário, limite de corpo,
  logs sem PII/token; testes HTTP com httptest cobrindo 401/403/409/422/429,
  isolamento entre workspaces, pareamento expirado/5 tentativas, papéis e
  revogação.
Atualize o start do servidor para rodar em modo hospedado e também local/legado
por config/env, sem expor Web UI/terminal na internet pública.
Critério: `go test ./...` passa; testes novos cobrem contrato e isolamento;
nenhum segredo em log.
```

## Prompt 9 — Ajuda, emergência, localização e ligações (F3)

```text
Implemente o fluxo de ajuda/emergência ponta a ponta:
- Core (Go): `POST /api/v1/help/incidents`, GET/detalhe/events/ack/cancel,
  `/help/test` com dry_run padrão, `/help/status`; integração com Telegram
  (texto puro, áudio OGG/Opus ou WAV, localização texto+pin, cooldown 60s,
  dedupe 120s, interceptor de resposta do Júnior texto/áudio), Matrix
  opcional existente, contatos `emergency_contacts` com ordem Evandro/Ana
  Paula/Amanda configurável; notificação de eventos de ligação ao Telegram;
  comandos `/loc`/`/localizacao` consultando aparelho via evento/polling e
  fallback último local;
- App (Kotlin comum/Compose + camada plataforma Android Kotlin; iOS Swift
  fina depois): tela/serviço de emergência (voz, botão, texto), resposta calma
  exata do doc 01, envio de incidente, captura de áudio opcional, busca de
  localização em paralelo (até 90s), sequência de ligações Android
  (CALL_PHONE -> registrar call_started/call_result; timer/registro) e iOS
  assistida (tel: com botões grandes/fala), fallback SMS conforme plataforma,
  leitura de "Recado do Júnior" com bipe/cancelamento, outbox offline
  idempotente;
- proibir explicitamente ligar para 192 automaticamente.
Testes: paridade de classificador, fluxo com Core fake, idempotência, dry-run
sem contatos reais, eventos/ack/cancelamento, limite 90s de GPS.
Critério: AC-07, AC-08, AC-12 (ajuda) cobertos em testes; nenhum teste usa
números reais.
```

## Prompt 10 — Voz, wake word, TTS/STT e chat com gateways (F2)

```text
Implemente:
- App Android (Kotlin nativo + serviço): foreground service "Eva está ouvindo"
  (tipo microphone) com wake words configuráveis ("oi_eva"/"eva"/"boa eva"),
  VAD, STT local/fallback, bipe, subir volume de mídia para 80% no wake, fila
  de fala serializada, eco suprimido, agente em background uma pergunta por
  vez, socorro tratado na hora, botões "Parar voz"/"Ouvir de novo", tela de
  status/desligar;
- App iOS (fase seguinte, camada Swift fina): botão de escuta, Shortcuts/App
  Intents "Oi Eva", STT/TTS nativos, mensagens claras de limitação; nada de
  prometer escuta em background;
- App (Kotlin comum): sanitização de fala (sem markdown/links/emojis/código,
  resposta completa; limite 600 para canais curtos), cliente `POST /api/v1/chat`
  + polling `/chat/result` (wait_ms configurável) via Ktor;
- Core: `/api/v1/chat`, `/chat/result`, `/voice/stop`, integração com
  gateway/OpenGate/HermesGate conforme doc 05 (Bearer, headers, X-Session-Id,
  X-Auto-Approve só sessão confiável, auto-free/:free, SSE chunk único,
  circuit breaker/fallback, health/test endpoints, allow_sensitive=false para
  HermesGate, perfis alexa_*/voz rápidos); manter `/api/alexa/chat` e
  `/api/alexa/result` intactos.
Testes com servidores fake para cada gateway, timeout/429/5xx/fallback,
sanitização, ausência de segredo em log e paridade de vetores de fala.
Critério: AC-05, AC-06, AC-11 passam em testes; app não contém chaves.
```

## Prompt 11 — Telegram completo e integração Alexa no modo Cuidador (F4)

```text
Garanta no Core todos os comandos e comportamentos do Telegram (texto puro,
IPv4, scrub de token, allowed_users obrigatório, divisão 4096, /start /new
/status /workspace /goal /fale /volume /lembretes-on/off /loc /localizacao,
resposta do Júnior lida em voz alta) e exponha status/config/test via
`/api/v1/channels/telegram/*` com token write-only/mascarado.
Mantenha o endpoint Alexa e o listener dedicado (EVA_ALEXA_ADDR) com token
≥24 chars, limites, resposta limpa, memória `~/.eva/alexa/memory.md` e modelo
rápido `alexa_*`; exponha status/teste em `/api/v1/channels/alexa/*`.
No app, tela "Canais" no Modo Cuidador (local e remoto autenticado) com status,
mascaramento, testar conexão, abrir chat do Telegram (deep link) e avisos de
limitações (Alexa separada, E2E etc.).
Testes: handlers Telegram (allowed_users, comandos, resposta aberta),
Alexa (401/503/limites/pending), nenhum token em log/resposta.
Critério: AC-06, AC-10 e AC-13.2 (canais) cobertos.
```

## Prompt 12 — Modo Cuidador completo, conta remota, privacidade/LGPD e diagnóstico (F5)

```text
Implemente no app (Kotlin comum/Compose) e no Core (Go):
- Modo Cuidador com todas as abas do doc 06 (perfil, remédios, contatos,
  canais, inteligência/gateways, localização, alertas do aparelho, resumo
  diário, privacidade, sobre, diagnóstico, aparelhos e cuidadores,
  atualizações, suporte), PIN/biometria, bloqueio por inatividade,
  confirmação de ações sensíveis e AuditLog;
- onboarding standalone completo: “Sou cuidador” (conta/OTP/perfil) e “Vou
  usar a Eva” (QR/código do cuidador), permissões passo a passo, teste
  `dry_run` e tela final; nunca pedir Termux/terminal/script/SSH/URL/token;
- **conta do cuidador e configuração remota:** login/OTP/MFA opcional,
  workspaces, até 3 cuidadores, papéis/permissões, “Adicionar aparelho” com
  QR/código de 6 dígitos, sincronização `version`/`ETag` por HTTPS, respostas
  do cuidador lidas no aparelho, revogação de dispositivo/sessão e auditoria;
  Tailscale/SSH apenas em “Avançado/Legado”;
- **modos de Core:** hospedado padrão provisionado no onboarding; modo
  local/legado (A56/Termux) compatível por QR/endpoint em “Avançado/Legado”,
  sem contaminar o fluxo comum;
- **atualizações:** verificação de versão para APK sideload, “Atualizar
  agora” assinado, migração transacional preservando dados; loja automática;
- **suporte:** exportar diagnóstico sem PII/segredos, código de suporte,
  sessão temporária (≤30min) consentida/revogável/auditada, sem terminal;
- consentimentos por finalidade (`ConsentRecord`), tela de privacidade,
  exportação JSON sem segredos, exclusão local+Core com retenção legal,
  revogação aplicando efeito; política de privacidade/termos acessíveis;
- segurança: cofre, SQLite cifrado (SQLCipher), backup desligado,
  FLAG_SECURE/blur, remoção de logs sensíveis, rate limit/revogação,
  isolamento por workspace; testes que verificam que tokens/OTP não aparecem
  em logs/respostas/exportação;
- diagnóstico: versões, permissões, Core/gateways (com testar conexão),
  bateria/uso, limitações de background por plataforma.
Critério: AC-13, AC-14, AC-16, AC-17 e checklist do doc 07; sem P0/P1 em
revisão.
```

## Prompt 13 — Acessibilidade, textos e revisão de UX (F5)

```text
Revise todo o app para cumprir doc 06:
- TalkBack/VoiceOver com rótulos/ordem/foco/live regions em todas as telas
  principais; ações de ajuda/recado em ≤2 gestos;
- fonte do sistema 200% sem overflow/truncamento; contraste ≥4.5:1; alvos
  ≥56dp (recomendado 64dp); não depender só de cor; reduzir movimento;
- textos pt-BR revisados, sem artigo antes de nomes, linguagem simples,
  mensagens de erro acolhedoras, números/horas falados ("um nove dois");
- fluxo comum sem jargão técnico (Termux, SSH, token, URL, servidor) e
  onboarding em ≤5 min;
- testes de UI Compose de acessibilidade, semântica e screenshot/golden
  (opcional) e roteiro de teste manual com leitor de tela; corrigir achados.
Critério: AC-15 e checklist de acessibilidade do doc 06; relatório de revisão
de textos anexado.
```

## Prompt 14 — Testes ponta a ponta, pacotes e documentação de piloto (F6)

```text
Prepare o piloto (Android primeiro; iOS na sequência):
- suíte de integração com Core hospedado fake/real em dry_run, Core legado do
  A56/Termux, Telegram de teste, gateway fake (OpenAI/OpenGate/HermesGate),
  localização simulada, contatos fictícios; proibir 192/números reais;
- builds: Android assinado (instruções de keystore fora do repo) com
  atualização de APK assinada e/ou Play fechado; configuração iOS/TestFlight/
  Privacy Manifest e camada Swift fina preparadas para a fase de iOS;
- roteiro de instalação/pareamento/piloto **sem Termux/terminal/SSH** para
  usuário comum, usando loja/APK + onboarding guiado + QR/código do cuidador;
  checklist de manutenção (convidar/remover cuidador, revogar dispositivo,
  atualizar, exportar/apagar dados, suporte, e modo legado/rollback para o EVA
  Termux no A56), guia rápido para a família;
- relatório de limitações reais observadas em Android (A56) e iPhone, com
  plano de rollback e evidências de instalação standalone ≤5 min.
Critério: M6 do doc 09; nenhuma instalação automática em celular de familiar;
tudo reproduzível e documentado.
```
