# 08 — Plano de testes e critérios de aceite

## 1. Estratégia de testes

| Camada | O que testar | Ferramentas sugeridas |
|---|---|---|
| Unitário (Kotlin comum) | classificador de ajuda, parser de confirmação, cálculo de próxima execução/corte 21h/janela de datas, histerese/cooldown de bateria/parado, resumo diário, sanitização de fala, fila offline/idempotência, clientes HTTP (mock) | `./gradlew :shared:jvmTest` / `allTests`, Kotlin Coroutines Test, Ktor MockEngine/MockK |
| Contrato | JSONs da API Mobile v1, compatibilidade com `ScheduledTask`/`HelpLogEntry`, erros padronizados, OpenGate/HermesGate fake, pareamento/contas/sync remota, **endpoint remoto de IA** (`eva_core` e `openai_compatible`), `/settings/ai`, `/voice/transcribe`, fila offline de socorro | fixtures JSON + testes de schema + servidor fake + `httptest` no Go |
| UI (Compose Multiplatform) | fluxos Dona Zete/Cuidador/onboarding, textos pt-BR, estados de permissão/erro, acessibilidade (semântica, tamanho de alvo, contraste) | Compose UI Test (`androidComposeTestRule`, `runComposeUiTest`), screenshot/golden quando disponível |
| Integração Android | AlarmManager/WorkManager, notificações, TTS/STT, foreground service, SMS/telefone (emulador com simulação), GPS fake, boot, battery/motion, atualização de APK | emulador Android API 29/33/34/35, aparelho real A56 (SM-A566E) |
| Integração iOS | notificações locais agendadas, BGTask (quando o sistema agendar), AVSpeech, CLLocationManager simulada (GPX), Shortcuts/App Intents, call/SMS assistance (simulador/iPhone real), camada Swift fina | Xcode Simulator iOS 16/17/18 + iPhone real |
| Ponta a ponta | app ↔ Eva Core hospedado fake/real em dry-run ↔ Telegram de teste ↔ gateway fake; alertas sem contatos reais; modo legado/Termux | ambiente de teste com bot Telegram de teste e números fictícios; nunca acionar 192 |
| Acessibilidade | TalkBack/VoiceOver, fonte 200%, contraste, fluxo só com leitor de tela | Android Accessibility Scanner, Xcode Accessibility Inspector, teste manual com usuária/piloto |
| Segurança | token não aparece em log/resposta, TLS, cofre, SQLite cifrado, revogação, rate limit, idempotência, permissões negadas, isolamento por workspace, OTP/MFA, sessão de suporte | testes automatizados + revisão manual/pen test leve |
| Bateria/desempenho/leveza | memória PSS/RSS em uso típico e pico, snapshot de heap, tamanho do APK/IPA, ausência de OpenCode/Hermes/LLM/modelos/binários de inferência/FFI Go, lista de processos/threads, bateria em 24 h, latência de TTS/alerta, cold start, resposta offline | Android Battery Historian/Perfetto/`dumpsys meminfo`, Xcode Instruments/`leaks`, análise de APK/AAB/IPA (`unzip`, `apkanalyzer`, `nm`/`otool`), teste em modo avião |
| Regressão de paridade | mesmos casos de `classify_test.go` e `reminder_test.go` no app (Kotlin) e no Core Go | tabela de vetores compartilhada (`fixtures/help_vectors.json`, `fixtures/reminder_vectors.json`) |

### 1.1 Regras de ouro para testes perigosos

- **Nunca** ligar para 192/SAMU, números reais da família ou contatos externos
  em testes automatizados.
- Testes de emergência usam `dry_run=true`, números fictícios/emulador e
  capturam chamadas em interfaces mockadas; no aparelho real, usar cartão SIM
  de teste/contatos fictícios com autorização explícita do dono.
- Testes de Telegram usam bot/chat de teste, nunca o bot de produção.
- Testes de localização usam GPX/coordenadas fictícias ou modo de simulação;
  nunca publicar localização real em logs/artefatos.

