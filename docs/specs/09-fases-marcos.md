# 09 — Fases, marcos e entregáveis

> Estimativas são orientativas para uma pessoa/agente gerando código com
> revisão do dono; o objetivo é dar ordem de execução e critérios de saída,
> não fixar calendário. Cada fase termina com demonstração em ambiente de
> teste (`dry_run`), sem instalar em celular de familiar sem autorização.

## Visão geral

| Fase | Nome | Foco | Depende de | Marco |
|---|---|---|---|---|
| F0 | Fundação técnica e provas de risco (thin client) | projeto **Kotlin Multiplatform + Compose Multiplatform** (Android primeiro, shell iOS depois), camada Swift fina, **app sem IA local**, Eva Core Go hospedado + conta do cuidador/pareamento QR/código com descritor do endpoint remoto de IA, onboarding standalone, notificação/TTS/localização no mínimo viável | specs aprovadas | M0: app “olá Eva” leve instala sozinho no Android, pareia com Core fake/hospedado sem Termux e configura endpoint remoto de IA; shell iOS compilando com limitações documentadas |
| F1 | Núcleo de cuidado (remédios + resumo) | rotina da mãe, lembretes/alarmes offline, TTS nativo, registro de adesão, corte 21h, resumo 21h30, Modo Cuidador básico e remoto autenticado | F0 | M1: rotina da Dona Zete dispara no Android sem internet e configuração remota sincroniza; paridade iOS iniciada |
| F2 | Voz e endpoint remoto de IA | captura de voz sob demanda, STT nativo/remoto, TTS nativo, endpoint remoto configurável (Eva Core/gateway/OpenGate/HermesGate) com URL/autenticação/teste, agente remoto, status Alexa | F1 | M2: conversa por voz ponta a ponta via endpoint remoto com fallback no Core e estado offline claro |
| F3 | Socorro, ajuda e localização | classificador local, alerta Telegram/Matrix, áudio, localização GPS, fila/retry offline com aviso claro, ligações em sequência, resposta do Júnior | F1/F2 | M3: emergência simulada ponta a ponta (online e offline) com contatos de teste |
| F4 | Alertas de aparelho e canais | bateria/parado local, Telegram completo, resumo diário integrado, Alexa status | F1/F3 | M4: alertas de bateria/parado e resumo 21h30 operacionais |
| F5 | Hardening, privacidade e acessibilidade | LGPD, exportar/apagar, segurança multi-workspace/cuidador, atualização assinada, testes TalkBack/VoiceOver, **memória/bateria/tamanho e auditoria de ausência de IA local** | F1–F4 | M5: checklist de privacidade/segurança, acessibilidade e leveza aprovado (Android) |
| F6 | Piloto assistido e distribuição | APK assinado/Play interno (Android primeiro), instalação acompanhada, ajustes de voz/UX, documentação operacional, depois TestFlight/iOS e publicação | F5 | M6: piloto Android com a família aprovado; iOS validado/preparado em seguida |
| F7 | Publicação (opcional) | revisão de políticas Google/Apple, lojas, monitores, atualização automática | F6 + QA-06 | M7: publicação privada/pública decidida (Android primeiro, depois iOS) |

## F0 — Fundação técnica e provas de risco (1–2 semanas)

**Objetivo:** eliminar os riscos de plataforma antes de construir o cuidado.

**Entregáveis:**

- Projeto **Kotlin Multiplatform + Compose Multiplatform** (`mobile/`):
  módulo `shared` (domínio/UI em Kotlin comum) e `androidApp` nativo Kotlin;
  **Android primeiro** como alvo de execução e provas; projeto `iosApp` com
  camada fina em Swift compilando o shell Compose e documentando limitações.
  Tema acessível inicial (tokens do documento 06); navegação Modo Dona Zete/
  Cuidador vazia.
- Camada de plataforma esperada/actual com interfaces
  (`ReminderScheduler`, `NotificationCenter`, `SpeechEngine`, `SpeechInput`,
  `LocationSource`, `Telephony`, `SmsSender`, `MotionSource`, `PushChannel`,
  `AiEndpointConfigStore`) e implementações “fake” para testes; Android nativo
  em Kotlin; iOS em Swift fina. **Sem** runtime/modelo de IA local, sem serviço
  contínuo de microfone e sem Eva Core embutido/FFI.
