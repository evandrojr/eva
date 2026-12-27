# 03 — Arquitetura recomendada e diferenças Android × iOS

## 1. Visão de alto nível

A solução é composta por **quatro blocos** com fronteiras explícitas. O
usuário comum usa apenas o app standalone (sem Termux, terminal, scripts ou
SSH); o Eva Core Go roda hospedado por padrão e pode também ser serviço
local/embutido ou o modo legado/Termux do A56.

```
┌───────────────────────────────────────────────────────────────────────┐
│  Eva Mobile (KMP + Compose — Android primeiro, iOS depois)            │
│  ┌──────────────────────────┐   ┌──────────────────────────────────┐  │
│  │ UI acessível pt-BR       │   │ Núcleo local determinístico      │  │
│  │ Onboarding guiado        │   │ (Kotlin comum + nativo, embutido)│  │
│  │ Modo Dona Zete/Cuidador  │   │ • lembretes/remédios/agenda      │  │
│  │ Conta do cuidador        │   │ • classificador de ajuda         │  │
│  │ Voz/TTS/notificações     │   │ • estado de bateria/parado       │  │
│  │ Localização/alertas      │   │ • resumo diário offline          │  │
│  │ Atualização automática   │   │ • fila offline/idempotência      │  │
│  └────────────┬─────────────┘   │ • SQLite criptografado            │  │
│               │                 └──────────────────────────────────┘  │
│  ┌────────────▼────────────────────────────────────────────────────┐  │
│  │ Camada de plataforma (Kotlin Android / Swift iOS fina)           │  │
│  │ Telephony/SMS, CallKit/tel:, notificações, TTS/STT, sensores,    │  │
│  │ localização em segundo plano, wake word, foreground service      │  │
│  └───────────────────────────────┬─────────────────────────────────┘  │
└──────────────────────────────────┼────────────────────────────────────┘
                                   │ HTTPS + Bearer/device token
                                   │ QR/código de pareamento (endpoint
                                   │ descoberto, sem digitar URL/token)
                                   │ (SSE/push opcional)
┌──────────────────────────────────▼──────────────────────────────────┐
│  Eva Core (Go) — cérebro/servidor confiável                          │
│  Modos de implantação:                                               │
│  A) Hospedado/gerenciado (PADRÃO standalone, provisionado no         │
│     onboarding do cuidador; sem administração de servidor)           │
│  B) Serviço local/embutido (avançado: host/Docker ou biblioteca      │
│     Go embutida no app via FFI quando suportado)                     │
│  C) Legado/Termux (A56 atual da mãe e suporte técnico remoto)        │
│  • API Mobile v1 (auth, contas/cuidadores, pareamento, sync,         │
│    incidentes, resumo, dispositivos, suporte, auditoria)             │
│  • Agente + memória/persona + regras de saúde                        │
│  • Bot Telegram (token/allowed_users) e Matrix opcional              │
│  • Endpoints Alexa (/api/alexa/chat, /api/alexa/result)              │
│  • Scheduler/reminders/help/devicealert/location (compatibilidade)   │
│  • Segredos, logs, consentimentos, retenção; isolamento por família  │
└───────────────┬───────────────────────────────┬─────────────────────┘
                │ OpenAI-compatible             │ Telegram/Matrix/Alexa
┌───────────────▼──────────────────┐   ┌────────▼─────────────────────┐
│ Gateway LLM (política de fallback)│   │ Serviços externos            │
│ AI-gatiator / API direta          │   │ Telegram Bot API, Matrix,    │
│ → OpenGate (:2211)                │   │ Amazon Alexa, GPS/APNs/FCM   │
│ → HermesGate (:2212, :free opt-in)│   └──────────────────────────────┘
└───────────────────────────────────┘
```

**Caminho do usuário comum (QA-01):** instala o app pela loja/APK → onboarding
guiado → cuidador cria/entra na conta e gera QR/código → aparelho pareia →
núcleo local embutido garante lembrete/socorro/TTS offline → Core hospedado
cuida de Telegram/Alexa/LLM/sync → configuração remota pelo Modo Cuidador
autenticado. Em nenhum passo se pede Termux, terminal, script, SSH, URL de
servidor ou token.

### 1.1 Princípios arquiteturais

1. **O aparelho é a fonte da verdade do que só ele pode fazer:** notificação
   local, TTS, discagem, SMS, sensores, GPS, captura de voz. O Core não tenta
   simular chamada/SMS do iPhone.