## 2. Matriz de critérios de aceite por funcionalidade

> Formato: `AC-xx` com pré-condição, ação e resultado esperado. Todos os
> critérios marcados `[Android]`/`[iOS]` valem para a plataforma indicada;
> quando divergirem, o comportamento específico está descrito.

### AC-01 — Instalação standalone, pareamento e permissões (FR-01)

- [ ] AC-01.1 Instalação em Android/iOS por loja/APK (ou simulador) abre em
      pt-BR com onboarding guiado; em nenhuma tela do fluxo comum aparecem
      Termux, terminal, scripts, SSH, URL ou token; conclusão em ≤ 5 min por
      usuário comum.
- [ ] AC-01.2 No primeiro uso, o app explica o consentimento em linguagem
      simples e só avança após aceite registrado (`ConsentRecord`).
- [ ] AC-01.3 O cuidador autenticado gera QR + código de 6 dígitos; escanear
      ou digitar o código cria `device_id`, tokens, carrega perfil/rotina e o
      descritor do endpoint remoto de IA (tipo/URL/modelo/auth_mode, sem
      segredos); código expirado/errado retorna erro claro e bloqueia após 5
      tentativas.
- [ ] AC-01.4 Tokens ficam no Keychain/Keystore e não aparecem em logs,
      backups ou `SharedPreferences`/`UserDefaults`; QR não contém segredos
      nem dados de saúde.
- [ ] AC-01.5 Negar notificação/microfone/localização não fecha o app; cada
      permissão é explicada em cartão passo a passo com “Permitir”/“Agora não”,
      a função degrada e o Modo Cuidador lista o estado da permissão.
- [ ] AC-01.6 “Sair e apagar” remove banco local, arquivos temporários e
      tokens, e o Core marca o dispositivo como revogado; novas chamadas com
      os tokens antigos retornam `401/403`.

### AC-16 — Distribuição, atualização automática e suporte (FR-16)

- [ ] AC-16.1 Build Android assinado (AAB/APK) e iOS (TestFlight) instalam e
      atualizam pelo canal da loja sem pedir Termux/terminal/scripts/SSH.
- [ ] AC-16.2 Em APK sideload, o verificador de atualização avisa “Nova versão
      disponível”, atualiza assinado em ≤ 2 toques e preserva lembretes,
      contatos, contas e consentimentos após migração.
- [ ] AC-16.3 O backend hospedado é provisionado automaticamente no onboarding
      do cuidador; o app descobre o endpoint pelo QR/código e não pede URL,
      token, Docker, script ou variável de ambiente.
- [ ] AC-16.4 “Preciso de ajuda” exporta diagnóstico sem PII/segredos e a
      sessão de suporte temporária expira em ≤ 30 min, é revogável, auditada
      e não expõe terminal/SSH.
- [ ] AC-16.5 O app continua pareando e funcionando com o Eva Core legado no
      A56 (Termux) via `/api/v1`, selecionado em “Avançado/Legado”, sem
      alterar o fluxo comum do usuário standalone.

### AC-17 — Conta do cuidador e configuração remota (FR-17)

- [ ] AC-17.1 O cuidador cria/entra na conta por OTP/senha, ativa MFA quando
      disponível, convida até 3 cuidadores e remove acesso; sessões removidas
      deixam de funcionar (`401/403`).
- [ ] AC-17.2 O cuidador altera remédios/contatos/alertas em outro aparelho
      autenticado e o aparelho da pessoa cuidada sincroniza por HTTPS comum,
      sem Tailscale/SSH/VPN, com auditoria e `version`/`ETag`.
- [ ] AC-17.3 Isolamento por workspace/família: um cuidador de uma família não
      lista, lê nem altera dispositivos/remédios/logs de outra família.
- [ ] AC-17.4 Ações administrativas (revogar dispositivo, remover cuidador,
      apagar dados, editar canais) exigem step-up e geram `AuditLog`.
