# 03 — Arquitetura recomendada e diferenças Android × iOS

## 1. Visão de alto nível

A solução é composta por **três camadas** com fronteiras explícitas:

```
┌──────────────────────────────────────────────────────────────────────┐
│  Eva Mobile (Flutter — Android e iOS)                                │
│  ┌──────────────────────────┐   ┌─────────────────────────────────┐ │
│  │ UI acessível pt-BR       │   │ Núcleo local determinístico     │ │
│  │ Modo Dona Zete/Cuidador  │   │ • lembretes/remédios/agenda     │ │
│  │ Voz/TTS/notificações     │   │ • classificador de ajuda        │ │
│  │ Localização/alertas      │   │ • estado de bateria/parado      │ │
│  └────────────┬─────────────┘   │ • fila offline/idempotência     │ │
│               │                 │ • SQLite criptografado           │ │
│  ┌────────────▼─────────────────┴─────────────────────────────────┐ │
│  │ Camada de plataforma (Kotlin Android / Swift iOS)              │ │
│  │ Telephony/SMS, CallKit/tel:, notificações, TTS/STT, sensores,  │ │
│  │ localização em segundo plano, wake word, foreground service    │ │
│  └───────────────────────────────┬────────────────────────────────┘ │
└──────────────────────────────────┼──────────────────────────────────┘
                                   │ HTTPS + Bearer/device token
                                   │ (SSE/push opcional)
┌──────────────────────────────────▼──────────────────────────────────┐
│  Eva Core (Go existente, no A56/Termux ou host da família)          │
│  • API Mobile v1 (autenticação, sync, incidentes, resumo diário)    │
│  • Agente + memória/persona + regras de saúde                       │
│  • Bot Telegram (token/allowed_users) e integração Matrix opcional  │
│  • Endpoints Alexa (/api/alexa/chat, /api/alexa/result)             │
│  • Scheduler/reminders/help/devicealert/location (compatibilidade)  │
│  • Segredos, logs, consentimentos, retenção                         │
└───────────────┬───────────────────────────────┬─────────────────────┘
                │ OpenAI-compatible             │ Telegram/Matrix/Alexa
┌───────────────▼──────────────────┐   ┌────────▼─────────────────────┐
│ Gateway LLM (política de fallback)│   │ Serviços externos            │
│ AI-gatiator / API direta          │   │ Telegram Bot API, Matrix,    │
│ → OpenGate (:2211)                │   │ Amazon Alexa, GPS/APNs/FCM   │
│ → HermesGate (:2212, :free opt-in)│   └──────────────────────────────┘
└───────────────────────────────────┘
```

### 1.1 Princípios arquiteturais

1. **O aparelho é a fonte da verdade do que só ele pode fazer:** notificação
   local, TTS, discagem, SMS, sensores, GPS, captura de voz. O Core não tenta
   simular chamada/SMS do iPhone.
2. **O Core é a fonte da verdade de segredos e integrações:** token do
   Telegram, token Alexa, chaves de LLM, contatos completos e histórico
   durável. O app recebe apenas o necessário (ex.: os números dos contatos
   para poder ligar offline, protegidos localmente).
3. **Offline-first nas funções de cuidado:** remédio, socorro, TTS e registro
   funcionam sem rede; rede melhora (Telegram, LLM, localização remota, sync).
4. **Determinístico antes de IA:** emergência/ajuda/recado e lembretes nunca
   dependem do LLM; o agente só conversa e ajuda em tarefas gerais.
5. **Interface fina de plataforma:** todo código nativo fica atrás de
   interfaces (`ReminderScheduler`, `Telephony`, `SmsSender`, `LocationSource`,
   `NotificationCenter`, `SpeechEngine`, `MotionSource`, `PushChannel`), com
   implementações Android/iOS substituíveis e testáveis.
6. **Sem segredo no cliente:** chaves de LLM/OpenGate/HermesGate e token do
   bot nunca são embarcados no app; o app fala com o Eva Core.

## 2. Comparação de stacks para Android + iOS

Requisitos que pesam na escolha: UI acessível em pt-BR com fontes grandes,
um só time/geração de código, integração profunda com telefonia/SMS/segundo
plano/notificações, voz contínua (Android), chamadas nativas, manutenção por
um dono pessoa física, prazo curto e necessidade de fallback nativo quando o
sistema limita.

