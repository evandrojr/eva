# 03 — Arquitetura recomendada e diferenças Android × iOS

## 1. Visão de alto nível

A solução é composta por **quatro blocos** com fronteiras explícitas, no
modelo **thin client** decidido pelo dono (QA-16): o celular **não** instala
OpenCode, Hermes, LLM, modelo local nem runtime de IA (consumo de memória
inaceitável). O app é leve e executa apenas o cuidado local determinístico;
conversa, transcrição remota e agente rodam em um **endpoint remoto de IA
configurável**. O usuário comum usa apenas o app standalone (sem Termux,
terminal, scripts ou SSH); o Eva Core Go roda **sempre fora do celular**
(hospedado por padrão, auto-hospedado no host da família ou modo legado/Termux
do A56).

```
┌───────────────────────────────────────────────────────────────────────┐
│  Eva Mobile (KMP + Compose — Android primeiro, iOS depois)  THIN CLIENT│
│  ┌──────────────────────────┐   ┌──────────────────────────────────┐  │
│  │ UI acessível pt-BR       │   │ Núcleo local determinístico      │  │
│  │ Onboarding guiado        │   │ (Kotlin comum + nativo, embutido)│  │
│  │ Modo Dona Zete/Cuidador  │   │ SEM OpenCode/Hermes/LLM/modelo   │  │
│  │ Conta do cuidador        │   │ • lembretes/alarmes/remédios     │  │
│  │ TTS nativo/notificações  │   │ • classificador de ajuda         │  │
│  │ Localização/alertas      │   │ • estado de bateria/parado       │  │
│  │ Atualização automática   │   │ • registro de adesão             │  │
│  │ Config endpoint IA       │   │ • resumo diário local            │  │
│  └────────────┬─────────────┘   │ • fila offline/retry/idempotência│  │
│               │                 │ • SQLite criptografado            │  │
│               │                 └──────────────────────────────────┘  │
│  ┌────────────▼────────────────────────────────────────────────────┐  │
│  │ Camada de plataforma (Kotlin Android / Swift iOS fina)           │  │
│  │ Telephony/SMS, CallKit/tel:, notificações, TTS nativo, captura   │  │
│  │ de áudio sob demanda, STT do sistema, sensores, localização,     │  │
│  │ alarmes/boot, foreground service só durante uso ativo            │  │
│  └───────────────────────────────┬─────────────────────────────────┘  │
└──────────────────────────────────┼────────────────────────────────────┘
                                   │ HTTPS + Bearer/device token
                                   │ QR/código de pareamento (endpoint
                                   │ do Core + descritor do endpoint de IA
                                   │ descobertos, sem digitar URL/token)
                                   │ (SSE/push opcional)
┌──────────────────────────────────▼──────────────────────────────────┐
│  Endpoint remoto de IA (fora do celular)                             │
│  A) Eva Core (Go) hospedado/gerenciado — PADRÃO standalone,          │
│     provisionado no onboarding do cuidador                           │
│  B) Eva Core auto-hospedado remoto (host da família/Docker ou A56    │
│     legado acessado por HTTPS/Tailscale — nunca embutido no app)     │
│  C) Gateway OpenAI-compatível / OpenGate / HermesGate remoto         │
│     configurado pelo Modo Cuidador (URL + autenticação), ou          │
│     roteado pelo Eva Core                                            │
│  • API Mobile v1 (auth, contas/cuidadores, pareamento, sync,         │
│    incidentes, resumo, dispositivos, suporte, auditoria)             │
│  • Agente + memória/persona + regras de saúde                        │
│  • STT remoto opcional (/api/v1/voice/transcribe)                    │
│  • Bot Telegram (token/allowed_users) e Matrix opcional              │
│  • Endpoints Alexa (/api/alexa/chat, /api/alexa/result)              │
│  • Scheduler/reminders/help/devicealert/location (compatibilidade)   │
│  • Segredos, logs, consentimentos, retenção; isolamento por família  │
└───────────────┬───────────────────────────────┬─────────────────────┘
                │ OpenAI-compatible             │ Telegram/Matrix/Alexa
┌───────────────▼──────────────────┐   ┌────────▼─────────────────────┐
│ Gateway LLM (no servidor/host)   │   │ Serviços externos            │
│ AI-gatiator / API direta          │   │ Telegram Bot API, Matrix,    │
│ → OpenGate (:2211)                │   │ Amazon Alexa, GPS/APNs/FCM   │
│ → HermesGate (:2212, :free opt-in)│   └──────────────────────────────┘
└───────────────────────────────────┘
```