- [ ] AC-17.5 Remover/revogar cuidador ou dispositivo invalida tokens e
      comanda limpeza segura no app ao reconectar; Tailscale/SSH não aparecem
      como requisito no fluxo comum.

### AC-02 — Perfil e rotina (FR-02)

- [ ] AC-02.1 Aplicar a rotina padrão cria exatamente 5 lembretes
      (`mae-06h`, `mae-08h`, `mae-12h`, `mae-14h`, `mae-20h`), sem `mae-21h`
      nem `mae-22h`; reaplicar não duplica.
- [ ] AC-02.2 Textos e janelas batem com os do documento 04: 08h e 20h usam
      Prednisona/Labirin nos 5 dias e mensagem “antes/depois” com Nebilet/Crestor.
- [ ] AC-02.3 Alterações no Modo Cuidador exigem PIN/biometria, gravam
      `AuditLog` e sincronizam com o Core.
- [ ] AC-02.4 A persona usada no app é a mesma da Alexa (`memory.md`), com
      “Dona Zete”, sem artigo antes de nomes, regras de saúde e 192.

### AC-03 — Lembretes de remédios (FR-03)

- [ ] AC-03.1 Às 06:00 (horário local), com o app em segundo plano e sem
      internet, o lembrete dispara uma única notificação com o texto completo
      e TTS pt-BR (quando o aparelho permite), dentro de ±60 s `[Android]` ou
      na janela do sistema `[iOS]`.
- [ ] AC-03.2 O lembrete **não** pergunta “já tomei?”, não exige toque nem
      reenvia; o log registra um único `enviado`.
- [ ] AC-03.3 `POST /api/v1/reminders` com `daily@21:00`, `daily@22:00` ou
      `weekly@mon-21:30` é rejeitado com `422` no Core e no app.
- [ ] AC-03.4 Um lembrete atrasado após as 21:00 não dispara; um lembrete
      perdido dentro da janela de 15 min é recuperado no máximo uma vez ao
      religar o aparelho, sem despejar vários antigos.
- [ ] AC-03.5 `Prednisona/Labirin`: no dia anterior ao `start_date` e depois
      do 5º dia, a fala de 8h menciona só Nebilet e a de 20h só Crestor;
      durante os 5 dias menciona os três medicamentos/itens conforme texto.
- [ ] AC-03.6 `/lembretes-off` no Telegram desliga os avisos; nenhum dispara
      enquanto desligado; `/lembretes-on` religa sem despejar atrasados.
- [ ] AC-03.7 Após reinício do Android, os alarmes são reagendados; no iOS,
      notificações locais seguem agendadas mesmo após fechar o app.
- [ ] AC-03.8 Nenhum código de detecção de queda por acelerômetro existe ou é
      acionado nos testes de movimento/impacto.

### AC-04 — Resumo diário 21h30 (FR-04)

- [ ] AC-04.1 Às 21:30 local, com a opção ativa, um resumo é gerado com data,
      lembretes enviados (status `enviado`, sem afirmar adesão), incidentes,
      alertas de aparelho, última localização (se permitida), resumo curto de
      conversas e primeiro lembrete do dia seguinte.
- [ ] AC-04.2 O resumo é enviado ao destinatário configurado e fica visível
      no Modo Cuidador; gerar duas vezes no mesmo dia não duplica o envio
      automático (`id = summary:YYYY-MM-DD`).
- [ ] AC-04.3 Sem internet às 21:30, o resumo fica `atrasado` e é enviado ao
      reconectar, com horário original e de envio.
- [ ] AC-04.4 O resumo não é bloqueado pelo corte das 21:00 dos remédios.
- [ ] AC-04.5 “Gerar resumo de teste” funciona em `dry_run` e não envia
      mensagem real quando o modo teste está ativo.

### AC-05 — Voz, STT remoto/nativo e TTS (FR-05)

- [ ] AC-05.1 `[Android]` Tocar em “Falar com a Eva” (ou usar atalho/assistente
      do sistema “Oi Eva”, se configurado) dispara bipe, sobe volume de mídia
      para ≥ 80% se necessário e abre a escuta em ≤ 1,5 s; microfone só fica
      ativo durante a interação, sem serviço contínuo de escuta nem modelo de
      wake word embutido.