| Critério | Flutter (Dart) | React Native (TypeScript) | Kotlin Multiplatform + Swift/Compose |
|---|---|---|---|
| Reuso de UI | **Um código** para Android/iOS (Material/Cupertino adaptável) | Um código JS/TS, componentes nativos | Compose Multiplatform compartilha UI (menos maduro no iOS que Android); SwiftUI nativo no iOS é outro código |
| Reuso de regra de negócio | Alto (Dart puro, portável para classificador/agendador) | Alto (TS), mas runtime JS/Novo Arquitetura adiciona complexidade | **Máximo** (Kotlin compartilhado; Swift interop) |
| Acessibilidade (TalkBack/VoiceOver) | Boa via `Semantics`; widgets próprios exigem cuidado, mas centralizado | Boa com props `accessibility*`; componentes variam por lib | Excelente no nativo; Compose iOS ainda exige validação |
| Chamadas/SMS/call log/foreground service | Plugins + **código nativo Kotlin** (MethodChannel) | Módulos nativos Kotlin; Expo managed não cobre tudo | **Nativo de primeira classe** no Android e Swift no iOS |
| Wake word/microfone contínuo | Serviço nativo Android + plugin de áudio; iOS limitado por SO | Mais difícil (headless JS, battery); precisa nativo | Melhor controle nativo de áudio/VAD nos dois |
| Segundo plano/notificações | `flutter_local_notifications`, WorkManager/BGTask via plugins/nativo | Libs existentes, mas mais pontos de integração JS/nativo | Nativo, sem camada de plugin; mais código por plataforma |
| Velocidade de geração de código | **Alta** — um código + prompts claros | Alta | Média/baixa — duas UIs (se SwiftUI) e configuração Gradle/Xcode |
| Maturidade/risco | Muito maduro; risco principal em plugins nativos | Maduro; risco de dependências e breaking changes | Estável no Android; iOS/Compose em evolução; mais setup |
| Tamanho do app/bateria | Binário maior (~20–40 MB), desempenho bom | Binário médio; bridge/runtime custa em Background | Melhor controle de bateria/desempenho |
| Curva de aprendizado / contratação | Média; Dart simples | Média; JS/TS comum | Alta (Kotlin + Swift + Gradle/Xcode) |
| Adequação ao EVA Go existente | Ótima para cliente; reaproveita contratos HTTP/JSON; Go fica no Core | Boa | Boa; poderia até compartilhar lógica com Go via KMP? Não diretamente |

### 2.1 Recomendação

**Recomenda-se Flutter**, com uma **camada nativa fina em Kotlin (Android) e
Swift (iOS)** para tudo que é crítico de sistema.

Motivos:

1. **Velocidade e consistência de UX:** uma única implementação de telas
   acessíveis (fonte grande, contraste, TalkBack/VoiceOver) reduz divergência
   entre Android e iOS, que é o maior risco para uma usuária idosa.
2. **Regra de negócio em Dart puro:** classificador de ajuda, agendador de
   remédios, cálculo de janela/corte 21h, alertas de bateria/parado, resumo
   diário e fila offline podem ser testados com `flutter test` sem device e
   portados quase 1:1 de `classify.go`/`reminder.go`.
3. **Integrações críticas isoladas:** telefonia, SMS, call log, foreground
   service, notificações exatas, wake word e localização em segundo plano
   ficam atrás de interfaces e plugins nativos Kotlin/Swift; se um plugin
   falhar ou a loja restringir, troca-se só a implementação da plataforma.
4. **Go continua onde é forte:** o Eva Core existente não é reescrito; ganha
   uma API Mobile v1. O app não precisa embutir Go/LLM no iPhone.
5. **Alternativa quando priorizar controle nativo máximo:** se no futuro o
   dono quiser UI 100% nativa e equipe dedicada, o desenho permite migrar a
   camada de plataforma e manter os contratos/API; Kotlin Multiplatform seria
   a segunda opção (compartilha lógica e usa Compose/SwiftUI), e React Native
   a terceira (mais dependente de módulos JS e mais difícil em background/wake
   word contínuo).

**Não recomendado para este caso:** React Native + Expo managed (não cobre
SMS/call log/foreground service/wake word sem eject) e “Kotlin multiplatform +
SwiftUI” no MVP (duplica UI e aumenta prazo) — válidos como evolução futura.

### 2.2 Estrutura sugerida do app Flutter