**Caminho do usuário comum (QA-01 + QA-16):** instala o app pela loja/APK →
onboarding guiado → cuidador cria/entra na conta e gera QR/código → aparelho
pareia e recebe o endpoint do Core e o descritor do endpoint remoto de IA →
núcleo local determinístico garante lembrete/socorro/TTS nativo/registro offline
→ endpoint remoto de IA cuida de conversa/agente; Core hospedado cuida de
Telegram/Alexa/sync → configuração remota pelo Modo Cuidador autenticado. Em
nenhum passo se pede Termux, terminal, script, SSH, URL de servidor ou token ao
usuário comum, e nenhum runtime de IA é instalado no celular.

### 1.1 Princípios arquiteturais

1. **Aparelho fino (thin client), sem IA local:** o celular só executa UI,
   cuidado local determinístico, TTS nativo e chamadas HTTPS autenticadas.
   OpenCode, Hermes, LLM, modelo local, runtime de IA e o próprio Eva Core Go
   rodam **fora do aparelho**; o app não os embute via binário/FFI, não baixa
   modelos e não mantém processo de IA.
2. **O aparelho é a fonte da verdade do que só ele pode fazer:** notificação
   local, alarme, TTS nativo, discagem, SMS, sensores, GPS, captura de voz sob
   demanda e registro local. O Core não tenta simular chamada/SMS do iPhone.
3. **Endpoint remoto é a fonte da verdade de IA, segredos e integrações:**
   token do Telegram, token Alexa, chaves de LLM/OpenCode/Hermes, contatos
   completos, conta/papéis do cuidador e histórico durável ficam no Eva Core ou
   no endpoint remoto configurado. O app recebe apenas o necessário (ex.: os
   números dos contatos para ligar offline, protegidos localmente; e, se o
   cuidador configurar endpoint direto, um token de dispositivo no cofre do SO).
4. **Offline-first nas funções de cuidado:** remédio/alarme, socorro com
   classificação determinística, TTS nativo, localização, alerta de bateria/
   celular parado, registro de adesão e fila com retry funcionam sem rede no
   núcleo local embutido do app; rede melhora (conversa via endpoint remoto,
   STT remoto, Telegram, localização remota, sync com backend/Core legado).
   Sem rede, a conversa/IA remota fica indisponível e o app avisa com clareza.
5. **Determinístico antes de IA:** emergência/ajuda/recado, lembretes e alertas
   de aparelho nunca dependem do LLM nem do endpoint remoto; o agente só
   conversa e ajuda em tarefas gerais.
6. **Interface fina de plataforma:** todo código nativo fica atrás de
   interfaces (`ReminderScheduler`, `Telephony`, `SmsSender`, `LocationSource`,
   `NotificationCenter`, `SpeechEngine`, `SpeechInput`, `MotionSource`,
   `PushChannel`, `AiEndpointConfigStore`), com implementações Android/iOS
   substituíveis e testáveis.
7. **Sem segredo embutido no cliente:** chaves de LLM/OpenGate/HermesGate e
   token do bot nunca são embarcados no app; o app fala com o Eva Core remoto
   (hospedado, auto-hospedado ou legado) e, opcionalmente, com endpoint remoto
   direto configurado pelo cuidador, cujo token fica no Keychain/Keystore.
8. **Standalone por padrão, Termux como legado:** a instalação comum é
   loja/APK + onboarding + QR/código + atualização automática; Termux fica
   atrás de “Avançado/Legado” e não é requisito de nenhum fluxo padrão.
9. **Núcleo local sempre presente (só determinístico):** as regras críticas
   rodam no app mesmo sem backend (lembretes, classificador, alertas de
   aparelho, resumo local agregado, fila); o Core Go agrega integrações,
   sincronização, segredos e IA remota, sem ser requisito para o aparelho
   funcionar offline.