- [ ] AC-05.2 `[iOS]` O botão “Falar com a Eva” e o atalho Siri/App Intents
      abrem a escuta; o app deixa claro que não escuta em segundo plano.
- [ ] AC-05.3 A resposta do agente é falada por inteiro, sanitizada (sem
      markdown/links/emojis), em voz pt-BR lenta e nativa quando disponível;
      “Parar voz” interrompe no meio e “Ouvir de novo” repete; sem voz nativa,
      mostra notificação/texto e registra a limitação.
- [ ] AC-05.4 Se o STT não entender, o app avisa e pede para repetir; um
      “socorro” dito enquanto o endpoint remoto pensa é tratado na hora pelo
      classificador local, sem esperar a rede; sem rede e sem STT do sistema,
      o app avisa e oferece botões de socorro/ajuda/recado.
- [ ] AC-05.5 O próprio TTS não dispara comandos nem confirma recado (teste
      com eco/volume alto).
- [ ] AC-05.6 Nenhum arquivo/modelo/processo de STT ou wake word local
      (`whisper.cpp`, `sherpa-onnx`, `openWakeWord`, `Porcupine`) existe no
      pacote/processo do app; transcrição usa sistema nativo ou endpoint remoto
      com consentimento e áudio temporário apagado após uso.

### AC-06 — Alexa (FR-06)

- [ ] AC-06.1 O Core mantém `POST /api/alexa/chat` e `GET /api/alexa/result`
      com Bearer, limites (corpo 8 KB, texto 500, resposta 600, `wait_ms`
      máx. 7 s) e 401/503 nos casos sem token/token curto.
- [ ] AC-06.2 O Modo Cuidador mostra status da Alexa e token mascarado; o
      teste de conexão funciona sem expor token.
- [ ] AC-06.3 A skill continua respondendo com a persona da Dona Zete e
      lembra que lembretes da Alexa são separados dos locais.

### AC-07 — Localização `/loc` (FR-07)

- [ ] AC-07.1 `/loc` e `/localizacao` no Telegram (usuário autorizado) pedem
      o fix ao aparelho e respondem com latitude, longitude, precisão, fonte,
      horário, link do Google Maps e pin nativo.
- [ ] AC-07.2 A ordem é GPS (30 s) → rede (15 s) → último local (10 s); falha
      total devolve mensagem clara e não inventa coordenadas.
- [ ] AC-07.3 Último local conhecido é marcado como desatualizado quando for
      o caso; usuário não autorizado recebe “Acesso negado”.
- [ ] AC-07.4 Localização só é coletada sob demanda/alerta/`/loc`; desligar a
      permissão ou o consentimento impede a coleta e explica o impacto.
- [ ] AC-07.5 Em AJUDA/EMERGÊNCIA a localização vai em até 90 s após o texto,
      sem atrasar as ligações; se falhar, o alerta avisa para ligar para ela.

### AC-08 — Socorro e ajuda (FR-08)

- [ ] AC-08.1 O classificador reconhece as frases de emergência/ajuda/recado
      e rejeita falsos positivos (`me ajuda a ligar a TV`, `primeiros
      socorros`, `o carro`), com os mesmos resultados dos testes Go.
- [ ] AC-08.2 “Oi Eva, socorro”/“Emergência” (incluindo STT “Só Corvo!”)
      dispara EMERGÊNCIA sem confirmação; a resposta falada é exatamente a
      resposta calma com SAMU “um nove dois”.
- [ ] AC-08.3 O Telegram recebe texto puro com nível, transcrição, hora,
      bateria e aparelho; quando há áudio, recebe voz OGG/Opus (ou WAV).
- [ ] AC-08.4 Em EMERGÊNCIA, o app liga em sequência Evandro → Ana Paula →
      Amanda (pulando `pending`), registra e avisa cada tentativa no Telegram;
      para no primeiro atendimento ou resposta do Júnior `[Android automático;
      iOS assistido com botões e fala]`.