- Eva Core Go: esqueleto da API Mobile v1 (`/health`, `/auth/pair`, `/device`,
  `/profile`, `/settings/mobile`, `/settings/ai` + `/settings/ai/test`),
  **modo hospedado + provisionamento padrão** e adaptador de compatibilidade
  com arquivos/`legacy_termux`; conta do cuidador (`/caregiver/auth/*`,
  workspaces, membros), geração de QR/código de pareamento com descritor do
  endpoint remoto de IA (sem segredos), autenticação Bearer/sessão, rate limit
  básico, logs sem PII; cliente HTTP Kotlin (Ktor) leve com retry/idempotência
  para API v1 e para endpoint `openai_compatible` (gateway/OpenGate/HermesGate).
- Onboarding standalone sem Termux/terminal/scripts/SSH: escolha “Sou
  cuidador”/“Vou usar a Eva”, login/OTP, criar perfil, QR/código, permissões
  explicadas passo a passo, rodada de teste; tela “Adicionar aparelho”; no Modo
  Cuidador, tela “Endpoint remoto de IA” (URL, tipo, modelo, token write-only,
  testar conexão).
- Provas de risco em aparelhos/emuladores (Android primeiro):
  1. notificação local agendada + TTS pt-BR no Android e prova equivalente no iOS;
  2. captura de voz sob demanda + STT nativo/remoto (sem modelo local) e
     limitação de background iOS;
  3. discagem/SMS em Android (permissões) e comportamento `tel:`/SMS no iOS;
  4. localização GPS→rede→último local com permissões;
  5. pareamento por QR/código gerado pelo cuidador, armazenamento seguro de
     token, descritor do endpoint de IA e sincronização remota de configuração;
  6. **linha de base de leveza:** APK/AAB/IPA sem OpenCode/Hermes/LLM/modelos/
     bibliotecas de inferência/FFI Go; memória PSS/RSS, cold start, bateria
     24 h e tamanho dentro das metas NFR-02; modo avião com funções locais.
- ADRs curtos (decisões de arquitetura) para: **KMP + Compose + camada Swift
  fina** (com trade-offs frente a Flutter registrados), **thin client sem IA
  local (QA-16)**, armazenamento local, estratégia de push, modelo de
  pareamento/conta do cuidador, modos de implantação remota do Core
  (hospedado/auto-hospedado/legado) + endpoint remoto direto, e política de
  chamadas/SMS por plataforma.

**Critério de saída (M0):**

- [ ] Build Android (API 29+) instala em emulador/aparelho e pareia com Core
      fake/hospedado por QR/código; shell iOS (16+) compila em simulador com
      limitações documentadas (iOS é fase seguinte, não bloqueia M0).
- [ ] Onboarding standalone completo no Android em ≤ 5 min, sem
      Termux/terminal/SSH/URL/token, com permissões explicadas e teste local.
- [ ] Conta do cuidador + QR/código de 6 dígitos geram pareamento e alteração
      remota sincronizada por HTTPS; sessão revogável.
- [ ] Um botão de teste agenda notificação local + fala TTS no Android (e no
      shell iOS quando disponível).
- [ ] Endpoint remoto de IA configurável (padrão `eva_core` via pareamento;
      `openai_compatible` com URL/token write-only no Modo Cuidador) com teste
      de conexão; nenhum OpenCode/Hermes/LLM/modelo local/FFI Go no pacote.
- [ ] Linha de base de leveza medida (memória, tamanho, cold start, bateria)
      dentro das metas NFR-02 e modo avião mantendo funções locais.
- [ ] Relatório de limitações reais observadas (não só documentação) anexado
      ao PR/ADR.
- [ ] Nenhum segredo no app/repo; testes unitários básicos passando.

## F1 — Núcleo de cuidado: remédios, lembretes e resumo (2–3 semanas)

**Entregáveis:**

- Domínio Kotlin comum: `Reminder`, cálculo de `next_run`, corte 21h, janela
  `start_date/days`, textos `message_before/after`, upsert idempotente; testes
  com vetores do documento 08.
- Rotina inicial da Dona Zete (`seed-mae`) no Core e no app; Agenda local
  cifrada; sync `GET/POST/PUT /api/v1/reminders` e `/delivered`.
- Notificações por canal + TTS no lembrete; política de atraso/reboot;
  interruptor `/lembretes-off/on` refletido no app/Core.