2. **O Core é a fonte da verdade de segredos e integrações:** token do
   Telegram, token Alexa, chaves de LLM, contatos completos, conta/papéis do
   cuidador e histórico durável. O app recebe apenas o necessário (ex.: os
   números dos contatos para poder ligar offline, protegidos localmente), e no
   modo standalone padrão esses segredos ficam no **Core hospedado**.
3. **Offline-first nas funções de cuidado:** remédio, socorro, TTS e registro
   funcionam sem rede no núcleo local embutido do app; rede melhora (Telegram,
   LLM, localização remota, sync com backend ou Core legado).
4. **Determinístico antes de IA:** emergência/ajuda/recado e lembretes nunca
   dependem do LLM; o agente só conversa e ajuda em tarefas gerais.
5. **Interface fina de plataforma:** todo código nativo fica atrás de
   interfaces (`ReminderScheduler`, `Telephony`, `SmsSender`, `LocationSource`,
   `NotificationCenter`, `SpeechEngine`, `MotionSource`, `PushChannel`), com
   implementações Android/iOS substituíveis e testáveis.
6. **Sem segredo no cliente:** chaves de LLM/OpenGate/HermesGate e token do
   bot nunca são embarcados no app; o app fala com o Eva Core (hospedado,
   local/embutido ou legado).
7. **Standalone por padrão, Termux como legado:** a instalação comum é
   loja/APK + onboarding + QR/código + atualização automática; Termux fica
   atrás de “Avançado/Legado” e não é requisito de nenhum fluxo padrão.
8. **Núcleo local sempre presente:** as regras críticas rodam no app mesmo
   sem backend (lembretes, classificador, alertas de aparelho, resumo local);
   o Core Go agrega integrações, sincronização e segredos, sem ser requisito
   para o aparelho funcionar offline.

## 2. Comparação de stacks para Android + iOS

Requisitos que pesam na escolha: UI acessível em pt-BR com fontes grandes,
um só time/geração de código, integração profunda com telefonia/SMS/segundo
plano/notificações, voz contínua (Android), chamadas nativas, manutenção por
um dono pessoa física, prazo curto e necessidade de fallback nativo quando o
sistema limita.

| Critério | **Kotlin Multiplatform + Compose Multiplatform** | Flutter (Dart) | React Native (TypeScript) |
|---|---|---|---|
| Reuso de UI | **Compose Multiplatform compartilha UI e domínio em Kotlin** (Android maduro; iOS validado com camada fina); Android 100% nativo | Um código Dart para Android/iOS (Material/Cupertino adaptável) | Um código JS/TS, componentes nativos |
| Reuso de regra de negócio | **Máximo** (Kotlin comum para classificador/agendador/resumo/fila; interoperável com Swift) | Alto (Dart puro, portável) | Alto (TS), mas runtime JS/Novo Arquitetura adiciona complexidade |
| Acessibilidade (TalkBack/VoiceOver) | Excelente no Android (Compose + Semantics); iOS via Compose Multiplatform + Swift acessibilidade validada | Boa via `Semantics`; widgets próprios exigem cuidado | Boa com props `accessibility*`; componentes variam por lib |
| Chamadas/SMS/call log/foreground service | **Nativo de primeira classe** no Android (Kotlin) e camada fina Swift no iOS | Plugins + código nativo Kotlin/Swift (MethodChannel) | Módulos nativos Kotlin; Expo managed não cobre tudo |
| Wake word/microfone contínuo | Melhor controle nativo de áudio/VAD no Android (Kotlin) e interop Swift no iOS | Serviço nativo Android + plugin de áudio; iOS limitado por SO | Mais difícil (headless JS, battery); precisa nativo |
| Segundo plano/notificações | Nativo no Android; `UNUserNotificationCenter`/BGTask expostos por camada Swift fina no iOS | `flutter_local_notifications`, WorkManager/BGTask via plugins/nativo | Libs existentes, mas mais pontos de integração JS/nativo |
| Velocidade de geração de código | **Alta no Android** (Kotlin + Compose nativos); iOS herda UI comum + Swift fina (menos código novo) | **Alta** — um código + prompts claros; ecossistema maduro | Alta |
| Maturidade/risco | Android muito estável; Compose iOS menos maduro que Android, mitigado por **Android primeiro** e Swift fina | Muito maduro; risco principal em plugins nativos | Maduro; risco de dependências e breaking changes |
| Tamanho do app/bateria | Melhor controle de bateria/desempenho; binário competitivo | Binário maior (~20–40 MB), desempenho bom | Binário médio; bridge/runtime custa em Background |
| Curva de aprendizado / contratação | Média/alta (Kotlin + Gradle + noções de Swift), mas **o dono prefere Kotlin** e Android fica nativo | Média; Dart simples | Média; JS/TS comum |
| Adequação ao EVA Go existente | Boa; contratos HTTP/JSON iguais, domínio Kotlin portado de Go; Swift fina isola sistema | Ótima para cliente; reaproveita contratos | Boa |