- [ ] AC-08.5 Em AJUDA, o Telegram sai na hora e as ligações só começam após
      5 min sem resposta do Júnior; se o Júnior responder antes, a sequência
      é cancelada e o app fala “Recado do Júnior: …”.
- [ ] AC-08.6 Dois alertas do mesmo nível em < 60 s (ou mesmo texto em < 120 s)
      não são reenviados; o segundo fica `duplicado` e ela ouve a mesma
      resposta calma.
- [ ] AC-08.7 Recado só é enviado após “sim/pode mandar”; “não/deixa” cancela;
      recado nunca liga nem envia SMS por sucesso.
- [ ] AC-08.8 Sem internet, o fallback tenta SMS e/ou ligação conforme
      plataforma/permissão, o incidente fica `pendente_offline` na fila com
      retry/backoff persistente, a usuária/cuidador veem aviso claro de aviso
      remoto pendente e a resposta calma local é falada; ao reconectar, a fila
      é drenada com `Idempotency-Key` sem duplicar alerta e marcando
      `atrasado`/`sent_at` original. O 192 nunca é acionado automaticamente.
- [ ] AC-08.9 Nenhum fluxo detecta queda por acelerômetro e nenhum fluxo de
      ajuda/socorro chama IA local ou depende do endpoint remoto de IA para
      classificar, responder ou registrar.

### AC-09 — Bateria baixa e celular parado (FR-09)

- [ ] AC-09.1 Bateria 14% sem carregar gera um aviso `battery_low`; 4% gera
      `battery_critical`; ficar em 14% novamente dentro de 60 min não repete.
- [ ] AC-09.2 Carregar ou atingir 20% rearma; nova queda abaixo de 15% volta
      a avisar respeitando cooldown.
- [ ] AC-09.3 Entre 7h e 21h, bateria < 15% fala o pedido para carregar
      (respeitando cooldown 30 min e `speak_off`); fora da janela não fala.
- [ ] AC-09.4 Sem movimento/interação por 4 h entre 8h e 21h gera um aviso de
      celular parado e apenas um por episódio; noite não conta e dia novo zera.
- [ ] AC-09.5 Alertas chegam ao Telegram configurado e ao histórico do modo
      Cuidador; nenhum pede confirmação à Dona Zete.
- [ ] AC-09.6 `[iOS]` Quando o sistema suspender o app, o diagnóstico mostra
      a limitação e não registra evento falso; `[Android]` alertas funcionam
      com tela apagada dentro das permissões concedidas.

### AC-10 — Telegram (FR-10)

- [ ] AC-10.1 Comandos `/start`, `/new`, `/status`, `/fale`, `/volume`,
      `/lembretes-on/off`, `/loc`/`/localizacao` respondem corretamente;
      `/fale` tolera NBSP/caracteres invisíveis; comandos desconhecidos
      orientam com `/start`.
- [ ] AC-10.2 Usuário fora de `allowed_users` recebe “Acesso negado”; lista
      vazia nega todos.
- [ ] AC-10.3 Respostas são texto puro, divididas em até 4096 caracteres;
      token nunca aparece em log/erro/tela.
- [ ] AC-10.4 Resposta do Júnior (texto/áudio) a pedido aberto é falada em
      voz alta com bipe e cancela a escalada; comandos não contam como resposta.

### AC-11 — Endpoint remoto de IA configurável (FR-11)

- [ ] AC-11.1 Modo padrão `eva_core`: `POST /api/v1/chat` devolve resposta do
      agente no prazo para texto; em canal de voz devolve texto sanitizado e
      completo; trabalho pesado devolve `pending` e `GET /chat/result` entrega
      depois; `/api/v1/voice/transcribe` transcreve áudio temporário e apaga o
      arquivo.
- [ ] AC-11.2 Com o gateway principal fora (timeout/5xx/429), o Core tenta
      OpenGate e, se permitido/não sensível, HermesGate; registra rota,
      modelo, latência e fallback. No app inexiste fallback para IA local.