- Resumo diário 21h30: composição, envio via Core/Telegram, idempotência,
  `atrasado`, tela/histórico no Modo Cuidador, `dry_run`.
- Modo Cuidador básico: PIN/biometria, perfil, remédios, contatos (com
  mascaramento), consentimento inicial; conta remota do cuidador, convite de
  membro, pareamento QR/código e tela “Adicionar aparelho”; sync
  `version`/`ETag` e auditoria.
- Rotina inicial carregada no pareamento (hospedado ou legado), sem pedir
  servidor/terminal ao usuário.

**Critério de saída (M1):**

- [ ] AC-02, AC-03, AC-04 e AC-13.1–13.2 (parte de remédios/resumo) passam.
- [ ] AC-01 e AC-17 (conta/pareamento/sync remota) passam no Android.
- [ ] Rotina de 5 horários (06/08/12/14/20), sem 21/22, verificada em
      Android real/fake; paridade iOS iniciada no simulador.
- [ ] Nenhum “já tomei?” e nenhum envio duplicado em teste de reexecução.
- [ ] Relatório de bateria/memória inicial (Android; iOS depois); nenhum
      serviço contínuo de microfone e nenhum runtime/modelo de IA local.

## F2 — Voz e endpoint remoto de IA (2–3 semanas)

**Entregáveis:**

- Android: captura de voz **sob demanda** pelo botão/atalho (sem serviço
  contínuo de microfone nem modelo embutido), STT do sistema ou
  `/api/v1/voice/transcribe` remoto, bipe, volume ≥ 80%, fila de fala
  serializada, tratamento de socorro em paralelo ao endpoint remoto, “Parar
  voz”/“Ouvir de novo”.
- iOS (fase seguinte, camada Swift fina): botão de escuta, Shortcuts/App
  Intents, STT/TTS nativos, gravação/áudio session; mensagens claras de
  limitação de background.
- App: cliente HTTP leve para endpoint remoto de IA configurável — modo padrão
  `eva_core` (`POST /api/v1/chat`, `GET /chat/result`, `POST /voice/stop`) e
  modo avançado `openai_compatible` direto em gateway/OpenGate/HermesGate
  remoto (URL/modelo/Bearer write-only no cofre, teste de conexão, timeout,
  sem `X-Auto-Approve` por padrão, sem IA local); UX de offline/indisponível
  com “Tentar de novo”.
- Eva Core: `/api/v1/chat`, `/chat/result`, `/voice/transcribe`,
  `/voice/stop`, `/settings/ai` + `/settings/ai/test`, rotas de
  gateway/OpenGate/HermesGate **no servidor** com health check, circuit
  breaker, perfis de modelo rápido (`alexa_*`/voz), política
  `allow_sensitive=false`.
- Memória/persona da Dona Zete compartilhada (`memory.md`); sanitização de fala;
  integração com Alexa mantida e tela de status/teste no Modo Cuidador.
- Conversa salva em `Conversation/Message`; Web UI/Modo Cuidador consulta.

**Critério de saída (M2):**

- [ ] AC-05, AC-06, AC-11 e AC-18.5 passam; latências dentro de NFR-02 em
      teste local.
- [ ] Fallback comprovado com gateway principal desligado, OpenGate desligado
      e HermesGate fake; dados sensíveis bloqueados para `:free`; endpoint
      direto configurado/testado pelo Modo Cuidador com token mascarado.
- [ ] Modo avião mostra aviso claro e mantém cuidado local; nenhuma tentativa
      de IA local; nenhuma chave de LLM/token de bot embutida no app; revisão
      de logs sem PII.

## F3 — Socorro, ajuda, localização e ligações (2–3 semanas)

**Entregáveis:**

- Porte completo do classificador (frases, fonética de “socorro”, confirmação
  de recado) com paridade de testes Go↔Kotlin.
- Fluxo de ajuda/emergência no app: resposta calma falada (TTS nativo),
  alerta ao Core (`POST /help/incidents` com áudio opcional), **fila local
  persistente com retry/backoff e aviso claro quando sem rede** (SMS/ligação
  local como fallback), eventos, ack/resposta do Júnior, cooldown/dedupe,
  recado com confirmação; nada de IA local na classificação/resposta.
- Core: Telegram (texto puro, voz OGG/WAV, localização pin/texto, interceptor
  de resposta do Júnior), Matrix opcional (mantido), fallback SMS/ligação.