10. **Leveza como requisito:** sem IA local, o app evita serviços contínuos,
    modelos embutidos e bibliotecas pesadas; metas de memória/bateria/tamanho
    no doc 02 (NFR-02) e medição no diagnóstico.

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
| Captura de voz sob demanda | Melhor controle nativo de áudio no Android (Kotlin) e interop Swift no iOS; sem serviço contínuo/modelo local | Plugin de áudio + serviço nativo; iOS limitado por SO | Mais difícil (headless JS, battery); precisa nativo |
| Segundo plano/notificações | Nativo no Android; `UNUserNotificationCenter`/BGTask expostos por camada Swift fina no iOS | `flutter_local_notifications`, WorkManager/BGTask via plugins/nativo | Libs existentes, mas mais pontos de integração JS/nativo |
| Velocidade de geração de código | **Alta no Android** (Kotlin + Compose nativos); iOS herda UI comum + Swift fina (menos código novo) | **Alta** — um código + prompts claros; ecossistema maduro | Alta |
| Maturidade/risco | Android muito estável; Compose iOS menos maduro que Android, mitigado por **Android primeiro** e Swift fina | Muito maduro; risco principal em plugins nativos | Maduro; risco de dependências e breaking changes |
| Tamanho do app/bateria (sem IA local) | Melhor controle de bateria/desempenho; binário leve (≤ 40 MB) sem modelos | Binário maior (~20–40 MB), desempenho bom | Binário médio; bridge/runtime custa em Background |
| Curva de aprendizado / contratação | Média/alta (Kotlin + Gradle + noções de Swift), mas **o dono prefere Kotlin** e Android fica nativo | Média; Dart simples | Média; JS/TS comum |
| Adequação ao EVA Go existente | Boa; contratos HTTP/JSON iguais, domínio Kotlin portado de Go; Swift fina isola sistema | Ótima para cliente; reaproveita contratos | Boa |

### 2.1 Recomendação

**Recomenda-se Kotlin Multiplatform + Compose Multiplatform**, com **Android
nativo em Kotlin** e uma **camada fina em Swift** apenas para recursos
específicos de iOS (chamadas/SMS, segundo plano, notificações, TTS, GPS,
atalhos/assistentes do sistema). O **Eva Core continua em Go e roda remoto**
(hospedado/auto-hospedado/legado), nunca embutido no app; o app é **thin
client**, sem OpenCode/Hermes/LLM/runtime de IA. Entrega **Android primeiro** e
**iOS depois**, conforme decisão do dono.

**Flutter não é obrigatório.** A recomendação atualizada é KMP/Compose; a
tabela acima registra os trade-offs reais.

Motivos da escolha:

1. **Kotlin no centro, alinhado ao dono:** UI (Compose Multiplatform) e
   domínio (classificador, agendador, janela/corte 21h, alertas de bateria/
   parado, resumo, fila offline, clientes HTTP) ficam compartilhados em Kotlin;
   Android usa Kotlin/Compose nativos sem ponte de plugins.
2. **Camada fina em Swift no iOS:** telefonia/SMS, BGTask, notificações,
   TTS nativo, STT do sistema, GPS e Shortcuts/App Intents ficam em Swift
   atrás de interfaces pequenas e testáveis; o restante da regra/UI vem do
   módulo compartilhado. Isso reduz o risco de Compose iOS sem virar duas UIs
   completas.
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
   `NotificationCenter`, `SpeechEngine`, `SpeechInput`, `MotionSource`,
   `PushChannel`, `AiEndpointConfigStore`) com implementação Android Kotlin,
   iOS Swift e fakes para teste.
6. **Go/IA continuam onde é forte, fora do aparelho:** o Eva Core existente
   não é reescrito; ganha a API Mobile v1 e roda como **serviço hospedado**
   (padrão standalone, provisionado no onboarding), **host remoto da família**
   ou **legado/Termux** no A56. OpenCode/Hermes/LLM/modelo local nunca são
   embutidos no celular (nem via biblioteca/FFI): as regras críticas ficam em
   Kotlin/nativo e a conversa/STT remoto chama o endpoint configurável.

**Não recomendado para o caminho principal:** React Native + Expo managed (não
cobre SMS/call log/foreground service/wake word sem eject) e Flutter como
dependência obrigatória (viável tecnicamente, mas não é a direção escolhida).
SwiftUI 100% separado para toda a UI também duplica esforço desnecessário no
MVP; a camada Swift fica fina e restrita ao sistema. Também está fora do
escopo embutir OpenCode, Hermes, LLM, modelo local, runtime de IA ou o Core Go
no app (QA-16).