- [ ] AC-11.3 OpenGate recebe Bearer (quando configurado), `X-Session-Id` e
      `X-Auto-Approve` apenas em sessão confiável; HermesGate recebe
      `auto-free`/`:free` e trata SSE de chunk único corretamente.
- [ ] AC-11.4 Dados sensíveis (transcrição de ajuda, localização, rotina de
      remédios) nunca são enviados ao HermesGate/`:free` com a política padrão,
      nem pelo Core nem pelo app em endpoint direto.
- [ ] AC-11.5 Falha total do endpoint/Core responde de forma calma, não quebra
      lembrete/socorro/TTS local e não vaza chaves/tokens em erro/log; o app
      mostra banner de offline/indisponível e botão “Tentar de novo”.
- [ ] AC-11.6 O cuidador autenticado (local ou remoto) configura endpoint
      remoto (`kind`, `base_url`, `model`, `auth_mode`, token write-only,
      `allow_sensitive`, timeout) em `/api/v1/settings/ai` ou no Modo Cuidador,
      testa conexão (`/settings/ai/test`, `/v1/models`, `/healthz`), vê status/
      latência e o token sempre mascarado em UI/log/resposta/exportação;
      `AuditLog` registra a alteração e `config_changed` sincroniza no aparelho.
- [ ] AC-11.7 Modo direto `openai_compatible` (gateway/OpenGate/HermesGate):
      app chama `POST <base_url>/v1/chat/completions` com Bearer do cofre, sem
      `X-Auto-Approve` por padrão, timeout/erros tratados, URL validada (sem
      `file://`/loopback/redirect arbitrário; HTTP privado só com aviso
      explícito) e token removido em “Sair e apagar”/revogação.
- [ ] AC-11.8 O app nunca contém chave de LLM/token de bot embutido nem
      binário/modelo de OpenCode/Hermes/LLM; apenas fala com o Core/endpoint
      remoto e exibe status das rotas no modo Cuidador.

### AC-12 — Offline, atendimento local e sincronização (FR-12)

- [ ] AC-12.1 Com rede desligada (modo avião), lembrete/alarme local,
      classificação de socorro, resposta calma, TTS nativo quando disponível,
      registro de adesão, localização (GPS), alertas de bateria/celular parado e
      tentativa de SMS/ligação funcionam; alerta/Telegram/eventos ficam na fila
      com estado visível no modo Cuidador.
- [ ] AC-12.2 Sem rede, “Falar com a Eva”/conversa livre mostra mensagem clara
      de que a conversa precisa de internet e que os remédios e o socorro
      continuam funcionando; nenhuma tentativa de IA local/processo de modelo é
      iniciada; o botão “Tentar de novo” funciona ao voltar a rede.
- [ ] AC-12.3 Ao reconectar, a fila é drenada em ordem, com
      `Idempotency-Key`; reenvio do mesmo incidente não duplica no Core/Telegram;
      itens antigos ficam `atrasado` com horário original e não são despejados
      como novos; chat não é reenviado automaticamente sem ação da usuária.
- [ ] AC-12.4 Conflito de edição de lembrete converge para a versão mais
      recente sem apagar histórico de disparos.
- [ ] AC-12.5 A fila sobrevive a reinício/crash do app, tem tamanho máximo e
      expurgo, e não cresce indefinidamente em uso offline prolongado.

### AC-13 — Modo Cuidador (FR-13)

- [ ] AC-13.1 Sem PIN/biometria não é possível acessar configurações, logs,
      contatos ou exportar/apagar dados.
- [ ] AC-13.2 Todas as telas listadas no documento 06 existem e mostram dados
      reais do Core/diagnóstico; ações sensíveis pedem confirmação e auditam.
- [ ] AC-13.3 “Testar ajuda/emergência” funciona em `dry_run` sem ligar para
      contatos reais.