### 2.1 Recomendação

**Recomenda-se Kotlin Multiplatform + Compose Multiplatform**, com **Android
nativo em Kotlin** e uma **camada fina em Swift** apenas para recursos
específicos de iOS (chamadas/SMS, segundo plano, notificações, TTS, GPS, wake
word). O **Eva Core continua em Go**. Entrega **Android primeiro** e **iOS
depois**, conforme decisão do dono.

**Flutter não é obrigatório.** A recomendação atualizada é KMP/Compose; a
tabela acima registra os trade-offs reais.

Motivos da escolha:

1. **Kotlin no centro, alinhado ao dono:** UI (Compose Multiplatform) e
   domínio (classificador, agendador, janela/corte 21h, alertas de bateria/
   parado, resumo, fila offline, clientes HTTP) ficam compartilhados em Kotlin;
   Android usa Kotlin/Compose nativos sem ponte de plugins.
2. **Camada fina em Swift no iOS:** telefonia/SMS, BGTask, notificações,
   TTS/STT, GPS, wake word/Shortcuts ficam em Swift atrás de interfaces
   pequenas e testáveis; o restante da regra/UI vem do módulo compartilhado.
   Isso reduz o risco de Compose iOS sem virar duas UIs completas.
3. **Android primeiro, iOS depois:** o MVP operacional/piloto é Android (inclui
   A56 real), onde KMP/Compose tem máxima maturidade; iOS entra na fase
   seguinte com shell Compose + camada Swift, sem bloquear o caminho crítico.
4. **Trade-off honesto frente a Flutter:** Flutter ainda pode ser ligeiramente
   mais rápido para prototipar UI única e tem ecossistema de plugins muito
   maduro; porém adiciona Dart + runtime/plugins próprios, menos aderência à
   preferência do dono por Kotlin e mais uma linguagem para manter. Neste
   projeto, a vantagem de compartilhar domínio Kotlin, Android nativo e uma
   camada Swift fina supera essa diferença.
5. **Integrações críticas isoladas:** cada recurso de sistema fica atrás de
   interfaces (`ReminderScheduler`, `Telephony`, `SmsSender`, `LocationSource`,
   `NotificationCenter`, `SpeechEngine`, `MotionSource`, `PushChannel`) com
   implementação Android Kotlin, iOS Swift e fakes para teste.
6. **Go continua onde é forte, sem exigir Termux:** o Eva Core existente não é
   reescrito; ganha a API Mobile v1 e é distribuído como **serviço hospedado**
   (padrão standalone, provisionado no onboarding) ou como serviço local/legado
   para quem já tem host/A56. O app não precisa embutir Go/LLM no iPhone: as
   regras críticas ficam em Kotlin/nativo; embutir o Core Go (via
   biblioteca/FFI) é opção avançada, não requisito.

**Não recomendado para o caminho principal:** React Native + Expo managed (não
cobre SMS/call log/foreground service/wake word sem eject) e Flutter como
dependência obrigatória (viável tecnicamente, mas não é a direção escolhida).
SwiftUI 100% separado para toda a UI também duplica esforço desnecessário no
MVP; a camada Swift fica fina e restrita ao sistema.

### 2.2 Estrutura sugerida do app (KMP + Compose + Swift fina)