### 2.2 Estrutura sugerida do app (KMP + Compose + Swift fina)

```
mobile/                         # projeto standalone (mesmo repo ou separado — QA-01 decidida)
├── settings.gradle.kts / build.gradle.kts
├── shared/                     # Kotlin Multiplatform (commonMain)
│   ├── src/commonMain/kotlin/
│   │   ├── core/
│   │   │   ├── config/         # endpoint Core + endpoint remoto de IA (pareamento/Cuidador)
│   │   │   ├── storage/        # SQLDelight/Room KMP + SQLCipher
│   │   │   ├── secure/         # expect/actual keychain/keystore
│   │   │   ├── http/           # Ktor: API v1 + endpoint remoto de IA, retry/idempotência
│   │   │   ├── events/         # SSE/polling
│   │   │   └── logging/        # logs sem PII/segredos
│   │   ├── domain/
│   │   │   ├── help/           # classificador determinístico + testes (offline)
│   │   │   ├── reminders/      # janela, corte 21h, upsert, log de adesão
│   │   │   ├── device_alerts/  # bateria/parado, histerese/cooldown (offline)
│   │   │   ├── daily_summary/  # agregação local determinística do resumo 21h30
│   │   │   ├── location/       # ordem GPS/rede/last
│   │   │   ├── ai/             # cliente remoto (eva_core/openai_compatible), sem IA local
│   │   │   └── chat/           # sessão, fila, sanitização de fala
│   │   ├── platform/           # interfaces esperadas (expect/actual)
│   │   ├── features/
│   │   │   ├── onboarding/     # instalação guiada, QR/código, permissões
│   │   │   ├── zete_home/
│   │   │   ├── emergency/
│   │   │   ├── reminders/
│   │   │   ├── voice/          # botão/atalho, captura sob demanda, TTS nativo
│   │   │   ├── caregiver/      # Modo Cuidador local + conta remota + endpoint IA
│   │   │   ├── updates/        # checagem de atualização (APK sideload)
│   │   │   ├── support/        # diagnóstico e sessão de suporte
│   │   │   └── privacy/
│   │   ├── ui/                 # Compose Multiplatform compartilhado, pt_BR
│   ├── src/androidMain/kotlin/ # implementações Android (Kotlin)
│   ├── src/iosMain/kotlin/     # bridges para a camada Swift
│   └── src/commonTest/kotlin/  # testes unitários de domínio
├── androidApp/                 # app Android nativo Kotlin/Compose:
│                               # alarmes/notificações, SMS, Telephony, CallLog,
│                               # Battery, Motion, TTS nativo, STT do sistema;
│                               # sem runtime de IA e sem serviço contínuo de mic
├── iosApp/                     # shell SwiftUI/Compose + camada fina Swift:
│                               # UNUserNotificationCenter, BGTask,
│                               # CLLocationManager, AVSpeech, Speech, Intents
└── contracts/                  # fixtures JSON compartilhados com o Core Go
                                # (inclui contrato do endpoint remoto de IA)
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
- **Orquestração local (offline, sem IA):** ao reconhecer nível, gera
  `incident_id` local, fala resposta calma com TTS nativo, salva log e tenta
  enviar ao endpoint remoto/Eva Core (`POST /api/v1/help/incidents`) com
  transcrição, áudio opcional (quando houver), bateria/aparelho e, em paralelo,
  busca localização (até 90 s) e envia evento de localização.
- **Fila/retry sem rede:** o incidente é gravado na tabela `outbox` com estado
  `pendente_offline`, tentativas e próximo retry; o app avisa com clareza a
  usuária e o cuidador (“Aviso pendente — vou tentar de novo quando a internet
  voltar”) e nunca tenta rodar IA local. Fallback imediato é SMS/ligação pelo
  aparelho; quando o Core volta, drena a fila com `Idempotency-Key`. Tenta
  Telegram direto? **Não** — o token não pode ficar no app. Para SMS é
  necessário `recipient_phone` em cache local (configurado pelo cuidador).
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

### 3.4 Voz, STT remoto/nativo e TTS (sem IA local)

- **Princípio:** nenhum modelo/runtime de IA ou de fala embutido no celular
  (`whisper.cpp`, `sherpa-onnx`, `openWakeWord`/`Porcupine`, LLM etc.); nenhum
  serviço contínuo de microfone. A captura ocorre só durante a interação
  ativa (“Falar com a Eva” ou atalho/assistente do sistema).
- **Android:**
  - Captura sob demanda com indicador claro; STT do sistema
    (`SpeechRecognizer`) quando disponível ou upload temporário de áudio para
    transcrição no endpoint remoto (`POST /api/v1/voice/transcribe` no Eva
    Core ou no endpoint remoto de IA configurado, com consentimento).
  - Wake word “Oi Eva” via assistente/atalho do SO quando o usuário configurar;
    sem isso, botão grande do app.
  - TTS: `TextToSpeech` pt-BR (`Locale("pt","BR")`), stream `STREAM_MUSIC`;
    subir volume para 80% se abaixo (via `AudioManager`).
- **iOS:**
  - Sempre ativo em segundo plano não é permitido; botão/widget e atalhos
    Siri/App Intents abrem a escuta; `SFSpeechRecognizer` do sistema ou áudio
    ao endpoint remoto com consentimento;
  - TTS: `AVSpeechSynthesizer` com voz `pt-BR`, rate ~0.42–0.45 (equivalente
    à fala lenta), `AVAudioSession` categoria playback/voicePrompt; não alterar
    volume do sistema.
- **Regras comuns:** sanitização `speakable`, fala completa, fila de fala
  serializada, interrupção por “Parar voz”, eco suprimido, agente/endpoint
  remoto tratado em segundo plano (uma pergunta por vez, requisição cancelável),
  socorro tratado imediatamente no núcleo local. Sem rede, conversa/STT remoto
  fica indisponível com aviso claro; TTS nativo e botões de cuidado continuam.

### 3.5 Bateria e celular parado

- **Android:** `BatteryManager`/`ACTION_BATTERY_CHANGED` + worker periódico
  (WorkManager mínimo 15 min; para checagem a cada 60 s usar alarme repetitivo
  com política de bateria, sem depender de serviço contínuo de voz/microfone);
  movimento por `ActivityRecognition`/acelerômetro quando permitido; interação
  por `ACTION_USER_PRESENT`/toque no app/Telegram via Core. Cálculo e
  histerese rodam localmente e offline; envio ao Core/endpoint fica em outbox.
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

### 3.7 Implantação do Eva Core e do endpoint de IA: sempre remotos

| Modo | Quem usa | Como instala | Backend/segredos | Observação |
|---|---|---|---|---|
| **A — Hospedado/gerenciado (padrão standalone)** | Usuário comum/cuidador sem conhecimento técnico | Nada a instalar no servidor: o onboarding cria a conta/família e provisiona o workspace automaticamente | Core Go em serviço gerenciado, HTTPS público com certificado válido, segredos por família, isolamento lógico, backup/observabilidade do operador | Endpoint do Core e descritor do endpoint de IA descobertos no QR/código de pareamento; sem URL/token/terminal; suporta vários perfis/famílias |
| **B — Auto-hospedado remoto (avançado)** | Quem quer rodar em casa | Host da família (Docker/binário simples, sem Termux obrigatório) acessado pelo app por HTTPS/Tailscale **de fora do celular** | Segredos no host, arquivos `~/.eva` ou banco local | O app é cliente HTTP puro; o Core **nunca** é embutido no app nem via FFI/cinterop. Opcional, não requisito |
| **C — Legado/Termux (A56 atual)** | A56 da Dona Zete já configurado e suporte técnico remoto | Mantém instalação atual em Termux; pareamento do app por QR/código apontando para o Core no A56 via HTTPS/Tailnet | Segredos no A56 (`~/.eva`), como hoje | Compatibilidade preservada; pode ser acessado por Tailscale/SSH para suporte avançado; nunca exigido do usuário comum |
| **D — Endpoint remoto de IA direto (opcional/avançado)** | Cuidador técnico que já tem gateway/OpenGate/HermesGate remoto | Configurado no Modo Cuidador (URL, tipo, modelo, token write-only) ou entregue pelo Core no pareamento | Token/Bearer no Keychain/Keystore; chaves de provedor nunca no app; URL deve ser HTTPS ou rede privada/Tailnet com aviso | Alternativa ao Core como cérebro de conversa; não inclui IA local; dados sensíveis bloqueados em `:free` por padrão |

Regras de convivência:
1. O mesmo contrato `/api/v1` vale para os modos A/B/C; o app só muda a
   configuração de endpoint/tokens recebida no pareamento, nunca o fluxo de UX.
   O modo D usa o contrato OpenAI-compatível descrito no doc 05.
2. O núcleo local determinístico (Kotlin comum + camada nativa) é idêntico
   nos modos A/D e garante lembretes, socorro, TTS nativo, localização,
   alertas de aparelho, registro de adesão e fila/retry offline mesmo se o
   Core/endpoint cair.
3. O modo legado pode anunciar `features` reduzidas/antigas; o app degrada
   com aviso no Modo Cuidador e nunca pede ao usuário para “mexer no
   terminal” para resolver.
4. Migrar do legado para o hospedado/auto-hospedado é opcional e assistido
   pelo app (exportar/importar configuração autenticada). Nenhum modo embute
   IA, OpenCode, Hermes ou modelo local no aparelho.

### 3.9 Endpoint remoto de IA (thin client)

- **Contrato de configuração local:** `ai_endpoint_kind` (`eva_core` padrão ou
  `openai_compatible`), `ai_base_url`, `ai_model`, `ai_auth_mode`
  (`device_token`/`bearer`/`none`), `ai_extra_headers` (não sensíveis),
  `ai_allow_sensitive` (padrão `false` para `:free`/HermesGate), `ai_source`
  (`pairing`/`caregiver`) e referência ao segredo no Keychain/Keystore. O QR de
  pareamento traz o descritor sem segredos; o cuidador autenticado pode
  alterar/testar no Modo Cuidador (local ou remoto), com auditoria.
- **Fluxo de conversa:** STT nativo/remoto → classificador local de ajuda →
  (se `NONE`) requisição HTTPS ao endpoint configurado → sanitização de fala →
  TTS nativo. Ajuda/emergência, lembretes e alertas nunca passam pelo endpoint
  de IA.
- **Offline/falha:** timeout curto, erro padronizado, mensagem calma, sem
  fallback para IA local; fila apenas para eventos de cuidado (chat não é
  reproduzido automaticamente como se fosse novo); botão “Tentar de novo”
  quando a rede voltar.
- **Privacidade:** endpoint remoto e provedor aparecem na tela de privacidade;
  áudio de transcrição remota é temporário; token do endpoint direto é
  write-only/mascarado e removido em “Sair e apagar”/revogação.
- **Leveza:** cliente Ktor leve, sem cache ilimitado de respostas, sem
  biblioteca de inferência; limites de memória/bateria no NFR-02.

### 3.8 Conta do cuidador, configuração remota e suporte

- **Conta do cuidador:** cadastro/login por e-mail ou telefone (OTP/código de
  uso único ou senha forte + verificação; MFA opcional), sessões com refresh
  rotativo, papéis `owner`/`caregiver`, convite e remoção, isolamento por
  família/perfil. O cuidador pode usar o mesmo app no próprio aparelho
  (“Sou cuidador”) ou portal web simples (somente funções administrativas e
  status; nunca Web UI/terminal do Core).
- **Pareamento:** o cuidador autenticado gera QR + código de 6 dígitos de uso
  único (10 min) para o aparelho da pessoa cuidada. O QR carrega endpoint do
  Core, descritor do endpoint remoto de IA (sem segredos), `pairing_code` e
  versão mínima; o app troca por `device_id`, tokens de dispositivo e
  configuração de IA. Nenhum dado sensível do cuidador fica no QR. O cuidador
  pode depois trocar o endpoint remoto de IA no Modo Cuidador (URL, tipo,
  modelo, token write-only), com teste de conexão e auditoria.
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
| **Voz/wake word (sem IA local)** | Captura sob demanda pelo botão; assistente/atalho do SO para “Oi Eva”; sem serviço contínuo de microfone/modelo embutido | Botão + Siri/App Intents/Shortcuts; sem escuta contínua em segundo plano; `AVAudioSession` background audio só para reprodução/TTS | Botão grande “Falar com a Eva” em ambas as plataformas; STT do sistema ou endpoint remoto; não prometer “sempre ouvindo” |
| **Chamadas telefônicas** | `ACTION_CALL` com `CALL_PHONE` disca direto (permissão runtime; política Play pode exigir discador padrão ou revisão); `ACTION_DIAL` só abre discador | `tel:` sempre mostra confirmação do sistema; CallKit é para VoIP, não para discagem automática; não há API pública para discar celular sem interação | Sequência automática Evandro→Ana Paula→Amanda garantida no Android; no iOS é assistida com botões grandes e fala; registrar como limitação |
| **Detecção de atendimento/duração** | `TelephonyManager`/`CallLog` com `READ_CALL_LOG` (restrito no Play; em sideload possível); `CallScreeningService` exige papel de discador | Sem acesso ao registro de chamadas; `CXCallObserver` informa chamadas ativas, mas não dá duração/atendimento confiável para chamada `tel:`; app pode ir para segundo plano | Android: duração > 0 = atendeu, senão próximo; iOS: timeout/manual + aviso; nunca afirmar “atendeu” sem evidência |
| **SMS automático** | `SmsManager` com `SEND_SMS` (runtime); Play restringe a apps de mensagens padrão/uso aprovado; em distribuição privada funciona | `MFMessageComposeViewController`/`sms:` exige confirmação e não devolve confirmação de envio; não há envio silencioso | Fallback SMS automático só no Android com permissão; no iOS abre compositor pré-preenchido para a usuária confirmar |
| **GPS/localização** | `FusedLocationProvider`/`LocationManager`; permissões fine/coarse/background; foreground service para coleta contínua; funciona bem em segundo plano com permissão | `CLLocationManager`; “Sempre” autorizado pelo usuário; background location mode + indicador azul; precisão reduzida; última localização | Ordem GPS→rede→último local igual; pedir “sempre” só com consentimento explícito; alertar se permissão negada |
| **Notificações** | Canais (Android 8+), prioridade alta, som/vibração, full-screen intent (restrito), permissão runtime Android 13+, alarmes exatos Android 12+; DND pode silenciar | `UNUserNotificationCenter`: local agendada, ações interativas, time-sensitive; **Critical Alerts** exige entitlement especial da Apple; sem tela cheia garantida; som patterns | Criar canais “Remédios”, “Emergência”, “Alertas do aparelho”; pedir permissão explicando; não depender de critical alerts no MVP |
| **TTS** | `TextToSpeech` pt-BR (voz varia por aparelho; pode baixar dados de voz do sistema); controla stream de mídia/volume; funciona offline se voz instalada | `AVSpeechSynthesizer` pt-BR; voz varia por versão/aparelho; não controla volume do sistema; `AVSpeechUtterance.volume` relativo; background audio mode se necessário | Voz nativa padrão offline + fallback de áudio remoto (Piper/Supertonic) pelo endpoint quando autorizado; nunca modelo local no celular; testar vozes reais |
| **STT/voz** | `SpeechRecognizer` do sistema sob demanda; sem modelo local embutido; áudio pode ir ao endpoint remoto com consentimento | `SFSpeechRecognizer` do sistema quando disponível; áudio ao endpoint remoto com consentimento; permissão de fala; não confiável em segundo plano | Sem transcrição local por modelo embutido; sem rede/nativo, avisar e oferecer botões de cuidado |
| **Alexa** | Alexa é app/serviço externo; EVA expõe endpoints HTTP no Core | Igual | Skill continua Alexa-hosted + backend; app não embute Alexa nem faz Echo falar por conta própria |
| **Telegram** | Bot API é servidor-a-servidor; app não deve rodar bot | Igual | Token/bot só no Core; app recebe status/eventos; abre conversa via deep link `tg://`/`https://t.me` quando útil |
| **Loja de apps** | Google Play exige políticas para SMS/CALL_LOG/background location/foreground service/microfone; opção de APK direto e teste fechado | App Store exige revisão, justificativa de background modes, Privacy Manifest, sem comportamento enganoso; TestFlight/lista privada; conta Apple Developer | Distribuição privada primeiro; se publicar, revisar permissões e textos; prever tempo de revisão e possível rejeição de auto-discagem/SMS |
| **Reinício do aparelho** | `BOOT_COMPLETED` pode reagendar alarmes/notificações e subir serviço (Android moderno limita alguns starts; usar WorkManager/alarmes) | Notificações locais agendadas persistem; app não é iniciado automaticamente; só executa quando usuário abre ou sistema agenda | Lembretes iOS agendados com semanas de antecedência; Android reagenda no boot |
| **Acessibilidade** | TalkBack, fonte grande, contraste, botões físicos/acessibilidade; `Semantics` | VoiceOver, Dynamic Type, Reduce Motion, Switch Control | Testar ambos com leitores reais; não depender só de texto |