```
mobile/                         # novo projeto (mesmo repo ou repo separado — QA-01)
├── lib/
│   ├── main.dart
│   ├── app.dart                # rotas, temas, modo Dona Zete/Cuidador
│   ├── core/
│   │   ├── config/             # endpoints, flags, perfis
│   │   ├── storage/            # SQLite criptografado (drift/sqlcipher)
│   │   ├── secure/             # keychain/keystore
│   │   ├── http/               # cliente API v1, retry/idempotência
│   │   ├── events/             # SSE/WebSocket/polling
│   │   └── logging/            # logs sem PII
│   ├── domain/
│   │   ├── help/               # classificador determinístico + testes
│   │   ├── reminders/          # janela, corte 21h, upsert, log
│   │   ├── device_alerts/      # bateria/parado, histerese/cooldown
│   │   ├── daily_summary/      # composição do resumo 21h30
│   │   ├── location/           # ordem GPS/rede/last
│   │   └── chat/               # sessão, sanitização de fala
│   ├── platform/               # interfaces + MethodChannel/Pigeon
│   ├── features/
│   │   ├── zete_home/
│   │   ├── emergency/
│   │   ├── reminders/
│   │   ├── voice/
│   │   ├── caregiver/
│   │   └── privacy/
│   └── l10n/                   # pt_BR
├── android/                    # Kotlin: foreground service, alarmes, SMS,
│                               # Telephony, CallLog, Battery, Motion, TTS/STT
├── ios/                        # Swift: UNUserNotificationCenter, BGTask,
│                               # CLLocationManager, AVSpeech, Shortcuts/Intents
└── test/                       # unitários, widget, ouro/contrato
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

- **Classificador:** pacote Dart `domain/help`, com frases normalizadas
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

### 5.1 Por que não colocar o Go dentro do app?

- iOS não permite executar binário Go como serviço em background; Go mobile
  exigiria reescrita de biblioteca/FFI e ainda assim não resolveria CallKit/
  notificações/SMS. O Eva Core continua em Go onde já funciona (Android/Termux
  ou host), e a API Mobile v1 é a fronteira estável.

### 5.2 Configuração local do app (não confundir com `~/.eva`)

O app terá configurações próprias (criptografadas quando sensíveis):
`device_id`, `core_url`, tokens (Keychain/Keystore), perfil, contatos em cache,
última sincronização, preferências de voz/wake word. O Eva Core mantém
`~/.eva/config.json`, `telegram.json`, `help.json`, `matrix.json`,
`device_alert.json`, `scheduler.json`, `help_log.json`,
`reminders_log.json`, `alexa/memory.md`, além de `~/.opengate/config.json` e
`~/.hermesgate/config.json` quando aplicável. A API Mobile v1 faz a ponte.

### 5.3 Tempo real e push

- **MVP:** SSE/polling enquanto app ativo + long-poll do bot no Core.
- **Pós-MVP:** push FCM/APNs para `/loc`, resposta do Júnior e sync. Requer
  projeto Firebase (Android) e certificado/chave APNs (iOS) — QA-06/QA-15.
- O push é apenas um “cutucão” sem conteúdo sensível; o app busca o payload
  autenticado. Se não houver push, o app drena fila quando aberto e o resumo
  diário é sempre enviado pelo Core (que está sempre online).

### 5.4 Segurança de transporte

- Core exposto somente via Tailscale/túnel TLS privado ou HTTPS com
  certificado válido; Web UI/terminal nunca expostos.
- App valida certificado; certificado autoassinado só em modo
  desenvolvimento explícito (nunca em produção).
- API Mobile v1 separada dos endpoints internos (`/scheduler/*`, `/help/*`,
  `/files/*`, terminal) e protegida por token de dispositivo com escopo.

## 6. Limitações aceitas explicitamente

1. No **iOS** não há garantia de escuta contínua, discagem automática,
   SMS silencioso, leitura de registro de chamadas ou checagem contínua de
   bateria/parado em background. O app oferece o melhor esforço e comunica a
   limitação no modo Cuidador.
2. No **Android** publicado no Google Play, permissões de SMS/CALL_LOG podem
   ser restritas; a distribuição privada (APK) é o caminho recomendado para a
   família, e a publicação pública pode exigir reduzir automação.
3. **Alexa** continua sendo um canal externo; o app não controla o Echo fora
   das APIs dele (Reminders/Skills).
4. **Telegram/Matrix** são nuvens de terceiros; o bot do Telegram não é
   criptografia ponta a ponta (o segredo é do Telegram). Alertas sensíveis
   devem considerar Matrix ou SMS quando o dono exigir confidencialidade
   máxima.
5. **Voz/TTS** variam por aparelho; a qualidade final precisa ser validada em
   aparelhos reais (A56 e iPhone).