```
mobile/                         # projeto standalone (mesmo repo ou separado — QA-01 decidida)
├── settings.gradle.kts / build.gradle.kts
├── shared/                     # Kotlin Multiplatform (commonMain)
│   ├── src/commonMain/kotlin/
│   │   ├── core/
│   │   │   ├── config/         # endpoint descoberto no pareamento, flags, modos
│   │   │   ├── storage/        # SQLDelight/Room KMP + SQLCipher
│   │   │   ├── secure/         # expect/actual keychain/keystore
│   │   │   ├── http/           # Ktor client API v1, retry/idempotência
│   │   │   ├── events/         # SSE/polling
│   │   │   └── logging/        # logs sem PII
│   │   ├── domain/
│   │   │   ├── help/           # classificador determinístico + testes
│   │   │   ├── reminders/      # janela, corte 21h, upsert, log
│   │   │   ├── device_alerts/  # bateria/parado, histerese/cooldown
│   │   │   ├── daily_summary/  # composição do resumo 21h30
│   │   │   ├── location/       # ordem GPS/rede/last
│   │   │   └── chat/           # sessão, sanitização de fala
│   │   ├── platform/           # interfaces esperadas (expect/actual)
│   │   ├── features/
│   │   │   ├── onboarding/     # instalação guiada, QR/código, permissões
│   │   │   ├── zete_home/
│   │   │   ├── emergency/
│   │   │   ├── reminders/
│   │   │   ├── voice/
│   │   │   ├── caregiver/      # Modo Cuidador local + conta remota
│   │   │   ├── updates/        # checagem de atualização (APK sideload)
│   │   │   ├── support/        # diagnóstico e sessão de suporte
│   │   │   └── privacy/
│   │   └── ui/                 # Compose Multiplatform compartilhado, pt_BR
│   ├── src/androidMain/kotlin/ # implementações Android (Kotlin)
│   ├── src/iosMain/kotlin/     # bridges para a camada Swift
│   └── src/commonTest/kotlin/  # testes unitários de domínio
├── androidApp/                 # app Android nativo Kotlin/Compose:
│                               # foreground service, alarmes, SMS,
│                               # Telephony, CallLog, Battery, Motion, TTS/STT
├── iosApp/                     # shell SwiftUI/Compose + camada fina Swift:
│                               # UNUserNotificationCenter, BGTask,
│                               # CLLocationManager, AVSpeech, Shortcuts/Intents
└── contracts/                  # fixtures JSON compartilhados com o Core Go
```

## 3. Desenho dos subsistemas

### 3.1 Agenda e lembretes

- **Fonte:** `Reminder` sincronizado do Core e cache local criptografado.
- **Android:** `AlarmManager.setExactAndAllowWhileIdle` (com permissão
  `SCHEDULE_EXACT_ALARM` e fallback WorkManager) + `BroadcastReceiver` que
  acorda o app, publica notificação no canal “Remédios” e chama TTS; ao
  terminar, recalcula próximo disparo e grava log local; `BOOT_COMPLETED`
  reagenda.
- **iOS:** `UNUserNotificationCenter` com notificações locais diárias
  (calendar trigger) pré-agendadas; TTS em primeiro plano/audio session quando
  o app está aberto ou acordado por `BGTaskScheduler`; para fala garantida no
  horário no iOS, usar notificação com som e ação “Ouvir lembrete” (e avaliar
  áudio curto anexado à notificação como reforço).
- **Corte 21h e janela de 5 dias:** calculados no cliente e validados no Core;
  ambos usam o mesmo vetor de testes.
- **Log:** append-only local; sync posterior com `id` idempotente.

### 3.2 Ajuda/socorro

- **Classificador:** pacote Kotlin comum `domain/help`, com frases normalizadas
  (minúsculas, sem acentos/pontuação), remoção de “oi/ei/olá/boa eva”,
  prioridade emergência > recado > ajuda, distância fonética de `socorro`,
  `ParseConfirm`, mesmos casos de teste do Go.
- **Orquestração local:** ao reconhecer nível, gera `incident_id` local,
  fala resposta calma, salva log, tenta enviar ao Core (`POST /api/v1/help/incidents`)
  com transcrição, áudio opcional (quando houver), bateria/aparelho e, em
  paralelo, busca localização (até 90 s) e envia evento de localização.
- **Fallback sem Core:** tenta Telegram direto? **Não** — o token não pode
  ficar no app. Fallback é SMS/ligação pelo aparelho; quando o Core volta,
  sincroniza o incidente. Para SMS é necessário `recipient_phone` em cache
  local (configurado pelo cuidador).
- **Ligações:** interface `Telephony.dial(phone)`; Android pode `ACTION_CALL`
  com permissão ou `ACTION_DIAL` se política restringir; monitoramento de
  duração/estado via `TelephonyManager`/`CallLog` quando permitido ou timeout;
  iOS `tel:` com `CallKit`/`CXCallObserver` quando aplicável, sempre com
  confirmação do sistema; fila de contatos com estados.
- **Resposta do Júnior:** chega por push/SSE/polling do Core; o app fala em
  voz alta com bipe e cancela ligações.

### 3.3 Localização

- Interface `LocationSource.getCurrent(policy: gps→network→last, timeouts)`.
- Android: `FusedLocationProvider`/`LocationManager`; permissões
  `ACCESS_FINE_LOCATION`/`ACCESS_COARSE_LOCATION`, `ACCESS_BACKGROUND_LOCATION`
  só se necessário e explicada; foreground service de localização apenas
  durante um alerta/`/loc`, encerrando ao terminar.