## 5. Decisões técnicas detalhadas

### 5.1 Onde roda o Eva Core e o núcleo local do app

- **Núcleo local do app (sempre embutido, só determinístico):** regras em
  Kotlin comum (`shared`) + camada nativa Android Kotlin/Swift fina (lembretes/
  alarmes, corte 21h, classificador de ajuda, alertas de aparelho, agregação
  local de resumo, localização, registro de adesão, sanitização de fala, fila
  offline/retry). É ele que garante o offline-first no Android e no iOS e não
  depende de Go, Termux, rede ou IA.
- **Sem runtime de IA/Core no aparelho:** o app não embute OpenCode, Hermes,
  LLM, modelo local, bibliotecas de inferência (`whisper.cpp`, `sherpa-onnx`,
  `llama.cpp` etc.) nem o Eva Core Go (inclusive via FFI/cinterop). O cliente
  de IA é um cliente HTTP leve e configurável.
- **Eva Core (Go) / endpoint remoto de IA:** concentra agente/persona, STT
  remoto opcional, Telegram, Alexa, gateways, contas/cuidadores, sync durável,
  segredos e auditoria. No modo standalone padrão roda **hospedado/gerenciado**
  (sem administração pelo usuário). No modo avançado roda em host remoto
  (binário/Docker, sem exigir Termux) acessado por HTTPS/Tailscale. O A56 atual
  permanece como modo legado/Termux, compatível pela API Mobile v1. Em modo
  avançado, o cuidador pode configurar um endpoint remoto direto
  (gateway/OpenGate/HermesGate) no Modo Cuidador.