- Localização: `/loc`/`/localizacao` remoto via SSE/push/polling, botão do app,
  GPS→rede→último local, timeout 90 s no alerta, permissões e histórico.
- Ligações em sequência Evandro → Ana Paula → Amanda: Android automático com
  permissões/registro de chamada ou timer; iOS assistido com tela/botões/fala;
  `pending` pulado; mascaramento de número; logs/auditoria.
- Modo de teste seguro/dry-run para toda a família de ajuda.

**Critério de saída (M3):**

- [ ] AC-07, AC-08 e AC-12 (ajuda/offline) passam em ambiente de teste; nenhum
      teste aciona 192 ou números reais.
- [ ] Teste real autorizado no Android (contatos de teste) comprova alerta,
      ligação, localização e resposta do Júnior lida em voz alta.
- [ ] Teste no iOS comprova comportamento assistido sem promessa de
      automação impossível.
- [ ] Log de incidentes sem duplicação e com eventos completos.

## F4 — Alertas do aparelho e canais (1–2 semanas)

**Entregáveis:**

- Bateria baixa/crítica + fala para carregar (7–21h) com histerese/cooldown;
  celular parado (4h, 8–21h, sem noite) sem detecção de queda; sincronização
  `device-alert-events`; Telegram e histórico.
- Resumo diário integrando eventos de aparelho/ajuda/localização/conversas,
  destinatários configuráveis.
- Telegram completo: comandos `/fale`, `/volume`, `/loc`, `/lembretes-on/off`,
  `/start`, `/new`, `/status`, token mascarado, testes de API.
- Tela de canais (Telegram/Alexa/Matrix) no Modo Cuidador com status/teste.

**Critério de saída (M4):**

- [ ] AC-09, AC-10 e AC-04 integrado passam.
- [ ] Simulação de bateria/parado no Android real/fake e relatório de limitação
      no iOS.
- [ ] Alertas de aparelho e resumo chegam ao Telegram de teste sem duplicar.

## F5 — Hardening, privacidade e acessibilidade (1–2 semanas)

**Entregáveis:**

- Consentimentos por finalidade, exportação JSON, exclusão local/Core,
  retenção/expurgo automático, telas de privacidade, auditoria.
- Revisão de segurança: TLS, cofre, banco cifrado, `FLAG_SECURE`, backup
  desligado, tokens em log zero, rate limit, revogação de dispositivo.
- Testes com TalkBack/VoiceOver/fonte 200%/contraste; ajustes de UX e textos
  revisados em pt-BR baiano.