- iOS: `CLLocationManager` com `requestWhenInUseAuthorization` e
  `requestAlwaysAuthorization` somente se ativado; `allowsBackgroundLocationUpdates`
  apenas durante coleta; `desiredAccuracy` alto no GPS e reduzido em rede/last.
- Formatação e link do Google Maps iguais aos do EVA atual.

### 3.4 Voz, STT e TTS

- **Android:**
  - Serviço em primeiro plano `EvaVoiceService` (tipo `microphone`, notificação
    persistente “Eva está ouvindo”) com wake word local (openWakeWord portado
    ou motor embarcado como Porcupine/Sherpa-onnx — decisão de implementação);
  - VAD + STT local (ex.: `whisper.cpp`/sherpa-onnx/`SpeechRecognizer` do
    Android como fallback); se STT local não estiver disponível, usar
    reconhecimento do sistema ou enviar áudio ao Core (opt-in).
  - TTS: `TextToSpeech` pt-BR (`Locale("pt","BR")`), stream `STREAM_MUSIC`;
    subir volume para 80% se abaixo (via `AudioManager`).
- **iOS:**
  - Sempre ativo em segundo plano não é permitido de forma confiável; wake
    word em primeiro plano; atalhos Siri/App Intents e botão/widget para
    abrir a escuta; `SFSpeechRecognizer`/on-device quando disponível;
  - TTS: `AVSpeechSynthesizer` com voz `pt-BR`, rate ~0.42–0.45 (equivalente
    à fala lenta), `AVAudioSession` categoria playback/voicePrompt; não alterar
    volume do sistema.
- **Regras comuns:** sanitização `speakable`, fala completa, fila de fala
  serializada, interrupção por “Parar voz”, eco suprimido, agente em background
  uma pergunta por vez, socorro tratado imediatamente.

### 3.5 Bateria e celular parado

- **Android:** `BatteryManager`/`ACTION_BATTERY_CHANGED` + worker periódico
  (WorkManager mínimo 15 min; para checagem a cada 60 s usar foreground service
  leve já existente de voz ou alarme repetitivo com política de bateria);
  movimento por `ActivityRecognition`/acelerômetro quando permitido; interação
  por `ACTION_USER_PRESENT`/toque no app/Telegram via Core.
- **iOS:** `UIDevice.batteryLevel`/`batteryState` quando o app roda (foreground,
  BGTask ou notificação); `CMMotionActivityManager` para atividade;
  agendamento `BGAppRefreshTask` é best-effort; se o sistema suspender, o
  alerta pode atrasar — registrar no diagnóstico e comunicar no modo Cuidador.
- **Sem detecção de queda:** nenhuma assinatura de queda/impacto/queda livre.

### 3.6 Sincronização e eventos

- **REST/JSON** para CRUD e comandos; **SSE** (`GET /api/v1/events`) quando o
  app está em primeiro plano/ativo; **push** (FCM Android / APNs iOS, opcional)
  para acordar o app em eventos do Core (resposta do Júnior, `/loc`, mudança de
  config). Payload de push sem dados sensíveis (apenas tipo do evento e ID);
  o app busca o conteúdo autenticado.
- **Fila offline:** tabela `outbox` com `id`, `type`, `payload_cipher`,
  `created_at`, `attempts`, `next_attempt_at`, `status`; backoff exponencial;
  descarte/compactação para não repetir alerta antigo.
- **Idempotência:** `Idempotency-Key` = `incident_id`/`event_id`; Core guarda
  janela de dedupe (60 s por nível e 120 s por texto, além de `event_id`).

### 3.7 Implantação do Eva Core: hospedado, local/embutido e legado

| Modo | Quem usa | Como instala | Backend/segredos | Observação |
|---|---|---|---|---|
| **A — Hospedado/gerenciado (padrão standalone)** | Usuário comum/cuidador sem conhecimento técnico | Nada a instalar no servidor: o onboarding cria a conta/família e provisiona o workspace automaticamente | Core Go em serviço gerenciado, HTTPS público com certificado válido, segredos por família, isolamento lógico, backup/observabilidade do operador | Endpoint descoberto no QR/código de pareamento; sem URL/token/terminal; suporta vários perfis/famílias |
| **B — Local/embutido (avançado)** | Quem quer rodar em casa ou no próprio aparelho | Host da família (Docker/binário simples, sem Termux obrigatório) **ou** biblioteca Go embutida via FFI/cinterop quando suportado | Segredos no host/aparelho, arquivos `~/.eva` ou banco local | No iOS não há daemon persistente; embutir Go é biblioteca/FFI e as funções críticas continuam em Kotlin/nativo. Opcional, não requisito |
| **C — Legado/Termux (A56 atual)** | A56 da Dona Zete já configurado e suporte técnico remoto | Mantém instalação atual em Termux; pareamento do app por QR/código apontando para o Core no A56 via HTTPS/Tailnet | Segredos no A56 (`~/.eva`), como hoje | Compatibilidade preservada; pode ser acessado por Tailscale/SSH para suporte avançado; nunca exigido do usuário comum |