- A API Mobile v1 (ou o contrato OpenAI-compatível do endpoint direto) é a
  fronteira estável entre o app e o cérebro remoto; o app nunca inclui chaves
  de LLM/Telegram/Alexa embutidas.

### 5.2 Configuração local do app (não confundir com `~/.eva`)

O app terá configurações próprias (criptografadas quando sensíveis):
`device_id`, `core_url` (descoberto no pareamento; não digitado pelo usuário),
`management_mode` (`hosted`/`self_hosted`/`legacy_termux`), **configuração do
endpoint remoto de IA** (`ai_endpoint_kind`, `ai_base_url`, `ai_model`,
`ai_auth_mode`, `ai_allow_sensitive`, `ai_source`, status do último teste),
tokens de dispositivo/sessão do cuidador/endpoint direto no Keychain/Keystore,
perfil, contatos em cache, última sincronização, preferências de voz e estado
de atualização. Não existe campo de modelo/runtime local porque não há IA no
aparelho.

No Core, o modo hospedado usa banco relacional/segredo gerenciado do operador
com isolamento por família; os arquivos `~/.eva/config.json`, `telegram.json`,
`help.json`, `matrix.json`, `device_alert.json`, `scheduler.json`,
`help_log.json`, `reminders_log.json`, `alexa/memory.md` (além de
`~/.opengate/config.json`/`~/.hermesgate/config.json` no host remoto)
continuam existindo nos modos auto-hospedado/legado e são adaptados pela API
Mobile v1.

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
- **Modo avançado/legado:** host remoto/A56 via HTTPS com certificado válido
  ou Tailnet; certificado autoassinado só em desenvolvimento explícito com
  aviso.
- **Endpoint remoto de IA direto:** HTTPS com certificado válido obrigatório
  fora de rede privada/Tailnet; HTTP sem TLS só em rede privada com aviso
  explícito no Modo Cuidador. Token/Bearer no cofre do SO, write-only,
  mascarado em UI/logs, nunca no QR ou em backup; URL configurada por cuidador
  autenticado (sem `file://` ou redirecionamento arbitrário); app não envia
  `X-Auto-Approve` por padrão.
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
7. **Sem IA local (QA-16):** conversa livre e transcrição remota dependem de
   rede/endpoint remoto; offline o app mantém apenas as funções locais
   determinísticas e avisa com clareza. Não há OpenCode/Hermes/LLM/modelo local
   no celular, por decisão explícita do dono (memória/consumo).
8. **Memória/bateria:** o app evita serviços contínuos e modelos embutidos;
   metas quantitativas no NFR-02 e telemetria local no diagnóstico (sem dados
   sensíveis).
