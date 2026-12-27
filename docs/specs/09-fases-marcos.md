# 09 — Fases, marcos e entregáveis

> Estimativas são orientativas para uma pessoa/agente gerando código com
> revisão do dono; o objetivo é dar ordem de execução e critérios de saída,
> não fixar calendário. Cada fase termina com demonstração em ambiente de
> teste (`dry_run`), sem instalar em celular de familiar sem autorização.

## Visão geral

| Fase | Nome | Foco | Depende de | Marco |
|---|---|---|---|---|
| F0 | Fundação técnica e provas de risco | projeto Flutter, camada nativa, pareamento, notificação/TTS/localização no mínimo viável | specs aprovadas | M0: app “olá Eva” roda em Android e iOS com pareamento e notificação local |
| F1 | Núcleo de cuidado (remédios + resumo) | rotina da mãe, lembretes offline, TTS, corte 21h, resumo 21h30, Modo Cuidador básico | F0 | M1: rotina da Dona Zete dispara em Android/iOS sem internet |
| F2 | Voz e inteligência | wake word Android, STT/TTS, agente via Eva Core/gateways, voz/TTS completo, status Alexa | F1 | M2: conversa por voz ponta a ponta com fallback de gateways |
| F3 | Socorro, ajuda e localização | classificador, alerta Telegram/Matrix, áudio, localização GPS, ligações em sequência, resposta do Júnior | F1/F2 | M3: emergência simulada ponta a ponta com contatos de teste |
| F4 | Alertas de aparelho e canais | bateria/parado, Telegram completo, resumo diário integrado, Alexa status | F1/F3 | M4: alertas de bateria/parado e resumo 21h30 operacionais |
| F5 | Hardening, privacidade e acessibilidade | LGPD, exportar/apagar, segurança, testes TalkBack/VoiceOver, desempenho/bateria | F1–F4 | M5: checklist de privacidade/segurança e acessibilidade aprovado |
| F6 | Piloto assistido e distribuição | APK privado/TestFlight, instalação acompanhada, ajustes de voz/UX, documentação operacional | F5 | M6: piloto com a família aprovado |
| F7 | Publicação (opcional) | revisão de políticas Google/Apple, lojas, monitores | F6 + QA-06 | M7: publicação privada/pública decidida |

## F0 — Fundação técnica e provas de risco (1–2 semanas)

**Objetivo:** eliminar os riscos de plataforma antes de construir o cuidado.

**Entregáveis:**

- Projeto Flutter (`mobile/`) com Android/iOS compilando; tema acessível
  inicial (tokens do documento 06); navegação Modo Dona Zete/Cuidador vazia.
- Camada de plataforma com interfaces (`ReminderScheduler`, `NotificationCenter`,
  `SpeechEngine`, `LocationSource`, `Telephony`, `SmsSender`, `MotionSource`,
  `PushChannel`) e implementações “fake” para testes.
- Eva Core: esqueleto da API Mobile v1 (`/health`, `/auth/pair`, `/device`,
  `/profile`, `/settings/mobile`), autenticação Bearer, rate limit básico,
  logs sem PII; cliente HTTP Dart com retry/idempotência.
- Provas de risco em aparelhos/emuladores:
  1. notificação local agendada + TTS pt-BR em Android e iOS;
  2. foreground service de microfone (Android) e limitação de background iOS;
  3. discagem/SMS em Android (permissões) e comportamento `tel:`/SMS no iOS;
  4. localização GPS→rede→último local com permissões;
  5. pareamento por QR/código e armazenamento seguro de token.
- ADRs curtos (decisões de arquitetura) para: Flutter + camada nativa,
  armazenamento local, estratégia de push, modelo de pareamento, política de
  chamadas/SMS por plataforma.

**Critério de saída (M0):**

- [ ] Build Android (API 29+) e iOS (16+) instala em emulador/simulador e
      pareia com Core fake.
- [ ] Um botão de teste agenda notificação local + fala TTS em ambos.
- [ ] Relatório de limitações reais observadas (não só documentação) anexado
      ao PR/ADR.
- [ ] Nenhum segredo no app/repo; testes unitários básicos passando.

## F1 — Núcleo de cuidado: remédios, lembretes e resumo (2–3 semanas)

**Entregáveis:**

- Domínio Dart: `Reminder`, cálculo de `next_run`, corte 21h, janela
  `start_date/days`, textos `message_before/after`, upsert idempotente; testes
  com vetores do documento 08.
- Rotina inicial da Dona Zete (`seed-mae`) no Core e no app; Agenda local
  cifrada; sync `GET/POST/PUT /api/v1/reminders` e `/delivered`.
- Notificações por canal + TTS no lembrete; política de atraso/reboot;
  interruptor `/lembretes-off/on` refletido no app/Core.
- Resumo diário 21h30: composição, envio via Core/Telegram, idempotência,
  `atrasado`, tela/histórico no Modo Cuidador, `dry_run`.
- Modo Cuidador básico: PIN/biometria, perfil, remédios, contatos (com
  mascaramento), consentimento inicial.

**Critério de saída (M1):**

- [ ] AC-02, AC-03, AC-04 e AC-13.1–13.2 (parte de remédios/resumo) passam.
- [ ] Rotina de 5 horários (06/08/12/14/20), sem 21/22, verificada em
      Android real/fake e iOS simulador.