- [ ] AC-13.4 A tela “Endpoint remoto de IA” permite ver tipo/URL/modelo/status,
      testar conexão e alterar URL/tipo/modelo/token (mascarado, write-only),
      avisa sobre `:free`/dados sensíveis e deixa explícito que nenhuma IA/
      runtime é instalado no celular; diagnóstico mostra memória, fila offline
      e `local_ai=false`.

### AC-14 — Privacidade/LGPD (FR-14)

- [ ] AC-14.1 Consentimentos por finalidade são registrados com versão e
      podem ser revogados; revogar localização desliga `/loc`/coleta e explica
      o impacto.
- [ ] AC-14.2 Exportação JSON contém os dados do titular e não contém tokens
      em claro; exclusão remove dados locais/Core respeitando retenção legal.
- [ ] AC-14.3 Logs/respostas de erro nunca contêm tokens, chaves ou áudio
      bruto; banco local cifrado e backup automático desabilitado.
- [ ] AC-14.4 Tela de privacidade lista destinatários (Telegram/Matrix/Alexa/
      endpoint remoto de IA/provedor LLM/push) e retenção; `allow_sensitive`
      do HermesGate/`:free` está desligado por padrão também no endpoint direto.

### AC-15 — Acessibilidade (FR-15)

- [ ] AC-15.1 TalkBack e VoiceOver percorrem a tela inicial e executam “Pedir
      ajuda” em ≤ 2 gestos, anunciando botões e resultados.
- [ ] AC-15.2 Fonte do sistema em 200% mantém todos os botões/textos críticos
      visíveis e acionáveis, sem truncar ações.
- [ ] AC-15.3 Contraste ≥ 4.5:1 em textos e ≥ 3:1 em ícones; botões críticos
      ≥ 56 dp (recomendado 64 dp).
- [ ] AC-15.4 Todos os textos de fala e tela principais em pt-BR, sem artigo
      antes de nomes, revisados por falante baiano.

### AC-18 — App fino, leveza e ausência de IA local (FR-01/FR-11/FR-12, NFR-02)

- [ ] AC-18.1 Análise estática/binária do APK/AAB e IPA não encontra
      OpenCode, Hermes, LLM, pesos/modelos (`.gguf`, `.bin` de modelo, `.tflite`
      de LLM etc.), `whisper.cpp`, `sherpa-onnx`, `openWakeWord`, `Porcupine`,
      bibliotecas de inferência nem o Eva Core Go/FFI; não há download de
      modelo em runtime.
- [ ] AC-18.2 Memória em uso típico ≤ 150 MB PSS (Android) e ≤ 120 MB (iOS),
      pico ≤ 250 MB, background ≤ 40 MB, sem vazamento em 24 h; instalação
      ≤ 40 MB; cold start ≤ 2,5 s.
- [ ] AC-18.3 Bateria em uso típico sem chamadas de voz ≤ 3% em 24 h; não há
      serviço contínuo de microfone/wake word em primeiro plano; microfone só
      ativa durante “Falar com a Eva”.
- [ ] AC-18.4 Em modo avião permanecem funcionando: lembretes/alarmes, TTS
      nativo (quando instalado), registro de adesão, localização, alerta de
      bateria/celular parado e socorro com fila/retry/aviso claro; conversa/STT
      remoto ficam claramente indisponíveis, sem IA local.
- [ ] AC-18.5 O endpoint remoto de IA é configurável por pareamento e pelo
      Modo Cuidador (URL, tipo, autenticação/token, modelo, teste de conexão);
      padrão `eva_core` hospedado; troca para gateway/OpenGate/HermesGate
      remoto funciona sem instalar nada no aparelho e com auditoria/segredo
      protegido.

## 3. Casos de teste de paridade (vetores)

### 3.1 Classificador de ajuda (exemplos mínimos)