Regras de convivência:
1. O mesmo contrato `/api/v1` vale para os três modos; o app só muda a
   configuração de endpoint/tokens recebida no pareamento, nunca o fluxo de UX.
2. O núcleo local determinístico (Kotlin comum + camada nativa) é idêntico
   nos três modos e garante lembretes, socorro, TTS e registro offline mesmo se
   o Core cair.
3. O modo legado pode anunciar `features` reduzidas/antigas; o app degrada
   com aviso no Modo Cuidador e nunca pede ao usuário para “mexer no
   terminal” para resolver.
4. Migrar do legado para o hospedado/local é opcional e assistido pelo app
   (exportar/importar configuração autenticada).

### 3.8 Conta do cuidador, configuração remota e suporte

- **Conta do cuidador:** cadastro/login por e-mail ou telefone (OTP/código de
  uso único ou senha forte + verificação; MFA opcional), sessões com refresh
  rotativo, papéis `owner`/`caregiver`, convite e remoção, isolamento por
  família/perfil. O cuidador pode usar o mesmo app no próprio aparelho
  (“Sou cuidador”) ou portal web simples (somente funções administrativas e
  status; nunca Web UI/terminal do Core).
- **Pareamento:** o cuidador autenticado gera QR + código de 6 dígitos de uso
  único (10 min) para o aparelho da pessoa cuidada. O QR carrega endpoint do
  Core, `pairing_code` e versão mínima; o app troca por `device_id` e tokens
  de dispositivo. Nenhum dado sensível do cuidador fica no QR.
- **Configuração remota:** alterações no Modo Cuidador remoto passam pela API
  Mobile v1 autenticada com sessão do cuidador + dispositivo autorizado;
  chegam ao aparelho por SSE/polling/push e sincronizam com `version`/`ETag`.
  O aparelho valida escopo e registra auditoria; funciona por HTTPS comum, sem
  VPN/Tailscale/SSH.
- **Resposta e alertas:** o cuidador recebe notificações/alertas e responde
  recados pelo backend; o aparelho da pessoa cuidada lê a resposta em voz
  alta, como já especificado.
- **Suporte técnico:** sessão temporária (30 min, revogável, auditada) com
  consentimento do cuidador expõe diagnóstico/status mínimo e permite ações
  assistidas; Tailscale/SSH permanecem opção avançada apenas para host
  legado/local e nunca são passo de instalação/uso comum.

## 4. Diferenças e limitações de cada plataforma