- [ ] Nenhum “já tomei?” e nenhum envio duplicado em teste de reexecução.
- [ ] Relatório de bateria do serviço/alarmes inicial (Android/iOS).

## F2 — Voz e inteligência (2–3 semanas)

**Entregáveis:**

- Android: serviço em primeiro plano de escuta, wake word configurável (“Oi
  Eva”/variações), VAD, STT local/fallback, bipe, volume ≥ 80%, fila de fala
  serializada, tratamento de socorro em paralelo ao agente, “Parar voz”/“Ouvir
  de novo”.
- iOS: botão de escuta, Shortcuts/App Intents, STT/TTS nativos, gravação/áudio
  session; mensagens claras de limitação de background.
- Eva Core: `POST /api/v1/chat`, `GET /chat/result`, `POST /voice/stop`,
  rotas de gateway/OpenGate/HermesGate com health check, circuit breaker,
  perfis de modelo rápido (`alexa_*`/voz), política `allow_sensitive=false`.
- Memória/persona da Dona Zete compartilhada (`memory.md`); sanitização de fala;
  integração com Alexa mantida e tela de status/teste no Modo Cuidador.
- Conversa salva em `Conversation/Message`; Web UI/Modo Cuidador consulta.

**Critério de saída (M2):**

- [ ] AC-05, AC-06, AC-11 passam; latências dentro de NFR-02 em teste local.
- [ ] Fallback comprovado com gateway principal desligado, OpenGate desligado
      e HermesGate fake; dados sensíveis bloqueados para `:free`.
- [ ] Nenhuma chave de LLM/token de bot no app; revisão de logs sem PII.

## F3 — Socorro, ajuda, localização e ligações (2–3 semanas)

**Entregáveis:**

- Porte completo do classificador (frases, fonética de “socorro”, confirmação
  de recado) com paridade de testes Go↔Dart.
- Fluxo de ajuda/emergência no app: resposta calma falada, alerta ao Core
  (`POST /help/incidents` com áudio opcional), eventos, ack/resposta do Júnior,
  cooldown/dedupe, recado com confirmação.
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
- Testes de bateria/desempenho; perfis de diagnóstico; documentação operacional
  (instalação do Core, pareamento, atualização de tokens, suporte).
- Revisão de políticas Google Play/App Store e Privacy Manifest/Data Safety.

**Critério de saída (M5):**

- [ ] AC-14, AC-15 e checklist do documento 07 aprovados.
- [ ] Nenhum P0/P1 de segurança/privacidade; relatório de testes anexado.
- [ ] Roteiro de suporte/piloto escrito e revisado pelo dono.

## F6 — Piloto assistido e distribuição privada (1–2 semanas)

**Entregáveis:**

- Build Android assinado (APK/AAB interno) e iOS via TestFlight/lista privada
  (ou dispositivo pessoal), com contas/credenciais conforme QA-06.
- Instalação acompanhada no aparelho da Dona Zete (ou aparelho equivalente de
  teste), com configuração de Core, Telegram, contatos, permissões e testes
  `dry_run`; só depois ativar contatos reais com autorização.
- Piloto de 7–14 dias com família: métricas de lembrete, alertas, voz,
  usabilidade e incidentes; ajustes de voz/volume/posição do aparelho.
- Guia rápido impresso/falado para a família e checklist de manutenção.

**Critério de saída (M6):**

- [ ] Piloto sem falha crítica de lembrete/ajuda; família aprova usabilidade.
- [ ] Limitações de iOS/Android comunicadas e aceitas por escrito na QA-07.
- [ ] Plano de rollback/voltar ao EVA Termux documentado.

## F7 — Publicação (opcional, sob decisão do dono)

**Entregáveis:** adequação a políticas de loja, textos legais finais, revisão
de privacidade, página de suporte, versão pública/privada, monitoramento.

**Critério de saída (M7):** decisão do dono sobre publicar; se publicar,
build aprovado pela loja com as permissões restritas justificadas; se manter
privado, processo de atualização/assinatura documentado.

## Dependências e riscos por fase

| Risco | Fase afetada | Mitigação |
|---|---|---|
| Política Google/Apple bloquear SMS/call log/background | F3/F4/F7 | build privado primeiro; implementar fallback assistido; revisar permissões |
| iOS suspender app e atrasar fala de lembrete/alerta | F1/F4 | notificação local agendada + ação “Ouvir”; comunicar limitação; considerar Echo/Alexa como reforço |
| Latência de LLM > orçamento de voz | F2 | modelo rápido/OpenGate local, fallback, timeout, resposta progressiva |
| Voz nativa ruim em pt-BR no aparelho | F1/F2 | testar vozes Piper/Supertonic via Core; opção de voz remota |
| Contatos/números não confirmados | F3 | `pending: true`; confirmar com o dono (QA-02) antes de ativar |
| Consumo de bateria do wake word | F2/F5 | serviço otimizado, opção desligar, medição e diagnóstico |
| Dados sensíveis em gateway `:free` | F2/F5 | bloqueio padrão e aviso/consentimento |
| Falta de conta Apple/Google/Amazon | F6/F7 | resolver na F0 (QA-06) para não atrasar distribuição |