- Testes de bateria/desempenho/**leveza** (PSS/RSS, pico, background, tamanho
  ≤ 40 MB, 24 h de bateria); perfis de diagnóstico (memória, fila offline,
  endpoint remoto de IA, `local_ai=false`); auditoria de build sem OpenCode/
  Hermes/LLM/modelos/binários de inferência/FFI Go; documentação operacional
  (instalação do Core, pareamento, endpoint de IA, atualização de tokens,
  suporte).
- Revisão de políticas Google Play/App Store e Privacy Manifest/Data Safety.

**Critério de saída (M5):**

- [ ] AC-14, AC-15, AC-18 e checklist do documento 07 aprovados.
- [ ] Nenhum P0/P1 de segurança/privacidade; relatório de testes e de
      leveza (memória/bateria/tamanho/ausência de IA local) anexado.
- [ ] Roteiro de suporte/piloto escrito e revisado pelo dono.

## F6 — Piloto assistido e distribuição privada (1–2 semanas)

**Entregáveis:**

- Build **Android** assinado (APK/AAB interno ou Play fechado) primeiro, com
  atualização automática/assinada; depois, na fase seguinte de iOS, TestFlight/
  lista privada com camada Swift fina, conforme QA-06.
- Instalação acompanhada no aparelho da Dona Zete (ou aparelho equivalente de
  teste) **sem Termux/terminal/SSH e sem IA local**, usando onboarding guiado,
  conta do cuidador e pareamento por QR/código; configuração de backend
  hospedado (ou legado do A56 se aplicável), endpoint remoto de IA (padrão do
  pareamento ou gateway/OpenGate/HermesGate configurado no Modo Cuidador),
  Telegram, contatos, permissões e testes `dry_run`; só depois ativar contatos
  reais com autorização.
- Piloto de 7–14 dias com família: métricas de lembrete, alertas, voz,
  usabilidade e incidentes; ajustes de voz/volume/posição do aparelho.
- Guia rápido impresso/falado para a família e checklist de manutenção.

**Critério de saída (M6):**

- [ ] Piloto Android sem falha crítica de lembrete/ajuda; família aprova
      usabilidade; instalação standalone sem Termux/terminal/SSH comprovada;
      memória/bateria dentro das metas e funcionamento offline avisado com
      clareza (sem IA local).
- [ ] Limitações de iOS/Android comunicadas e aceitas por escrito na QA-07
      (iOS validado/preparado na sequência, sem bloquear o piloto Android).
- [ ] Configuração remota pelo cuidador autenticado funciona por HTTPS comum
      sem Tailscale/SSH; modo legado/Termux no A56 continua funcional.
- [ ] Plano de rollback/voltar ao EVA Termux documentado.

## F7 — Publicação (opcional, sob decisão do dono)

**Entregáveis:** adequação a políticas de loja, textos legais finais, revisão
de privacidade, página de suporte, versão pública/privada, monitoramento,
atualização automática (Play/App Store e verificador APK sideload), validação
de isolamento multi-workspace e operação do Core hospedado.

**Critério de saída (M7):** decisão do dono sobre publicar; se publicar,
build **Android** aprovado pela loja primeiro e depois **iOS**, com as
permissões restritas justificadas; se manter privado, processo de
atualização/assinatura documentado e modo legado/Termux preservado como opção
avançada.

## Dependências e riscos por fase

| Risco | Fase afetada | Mitigação |
|---|---|---|
| Política Google/Apple bloquear SMS/call log/background | F3/F4/F7 | build privado primeiro; implementar fallback assistido; revisar permissões |
| iOS suspender app e atrasar fala de lembrete/alerta | F1/F4 | notificação local agendada + ação “Ouvir”; comunicar limitação; considerar Echo/Alexa como reforço |
| Latência do endpoint remoto de IA > orçamento de voz | F2 | modelo rápido/gateway remoto, fallback no Core, timeout curto, resposta progressiva, aviso offline |
| Endpoint remoto de IA indisponível/sem rede | F2/F3/F5 | mensagem calma, nenhum fallback para IA local, fila/retry só para eventos de cuidado, “Tentar de novo”, status no Modo Cuidador |
| Endpoint remoto direto mal configurado (URL/token/`:free`) | F2/F5 | validação de URL/TLS, token write-only no cofre, teste de conexão, bloqueio de dados sensíveis em `:free`, auditoria |
| Voz nativa ruim em pt-BR no aparelho | F1/F2 | testar vozes do sistema e áudio remoto Piper/Supertonic via Core; nunca baixar/embutir modelo local no celular |
| Contatos/números não confirmados | F3 | `pending: true`; confirmar com o dono (QA-02) antes de ativar |
| Consumo de memória/bateria do app | F0/F2/F5 | thin client sem IA local, sem serviço contínuo de microfone; medição PSS/RSS/bateria/tamanho e diagnóstico; otimizar clientes HTTP/cache |
| Dados sensíveis em gateway `:free` | F2/F5 | bloqueio padrão e aviso/consentimento (Core e endpoint direto) |
| Usuário espera conversa offline | F1/F2/F6 | UX clara de offline; lembretes/socorro/TTS nativo continuam; explicar que IA é remota e não há IA no aparelho |
| Falta de conta Apple/Google/Amazon | F6/F7 | resolver na F0 (QA-06) para não atrasar distribuição |
| Complexidade do Core hospedado/contas/cuidadores atrasar MVP | F0/F1/F5 | começar com hospedado mínimo + conta/OTP/pareamento/sync; isolamento e hardening evoluem até F5; modo legado permanece compatível |
| Escopo iOS consumir tempo cedo demais | F0–F6 | **Android primeiro** como alvo operacional/piloto; iOS entra com shell Compose + camada Swift fina e validações depois, sem bloquear o MVP Android |
| Usuário comum se perder em configuração técnica | F0/F6 | onboarding em ≤5 min, QR/código, permissões em cartões, nunca exigir Termux/terminal/SSH/URL/token; testes com usuário leigo |
| Isolamento entre famílias no Core hospedado | F1/F5 | `workspace_id` obrigatório em queries/eventos, testes de autorização por papel, revisão de segurança antes de publicação |