| Capacidade | Android | iOS | Impacto na spec/UX |
|---|---|---|---|
| **Segundo plano geral** | Foreground service com notificação persistente; WorkManager; AlarmManager exato (permissão Android 12+); boot receiver | `BGAppRefreshTask`/`BGProcessingTask` são agendados pelo sistema, sem garantia de horário; não roda código arbitrário em background; notificações locais pré-agendadas são confiáveis | Lembretes: notificação local no iOS; fala garantida depende de app acordado/“Ouvir”. Alertas de bateria/parado no iOS são best-effort. Diagnóstico deve mostrar limitações |
| **Wake word/escuta contínua** | Possível com serviço em primeiro plano tipo `microphone` + notificação persistente; consome bateria; política de loja | Não permitido de forma contínua em segundo plano; só em primeiro plano; Siri/App Intents/Shortcuts para abrir; `AVAudioSession` background audio é para reprodução/áudio, não escuta passiva arbitrária | Android: experiência completa “Oi Eva”. iOS: botão flutuante/widget/atalho Siri; não prometer “sempre ouvindo” |
| **Chamadas telefônicas** | `ACTION_CALL` com `CALL_PHONE` disca direto (permissão runtime; política Play pode exigir discador padrão ou revisão); `ACTION_DIAL` só abre discador | `tel:` sempre mostra confirmação do sistema; CallKit é para VoIP, não para discagem automática; não há API pública para discar celular sem interação | Sequência automática Evandro→Ana Paula→Amanda garantida no Android; no iOS é assistida com botões grandes e fala; registrar como limitação |
| **Detecção de atendimento/duração** | `TelephonyManager`/`CallLog` com `READ_CALL_LOG` (restrito no Play; em sideload possível); `CallScreeningService` exige papel de discador | Sem acesso ao registro de chamadas; `CXCallObserver` informa chamadas ativas, mas não dá duração/atendimento confiável para chamada `tel:`; app pode ir para segundo plano | Android: duração > 0 = atendeu, senão próximo; iOS: timeout/manual + aviso; nunca afirmar “atendeu” sem evidência |
| **SMS automático** | `SmsManager` com `SEND_SMS` (runtime); Play restringe a apps de mensagens padrão/uso aprovado; em distribuição privada funciona | `MFMessageComposeViewController`/`sms:` exige confirmação e não devolve confirmação de envio; não há envio silencioso | Fallback SMS automático só no Android com permissão; no iOS abre compositor pré-preenchido para a usuária confirmar |
| **GPS/localização** | `FusedLocationProvider`/`LocationManager`; permissões fine/coarse/background; foreground service para coleta contínua; funciona bem em segundo plano com permissão | `CLLocationManager`; “Sempre” autorizado pelo usuário; background location mode + indicador azul; precisão reduzida; última localização | Ordem GPS→rede→último local igual; pedir “sempre” só com consentimento explícito; alertar se permissão negada |
| **Notificações** | Canais (Android 8+), prioridade alta, som/vibração, full-screen intent (restrito), permissão runtime Android 13+, alarmes exatos Android 12+; DND pode silenciar | `UNUserNotificationCenter`: local agendada, ações interativas, time-sensitive; **Critical Alerts** exige entitlement especial da Apple; sem tela cheia garantida; som patterns | Criar canais “Remédios”, “Emergência”, “Alertas do aparelho”; pedir permissão explicando; não depender de critical alerts no MVP |
| **TTS** | `TextToSpeech` pt-BR (voz varia por aparelho; pode baixar dados); controla stream de mídia/volume; funciona offline se voz instalada | `AVSpeechSynthesizer` pt-BR; voz varia por versão/aparelho; não controla volume do sistema; `AVSpeechUtterance.volume` relativo; background audio mode se necessário | Voz nativa padrão + fallback remoto Piper/Supertonic pelo Core quando autorizado; testar vozes reais (A56 e iPhone) |
| **STT/voz** | `SpeechRecognizer`, VAD/whisper.cpp/sherpa-onnx nativo; pode rodar local | `SFSpeechRecognizer` on-device/limitado; precisa permissão de fala; não confiável em segundo plano | STT local no Android; iOS usa reconhecimento do sistema/on-device ou envia áudio ao Core com consentimento |
| **Alexa** | Alexa é app/serviço externo; EVA expõe endpoints HTTP no Core | Igual | Skill continua Alexa-hosted + backend; app não embute Alexa nem faz Echo falar por conta própria |
| **Telegram** | Bot API é servidor-a-servidor; app não deve rodar bot | Igual | Token/bot só no Core; app recebe status/eventos; abre conversa via deep link `tg://`/`https://t.me` quando útil |
| **Loja de apps** | Google Play exige políticas para SMS/CALL_LOG/background location/foreground service/microfone; opção de APK direto e teste fechado | App Store exige revisão, justificativa de background modes, Privacy Manifest, sem comportamento enganoso; TestFlight/lista privada; conta Apple Developer | Distribuição privada primeiro; se publicar, revisar permissões e textos; prever tempo de revisão e possível rejeição de auto-discagem/SMS |
| **Reinício do aparelho** | `BOOT_COMPLETED` pode reagendar alarmes/notificações e subir serviço (Android moderno limita alguns starts; usar WorkManager/alarmes) | Notificações locais agendadas persistem; app não é iniciado automaticamente; só executa quando usuário abre ou sistema agenda | Lembretes iOS agendados com semanas de antecedência; Android reagenda no boot |
| **Acessibilidade** | TalkBack, fonte grande, contraste, botões físicos/acessibilidade; `Semantics` | VoiceOver, Dynamic Type, Reduce Motion, Switch Control | Testar ambos com leitores reais; não depender só de texto |

## 5. Decisões técnicas detalhadas

### 5.1 Onde roda o Eva Core e o núcleo local do app

- **Núcleo local do app (sempre embutido):** regras determinísticas em Kotlin
  comum (`shared`) + camada nativa Android Kotlin/Swift fina (lembretes, corte
  21h, classificador de ajuda, alertas de aparelho, resumo offline,
  localização, sanitização de fala, fila idempotente). É ele que garante o
  offline-first no Android e no iOS e não depende de Go, Termux ou rede.