| Entrada | Nível esperado | Observação |
|---|---|---|
| `Oi Eva, socorro` | emergencia | normal |
| `Emergência` | emergencia | PR #17 |
| `Só Corvo!` | emergencia | fala curta, fonética |
| `me socorre` / `estou caída` | emergencia | frases |
| `chama o SAMU` | emergencia | não liga 192 sozinho |
| `me ajuda` | ajuda | fala curta |
| `me ajuda a ligar a TV` | none | tarefa, não alerta |
| `primeiros socorros` | none | não é socorro |
| `o carro` / `sou cozinheira` | none | falsos positivos |
| `fala com meu filho que eu já almocei` | recado (msg “que eu já almocei”) | confirmação |
| `mas fala pra meu filho ...` | recado | “mas” inicial |
| `Oi Eva, sim` / `pode mandar` | confirmação sim | só fala curta |
| `não, deixa` | confirmação não | não envia |
| `que horas são` | none | segue para agente |

### 3.2 Agendador/lembretes

- `daily@06:00` → permitido; `daily@20:59` → permitido; `daily@21:00` →
  rejeitado; `weekly@mon-21:30` → rejeitado; `every@2h` → permitido.
- Janela `start_date=2026-12-21`, `days=5`: dispara de 21/12 a 25/12
  inclusive; em 20/12 usa `message_before` (se houver); em 26/12 usa
  `message_after` (se houver) ou para.
- `next_run` recalculado corretamente após virada de dia/ano bissexto/fuso
  `-03:00` e `America/Bahia`.
- Reenvio da rotina (`POST /reminders/seed-mae`) é idempotente.

### 3.3 Alertas de aparelho

- Bateria: 15%/14%/5%/4%, carregando, 20% rearme, cooldown 60 min.
- Parado: 4 h dentro de 8–21; 4 h começando 20h (só conta até 21h); noite
  não conta; interação no Telegram zera; dia novo zera; sem movimento por
  acelerômetro = parado, mas nenhum evento de queda.

## 4. Aparelhos e ambientes de teste

| Ambiente | Uso |
|---|---|
| Android emulador API 29 (Android 10), API 33 (13), API 34/35 | matriz de permissões/notificações/foreground service; alvo primário do MVP |
| Android real A56 (SM-A566E) — referência do EVA atual | testes de voz, TTS, volume, Telegram, GPS, bússola de chamadas, bateria, atualização de APK |
| iPhone físico suportado (iOS 16+) + Simulador | fase posterior: notificações locais, TTS, localização GPX, Shortcuts, limitações de call/SMS |
| Eva Core hospedado fake (servidor HTTP local) | contratos, contas/papéis, pareamento, sync remota, falhas 401/429/5xx/timeout, fallback de gateways |
| Eva Core real em `dry_run` | integração ponta a ponta com Telegram de teste e gateway fake remoto |
| Eva Core legado no A56 (Termux) | compatibilidade do modo legado/avançado, pareamento por código/QR e suporte remoto |
| Gateway fake remoto (OpenAI/OpenGate/HermesGate) | fallback, SSE, modelos `:free`, timeouts, endpoint direto configurado no app (Bearer write-only), 401/403/429/5xx |
| Modo avião / rede instável | funções locais determinísticas, fila/retry de socorro, aviso claro de offline, retomada da fila sem duplicar |
| Medição de leveza | `dumpsys meminfo`/Perfetto/Battery Historian (Android), Instruments/leaks (iOS), tamanho do pacote, inspeção de conteúdo do APK/IPA |
| TalkBack + VoiceOver + Accessibility Scanner/Inspector | acessibilidade |

## 5. Critério de saída do MVP

Todos os `AC` acima — incluindo **AC-18 (app fino, sem IA local, memória/
bateria/offline)** — para **Android** (alvo primário do MVP, com adaptações
explícitas) e preparação/validação equivalente de **iOS** na fase seguinte,
zero P0/P1 abertos em segurança/privacidade, testes unitários ≥ 80% nas regras
de negócio, roteiro de teste manual executado em pelo menos um Android real
(com iOS real validado antes de liberar iOS), conclusão do onboarding
standalone sem Termux/terminal/SSH por usuário comum, e aprovação da família no
piloto assistido.