- **Eva Core (Go):** concentra agente/persona, Telegram, Alexa, gateways,
  contas/cuidadores, sync durável, segredos e auditoria. No modo standalone
  padrão roda **hospedado/gerenciado** (sem administração pelo usuário). No
  modo avançado pode rodar em host local (binário/Docker, sem exigir Termux)
  ou ser embutido no app como biblioteca Go via FFI/cinterop onde suportado;
  no iOS não há daemon persistente em background, então embutir Go é opção de
  biblioteca e as funções críticas continuam no núcleo Kotlin/nativo. O A56
  atual permanece como modo legado/Termux, compatível pela API Mobile v1.
- A API Mobile v1 é a fronteira estável entre o app e qualquer modo de Core;
  o app nunca inclui chaves de LLM/Telegram/Alexa.

### 5.2 Configuração local do app (não confundir com `~/.eva`)

O app terá configurações próprias (criptografadas quando sensíveis):
`device_id`, `core_url` (descoberto no pareamento; não digitado pelo usuário),
`management_mode` (`hosted`/`local`/`legacy_termux`), tokens de dispositivo e
sessão do cuidador (Keychain/Keystore), perfil, contatos em cache, última
sincronização, preferências de voz/wake word e estado de atualização.

No Core, o modo hospedado usa banco relacional/segredo gerenciado do operador
com isolamento por família; os arquivos `~/.eva/config.json`, `telegram.json`,
`help.json`, `matrix.json`, `device_alert.json`, `scheduler.json`,
`help_log.json`, `reminders_log.json`, `alexa/memory.md` (além de
`~/.opengate/config.json`/`~/.hermesgate/config.json`) continuam existindo nos
modos local/legado e são adaptados pela API Mobile v1.

### 5.3 Tempo real e push

- **MVP:** SSE/polling enquanto app ativo + long-poll do bot no Core; no
  cuidador remoto, SSE/polling/refresh ao abrir o app ou portal.
- **Pós-MVP:** push FCM/APNs para `/loc`, resposta do Júnior, convite/remoção
  de cuidador e sync. Requer projeto Firebase (Android) e certificado/chave
  APNs (iOS) — QA-06/QA-15.
- O push é apenas um “cutucão” sem conteúdo sensível; o app busca o payload
  autenticado. Se não houver push, o app drena fila quando aberto e o resumo
  diário é sempre enviado pelo Core (hospedado ou legado).
- No modo legado/Termux sem FCM/APNs, polling/SSE ao reconectar continua
  aceitável, desde que o app avise limitação no diagnóstico.

### 5.4 Segurança de transporte

- **Padrão standalone:** app ↔ Eva Core **hospedado** por HTTPS público com
  certificado válido e validado pelo app; pareamento descobre o endpoint pelo
  QR/código. Web UI/terminal nunca expostos.
- **Modo avançado/legado:** host local/A56 via HTTPS com certificado válido ou
  Tailnet; certificado autoassinado só em desenvolvimento explícito com aviso.
- API Mobile v1 separada dos endpoints internos (`/scheduler/*`, `/help/*`,
  `/files/*`, terminal) e protegida por token de dispositivo com escopo;
  endpoints de conta do cuidador usam sessão própria + escopo `caregiver:*` +
  step-up para ações administrativas.

## 6. Limitações aceitas explicitamente

1. No **iOS** não há garantia de escuta contínua, discagem automática,
   SMS silencioso, leitura de registro de chamadas ou checagem contínua de
   bateria/parado em background. O app oferece o melhor esforço e comunica a
   limitação no modo Cuidador.
2. No **Android** publicado no Google Play, permissões de SMS/CALL_LOG podem
   ser restritas; a publicação pública pode exigir reduzir automação, e a
   distribuição privada (APK assinado) continua alternativa para a família —
   ambos sem Termux/terminal/SSH.
3. **Termux** não é requisito de instalação, uso, pareamento nem atualização
   para usuários comuns; permanece apenas como modo legado/avançado no A56
   atual (e host de quem já o usa) e para suporte técnico remoto.
4. **Alexa** continua sendo um canal externo; o app não controla o Echo fora
   das APIs dele (Reminders/Skills).
5. **Telegram/Matrix** são nuvens de terceiros; o bot do Telegram não é
   criptografia ponta a ponta (o segredo é do Telegram). Alertas sensíveis
   devem considerar Matrix ou SMS quando o dono exigir confidencialidade
   máxima.
6. **Voz/TTS** variam por aparelho; a qualidade final precisa ser validada em
   aparelhos reais (A56 e iPhone).
