# 02 — Requisitos funcionais e não funcionais

> Convenção: `FR-xx` = requisito funcional; `NFR-xx` = requisito não
> funcional. Os critérios de aceite correspondentes estão em
> [08-testes-criterios-aceite.md](08-testes-criterios-aceite.md).

## 1. Requisitos funcionais

### FR-01 — Instalação standalone, pareamento e permissões

1. **Instalação sem Termux/terminal/scripts/SSH:** para usuários comuns, a Eva
   é um app **standalone** instalado pela Google Play/App Store ou por APK
   assinado; em nenhum momento do primeiro uso o app pode pedir para abrir
   terminal, rodar script, instalar Termux, usar SSH ou editar arquivos. O
   modo legado/Termux só é oferecido como opção avançada (ver FR-16/FR-17).
2. O app deve ter primeiro uso **guiado e em pt-BR** (onboarding), com escolha
   entre “Sou cuidador” e “Vou usar a Eva”, aceite de consentimento/LGPD em
   linguagem simples e criação de PIN de 4–6 dígitos (ou biometria do aparelho)
   no Modo Cuidador.
3. O pareamento padrão ocorre por **QR ou código temporário de 6 dígitos gerado
   pelo cuidador** (no app autenticado ou portal simples), ou por código
   exibido pelo Core no modo legado/avançado; o QR já contém o endpoint do Eva
   Core e o descritor do **endpoint remoto de IA** (tipo, URL base, modelo e
   modo de autenticação), sem pedir URL/token ao usuário comum. O app recebe
   `device_id`, `access_token`, `refresh_token` e a configuração de IA e guarda
   segredos em Keychain (iOS) / Keystore (Android).
4. O app deve explicar, em linguagem simples e em cartões **passo a passo**
   antes de pedir, cada permissão: notificações, microfone, localização,
   contatos, telefone/SMS, bateria, movimento/atividade, ignorar otimização de
   bateria (Android), alarmes exatos (Android), acesso à rede e câmera (apenas
   para QR Code, opcional). Cada cartão diz “para que serve”, o que muda se
   negar e tem botões grandes “Permitir” e “Agora não”.
5. Permissões negadas não podem travar o app: cada função degrada com aviso
   claro no Modo Cuidador e registro no diagnóstico.
6. No primeiro uso, após parear, o app deve carregar/configurar perfil, rotina
   de remédios, contatos e consentimentos vindos do cuidador/backend, mostrar
   uma rodada de teste segura (`dry_run`) e terminar com “Pronto! Agora é só
   usar.” — sem menus técnicos.
7. O app deve permitir revogar o dispositivo no Core/backend, sair da conta do
   cuidador e apagar os dados locais no logout/“Sair e apagar”.
8. O app deve receber **atualização automática** pela loja (ou verificador de
   atualização para APK assinado), com migração transacional dos dados locais,
   aviso de versão no Modo Cuidador e compatibilidade verificada com o Core;
   nunca exigir comando manual para atualizar. A atualização não deve baixar
   nem instalar runtime de IA, modelo local, OpenCode ou Hermes no aparelho.
9. O app deve ser **leve (thin client)**: sem OpenCode, Hermes, LLM, modelo
   local ou runtime de IA embutido; instalação, memória e bateria seguem as
   metas do NFR-02. O endpoint de IA é sempre remoto e configurável (FR-11).

### FR-02 — Perfil, persona e rotina

1. O app deve manter o perfil da Dona Zete (nome de tratamento, data de
   nascimento opcional, aparelho, fuso `America/Bahia`/local, lado de audição
   reduzida à esquerda) e a persona definida no documento 06.
2. A memória/persona usada nas conversas deve ser a mesma do canal Alexa
   (`~/.eva/alexa/memory.md`, com fallback para memória padrão), sem duplicar
   regras divergentes.
3. A rotina de remédios inicial deve carregar os horários e textos derivados de
   `scripts/lembretes-mae.sh` (ver documento 01), com janela configurável de 5
   dias para Prednisona/Labirin e mensagens “antes/depois” da janela.
4. O Modo Cuidador deve permitir editar, ativar/desativar e excluir lembretes,
   com confirmação explícita de alteração de dose/horário e registro de quem
   alterou.

### FR-03 — Lembretes de remédios (determinísticos, sem confirmação)

1. Lembrete de remédio é um agendamento `kind = "reminder"` executado **sem
   LLM**; nunca depende de internet para disparar notificação/TTS.
2. Ao chegar a hora, o app deve:
   - publicar notificação de prioridade alta (canal próprio, som e vibração);
   - falar o texto completo via TTS pt-BR (se voz habilitada e aparelho não
     silenciado pelo usuário; registrar quando não falou);
   - tocar o som de aviso mesmo que o TTS falhe (no Android também vibrar);
   - registrar no histórico local e sincronizar com o Core quando houver rede.
3. **Envio único:** disparar uma vez; **não perguntar “já tomei?”**, não pedir
   confirmação, não reenviar automaticamente. O status inicial é `enviado`.
   O endpoint opcional `ack` existe apenas para registro manual esporádico
   (`tomou`), nunca solicitado à usuária.
4. **Corte das 21:00:** nenhum lembrete de remédio pode ser agendado ou
   disparado às 21:00 ou depois, no fuso local. O agendador deve rejeitar
   `schedule` com hora ≥ 21 e ignorar disparos atrasados depois das 21:00.
5. **Janela de datas:** `start_date` + `days`; antes da janela, usar
   `message_before` se existir (senão não disparar antes); dentro da janela,
   `message`; depois, `message_after` se existir (senão parar).
   Prednisona/Labirin: `days = 5`, `message_before/after` apenas com Nebilet
   (8h) e Crestor (20h).
6. **Reexecução segura:** aplicar a rotina de novo não pode duplicar lembretes
   (upsert por `id`, ex.: `mae-06h`, `mae-08h`, ...).
7. **Atraso/reboot:** no Android, reagendar alarmes após reboot/atualização;
   no iOS, agendar notificações locais com antecedência. Um lembrete perdido
   por aparelho desligado pode ser recuperado no máximo uma vez ao religar,
   somente se ainda estiver dentro da janela de tolerância configurada (padrão
   15 min) e antes das 21:00; nunca despejar vários lembretes antigos.
8. **Interruptor global:** `/lembretes-off` e `/lembretes-on` no Telegram (e
   equivalente no Modo Cuidador) ligam/desligam avisos sem apagar a rotina;
   desligado, não dispara nem acumula atrasados.
9. **Voz/TTS:** o lembrete deve ser falado com a mesma voz/persona lenta do
   EVA; a fala inteira deve ser reproduzida (sem cortar em 3 frases).
10. **Sem detecção de queda:** acelerômetro/giroscópio não podem ser usados
    para detectar queda em nenhuma versão do MVP.

### FR-04 — Resumo diário das 21h30

1. O app (e/ou Eva Core) deve gerar um resumo diário às **21:30** no fuso
   local, configuravelmente ativo/desativado, independente do corte das 21:00
   dos lembretes de remédio.
2. Conteúdo mínimo:
   - data e fuso;
   - lembretes de remédio **enviados** (horário, nome, mensagem) — sem
     afirmar adesão/“tomou”;
   - eventos de ajuda/emergência/recado e status final;
   - alertas de bateria baixa/crítica e celular parado;
   - última localização compartilhada (se houver, com fonte/horário);
   - conversas/mensagens relevantes do dia (resumo curto, sem áudio bruto);
   - próximos lembretes do dia seguinte (primeiro horário).
3. Deve ser enviado ao destinatário configurado (padrão: primeiro
   `allowed_users` do Telegram), ficar disponível no Modo Cuidador e ser
   idempotente por dia (não enviar duas vezes o mesmo resumo, salvo pedido
   manual).
4. Se não houver rede às 21:30, o app monta o resumo localmente de forma
   determinística (sem IA) a partir dos logs locais, guarda na fila e envia
   quando voltar (marcar `atrasado` com horário original e de envio); o Core
   completa o resumo com dados que só ele tem quando aplicável, sem duplicar.
5. Deve existir botão “Gerar resumo de teste” no Modo Cuidador.
6. Não falar o resumo em voz alta por padrão (respeitar horário noturno); ver
   QA-04/QA-05.

### FR-05 — Voz, STT remoto/nativo e TTS (sem IA local)

1. **Sem modelo/runtime de voz local:** o app não embute nem baixa modelo de
   IA/LLM, `whisper.cpp`, `sherpa-onnx`, `openWakeWord`, `Porcupine` ou
   equivalente; não mantém serviço contínuo de microfone em primeiro plano.
   A escuta começa pelo botão “Falar com a Eva” (ou atalho/assistente do
   sistema/App Intents quando o usuário escolher), com bipe curto e elevação
   do volume de mídia para 80% se estiver abaixo (via stream de música).
2. **Wake word opcional do sistema:** “Oi Eva” pode ser oferecido via
   assistente/atalho do SO (Android “Hey Google”/rotina, iOS Siri/App Intents)
   que abre o app; não prometer “sempre ouvindo” nem escuta passiva contínua.
   `voice_wake_words` continua aceito no texto transcrito.
3. **STT:** a fala capturada é transcrita pelo reconhecimento nativo do
   sistema quando disponível ou enviada ao endpoint remoto de STT do Eva Core
   (`POST /api/v1/voice/transcribe`) ou ao endpoint remoto de IA configurado
   (FR-11), sempre com consentimento e áudio temporário; **sem transcrição
   local por modelo embutido**. Sem rede e sem STT nativo, mostrar “Não
   consegui ouvir agora” e oferecer os botões de ajuda/recado.
   Se o STT não entender, avisar e pedir para repetir (mesmo comportamento do
   PR #7: retry e aviso “não entendi”).
4. **Fluxo de ajuda tem prioridade:** a fala transcrita passa primeiro pelo
   classificador determinístico do app (offline, sem IA); depois pelo endpoint
   remoto de IA. O agente roda em segundo plano, uma pergunta por vez; um
   “socorro” dito enquanto o endpoint remoto responde é tratado na hora e não
   deixa o ouvido surdo. Socorro por botão não depende de STT nem de rede.
5. **TTS:** resposta falada em pt-BR, lenta e completa, sanitizada para fala
   (sem markdown/links/emojis/código). Deve haver botão “Parar voz” no app e
   comando local + `POST /api/v1/voice/stop`. **Voz nativa do aparelho é o
   padrão e funciona offline** quando a voz pt-BR está instalada; opcional
   Piper/Supertonic podem ser reproduzidos como áudio pelo endpoint remoto
   (não como modelo local no celular). Sem voz nativa instalada, mostrar
   notificação/texto e registrar a limitação.
6. **Volume:** no Android, ao detectar a chamada, subir volume de mídia para
   no mínimo 80% (como `termux-volume music`); registrar quando não for
   possível. No iOS, ajustar `AVSpeechUtterance.volume` e orientar volume do
   aparelho; não tentar alterar volume do sistema.
7. **Eco:** evitar que o próprio TTS dispare comandos; ignorar áudio capturado
   durante reprodução e exigir nova chamada para recado.
8. **Socorro por voz:** incluir tolerância fonética a “socorro”/“me socorre”
   em fala curta (mesma lógica de `classify.go`: “sou curva”, “só corro”),
   “emergência”, “caí”, “estou caída”, entre outras frases da lista.
9. **Baixo consumo:** captura de áudio só durante a interação ativa; nenhum
   modelo de IA em memória; limites de memória/bateria no NFR-02.

### FR-06 — Integração com Alexa (skill existente)

1. A Eva Mobile **não substitui** a skill Alexa; o Eva Core continua expondo
   `POST /api/alexa/chat` e `GET /api/alexa/result` (token Bearer ≥ 24
   caracteres, tempo constante, corpo ≤ 8 KB, texto ≤ 500 caracteres,
   resposta limpa ≤ 600 caracteres, `wait_ms` padrão 6 s/máx 7 s, sessão
   sanitizada).
2. O Modo Cuidador deve exibir status da Alexa (skill configurada, token
   mascarado, memória da persona, último teste) e permitir testar o endpoint
   via Eva Core, sem expor token na tela/log.
3. O app pode registrar lembretes na skill Alexa por comando de voz?
   **Não no MVP**: a skill já tem “configurar lembretes” via API de Reminders
   da Amazon e agenda fixa em `alexa/lambda/config.js`; documentar que os
   lembretes da Alexa são independentes dos lembretes locais do app e não
   devem ser duplicados sem ação do dono.
4. O app deve funcionar sem Alexa instalada; a integração é opcional.
5. O listener dedicado (`EVA_ALEXA_ADDR`) e o relay/Tailscale Funnel continuam
   no servidor; o app não abre porta de entrada nem expõe a Web UI.

### FR-07 — Localização GPS e comandos `/loc` / `/localizacao`

1. O app deve implementar o comando de Telegram `/localizacao` e `/loc`
   (apenas usuários em `allowed_users`) disparando a localização do aparelho
   da Dona Zete e respondendo com:
   latitude, longitude, precisão, fonte, horário e link
   `https://www.google.com/maps?q=LAT,LON`, além do pin nativo do Telegram.
2. Ordem de tentativas igual à atual: GPS `once` (timeout 30 s) → rede
   (15 s) → último local conhecido (`passive/last`, 10 s, sinalizado “pode
   estar desatualizado”). Sem fix: mensagem de erro clara, sem inventar
   coordenadas.
3. No app, o botão “Mandar minha localização” (Modo Dona Zete) e o botão
   “Pedir localização” (Modo Cuidador) usam o mesmo contrato e registram no
   histórico.
4. Permissão: pedir “durante o uso” primeiro; “sempre” apenas se o cuidador
   ativar localização em alertas com app em segundo plano, com explicação.
   Localização só é coletada sob demanda, em alerta/ajuda/emergência, em
   `/loc` ou no resumo se houver opt-in; nunca em background contínuo por
   padrão.
5. Se o aparelho estiver offline no `/loc`, o Eva Core deve responder com a
   última localização conhecida (fonte+horário) e registrar que está
   desatualizada; quando o aparelho reconectar, a nova posição (ou o pedido
   pendente local) pode ser enviado pela fila/retry idempotente, com aviso
   claro no app de que o envio está pendente.
6. Alertas de AJUDA/EMERGÊNCIA enviam localização em paralelo ao texto, com
   espera máxima de 90 s; se falhar, mensagem avisando para ligar para ela.
7. iOS/Android devem respeitar precisão reduzida/negar permissão; nunca pedir
   permissão em segundo plano sem ação explícita do cuidador.

### FR-08 — Pedido de ajuda e socorro

#### FR-08.1 Classificação determinística

1. Níveis: `RECADO`, `AJUDA`, `EMERGÊNCIA`, e `NONE` (segue para agente).
   Emergência vence recado e ajuda; recado explícito vence ajuda.
2. Frases e tolerância fonética devem ser portadas de `internal/help/classify.go`
   (incluindo `emergencia`, `me socorre`, `estou caida`, `chama o samu`,
   “sou curva”/“só corro” em fala curta, `me ajuda a/com ...` não alerta).
3. A entrada pode ser voz, texto no chat do app ou botão visual. O LLM nunca
   participa da decisão de emergência/ajuda.
4. Recado exige confirmação antes de enviar (“Vou mandar… Posso mandar?”);
   AJUDA e EMERGÊNCIA **não pedem confirmação**.

#### FR-08.2 Resposta e alerta

1. Emergência: enviar alerta e falar resposta calma fixa (documento 01).
   Ajuda: alerta e resposta calma; aguardar resposta do Júnior por 5 min
   (`ajuda_escalate_sec = 300`) antes de escalar para chamadas.
2. Alerta ao Telegram (texto puro) com título, nível, transcrição, hora no
   fuso local, bateria (percentual/estado), aparelho e instrução para
   responder texto/áudio. Enviar áudio dela como voz OGG/Opus (ou WAV se não
   houver encoder).
3. Matrix é opcional, como no EVA atual; se configurado, envia texto/áudio e
   aceita resposta; senão Telegram + telefone/SMS.
4. Cooldown de 60 s por nível e deduplicação por texto (`dedupe_sec = 120`)
   para o mesmo pedido; segundo pedido vira `duplicado` e ela ouve a mesma
   resposta calma.
5. Status no log: `iniciado`, `enviado`, `aguardando_resposta`, `respondido`,
   `chamada_atendida`, `fallback_celular`, `falhou`, `duplicado`, `cancelado`.
   IDs únicos mesmo no mesmo milissegundo.
6. Sem internet: o app guarda o incidente na **fila local com retry/backoff**
   (persistente entre reinícios), avisa com clareza a usuária e o Modo
   Cuidador que o aviso remoto está pendente, tenta SMS com a
   transcrição/bateria/aparelho para `recipient_phone` (quando o sistema/
   plataforma permitir) e aciona ligações em AJUDA e EMERGÊNCIA. RECADO só
   tenta SMS. Ao reconectar, drena a fila com `Idempotency-Key`; incidente
   antigo não é reenviado como novo sem marcação `atrasado`/hora original.
7. O 192/SAMU **não é acionado automaticamente** em nenhuma hipótese; apenas
   orientado na fala e exibido em botão opcional “Ligar 192” (confirmação do
   sistema).
8. Nenhuma etapa de classificação, resposta calma ou registro de ajuda usa
   IA local; o endpoint remoto de IA não participa da decisão de ajuda/
   emergência (ver FR-08.1 e FR-11).

#### FR-08.3 Ligações em sequência

1. Ordem padrão configurável: **Evandro → Ana Paula → Amanda**; contatos com
   `pending: true` ou telefone inválido são pulados e isso é registrado.
   Fallback: se `emergency_contacts` estiver vazio, usar `recipient_phone`.
2. Emergência liga imediatamente; Ajuda liga após 5 min sem resposta do Júnior.
   Interromper a sequência assim que o Júnior responder no Telegram/Matrix ou
   quando algum contato atender.
3. Cada tentativa é registrada e avisada no Telegram com o número mascarado
   (`…4766`) e resultado (“não atendeu”, “atendeu 00:13”, “em curso”).
4. Android: usar discagem automática com `CALL_PHONE` (se permitido) e
   detectar duração/atendimento pelo estado da chamada/registro de chamadas
   quando autorizado; sem essa permissão, usar temporizador máximo (padrão
   3 min) e passar ao próximo; nunca discar enquanto a anterior não terminar.
5. iOS: o sistema exige confirmação para discar via `tel:`. O app deve abrir a
   tela de chamada em sequência com orientação falada/visual e permitir avanço
   manual (“Próximo contato”) e botão “Ligar 192”; não prometer discagem
   automática silenciosa. Registrar claramente no status do aparelho que a
   sequência é assistida.
6. Toque/vibração/cancelar: o cuidador pode encerrar a sequência pelo app
   (autenticado) ou pelo Telegram.

#### FR-08.4 Resposta do Júnior

1. Enquanto houver pedido aberto (< 30 min), texto ou áudio enviado pelo
   Júnior ao bot do Telegram/Matrix deve ser lido em voz alta precedido de
   bipe e “Recado do Júnior: …”, e cancelar escalonamento/ligações.
2. Áudio do Júnior deve ser baixado e transcrito (se transcrição disponível);
   se falhar, avisar que não entendeu.
3. Comandos (`/fale`, `/volume`, etc.) e mensagens de outros usuários não
   contam como resposta.

### FR-09 — Alertas de bateria baixa e celular parado

1. Bateria:
   - `< 15%` e sem carregar: alertar uma vez por queda (`low`);
   - `< 5%` e sem carregar: alertar crítico uma vez (`critical`);
   - rearmar ao carregar ou atingir `≥ 20%` (histerese);
   - cooldown mínimo de 60 min entre avisos do mesmo tipo;
   - entre 7h e 21h, falar pedido para carregar (texto configurável, cooldown
     30 min), salvo `speak_off`; configurável em `device_alert.json`.
2. Celular parado:
   - sem movimento nem interação por 4 h (configurável) entre 8h e 21h;
   - noite não conta; dia novo zera; uma notificação por episódio; cooldown
     60 min; alertar somente no Telegram/Core;
   - usar detecção de atividade/último uso quando disponível; acelerômetro
     bruto apenas se necessário no Android; **nunca** para detectar queda.
3. Alertas não pedem nada à Dona Zete nem bloqueiam o uso do aparelho.
4. Devem chegar ao Telegram do responsável (padrão primeiro `allowed_users`) e
   ao log do Modo Cuidador com horário, percentual/duração e motivo.
5. Funcionar em segundo plano conforme limitações da plataforma (ver doc 03);
   no iOS, se o sistema suspender o app, usar notificação local/agendamento
   best-effort e registrar a limitação; não simular medições que não ocorreram.

### FR-10 — Integração com Telegram

1. O token do bot e `allowed_users` ficam **somente no Eva Core** (hospedado
   ou legado; nunca no app). O app recebe status mascarado e comandos de
   configuração via API autenticada.
2. O bot continua com long polling, cliente IPv4 tolerante a reset, texto puro
   (sanitizado, sem HTML/Markdown), divisão em 4096 caracteres, retry e
   `allowed_users` obrigatório (lista vazia = ninguém autorizado).
3. Comandos suportados no MVP: `/start`, `/new`, `/status`, `/workspace`,
   `/goal`, `/fale` (e `/fala`), `/volume [0-100|+|-]`, `/lembretes-off`,
   `/lembretes-on`, `/localizacao`, `/loc`, além de texto livre para o agente.
   Comandos desconhecidos retornam ajuda; `/fale` tolera NBSP/caracteres
   invisíveis (PR #13/#… já existente).
4. Respostas do Júnior a pedidos abertos são interceptadas e lidas em voz alta
   pelo aparelho da Dona Zete (via evento/push do Core), com bipe.
5. O app pode enviar imagem/áudio? Áudio do pedido de ajuda é enviado pelo
   Core; o app pode enviar arquivo de voz gravado quando permitido. Texto puro
   sempre.
6. Token nunca aparece em log, erro, tela ou resposta de API; exibir só prefixo
   e últimos 4 caracteres quando necessário.

### FR-11 — Endpoint remoto de IA configurável (thin client, sem IA local)

1. **Nada de IA no aparelho:** o app não instala, embute, baixa nem executa
   OpenCode, Hermes, LLM, modelo local, `ollama`/`llama.cpp`, runtime de IA ou
   o Eva Core Go (nem via FFI/biblioteca). Conversa livre, transcrição remota e
   qualquer resposta de agente vêm sempre de um **endpoint remoto de IA**.
2. O app deve suportar dois modos de endpoint, configuráveis no Modo Cuidador
   e/ou entregues pelo pareamento:
   - **`eva_core` (padrão):** o app chama `POST /api/v1/chat`,
     `/api/v1/chat/result` e, se habilitado, `/api/v1/voice/transcribe` no Eva
     Core remoto (hospedado ou auto-hospedado). O Core aplica persona/memória,
     sanitização de fala, política de dados e roteia internamente para
     gateway/OpenGate/HermesGate.
   - **`openai_compatible` (avançado/explícito):** o app chama diretamente um
     endpoint remoto OpenAI-compatível configurado pelo cuidador — gateway
     (ex.: AI-gatiator), OpenGate (`/v1/models`, `/v1/chat/completions`,
     `X-Session-Id`, sem `X-Auto-Approve` por padrão) ou HermesGate
     (`auto-free`/`:free`, SSE em bloco único, `/healthz`). A URL base, modelo,
     cabeçalhos e token/Bearer são configurados no Modo Cuidador (token
     write-only, mascarado, guardado no Keychain/Keystore; nunca no QR, log,
     resposta de API ou repositório).
3. **Configuração e pareamento:** no caminho comum, o QR/código de pareamento
   entrega o descritor do endpoint de IA (tipo, URL base, modelo, modo de
   autenticação) junto do `device_id`/tokens; o usuário não digita URL/token.
   O cuidador autenticado pode ver, testar (`POST /api/v1/ai/test` ou
   `GET /v1/models`/`/healthz`) e alterar o endpoint (URL, tipo, modelo, token
   write-only, fallback) no Modo Cuidador local ou remoto, com auditoria e
   registro em `settings/ai`.
4. O Eva Core continua suportando os modos já existentes **no servidor**
   (nunca no celular):
   - `gateway` OpenAI-compatível (ex.: AI-gatiator);
   - `gateway_mode = "direct"` com derivação de URL por modelo;
   - **OpenGate** (`/v1/models`, `/v1/chat/completions`, Bearer token,
     `X-Session-Id`, `X-Auto-Approve` apenas em sessão confiável do aparelho
     da família, fallback de modelos e timeouts configurados);
   - **HermesGate** (`/v1/models` filtrando `:free`, `auto-free`, `/healthz`,
     Bearer token; SSE em bloco único quando `stream: true`).
5. **Cadeia de fallback** padrão configurável no Core: gateway principal →
   OpenGate → HermesGate (ou ordem definida pelo dono), com circuit breaker/
   cooldown e registro de qual rota respondeu. Quando o endpoint é direto
   (`openai_compatible`), o app pode ter URL/rota alternativa configurada pelo
   cuidador, mas não faz fallback para IA local.
6. **Dados sensíveis:** transcrição de saúde/localização não podem ir para
   `:free`/terceiros sem consentimento explícito (`allow_sensitive=false` por
   padrão para HermesGate/`:free`). No modo direto, o app aplica a mesma
   política: aviso no Modo Cuidador, bloqueio de envio de dados sensíveis a
   endpoint marcado como `:free`/`allow_sensitive=false` e registro de qual
   endpoint respondeu.
7. **Contrato/timeout:** requisições autenticadas por HTTPS com TLS validado
   (HTTP sem TLS só em Tailnet/rede privada com aviso explícito no Modo
   Cuidador), timeout curto para voz (~7–10 s) e configurável para texto
   (padrão 20 s), corpo ≤ 64 KB, `Idempotency-Key` em retries de chat/eventos;
   stream/sse tratado como resposta única quando o gateway só entrega bloco
   final. Respostas são sanitizadas antes do TTS.
8. Para canais de voz com orçamento curto (Alexa ~8 s, voz ~10 s), usar
   configurações `alexa_gateway/alexa_model/alexa_api_key` ou perfil rápido no
   Core, como já ocorre no EVA atual.
9. **Falhas e offline:** endpoint indisponível/sem rede → resposta calma “não
   consegui responder agora”, banner claro de offline, **sem** acionar IA
   local; ajuda/socorro/lembretes/alertas locais continuam funcionando; chat
   pode ser retentado manualmente e eventos de cuidado entram na fila
   idempotente. Logar erro sem vazar chaves/token.
10. O app nunca contém chaves de provedor de LLM embutidas; quando configurado
    para endpoint direto, o token/Bearer é segredo de dispositivo no cofre do
    SO, com escopo mínimo e revogável no Modo Cuidador/“Sair e apagar”.

### FR-12 — Offline, atendimento local, sincronização e idempotência

1. Sem internet, o app deve continuar **local e deterministicamente**:
   lembretes/alarmes de remédio, TTS nativo quando disponível, classificação
   de ajuda, resposta calma, notificações, registro de adesão, localização (se
   GPS disponível), alerta de bateria/celular parado e tentativa de SMS/ligação;
   enfileirar envios ao endpoint remoto/Core com retry/backoff.
2. **Sem rede, a conversa livre/IA remota não funciona** (não existe fallback
   de IA local): exibir aviso claro “Estou sem internet agora. Os remédios e o
   socorro continuam funcionando. Para conversar com a Eva, tente quando a
   internet voltar.”; botões de ajuda/lembrete/localização continuam ativos.
3. Em **socorro/ajuda offline**, a usuária ouve a resposta calma local, vê o
   aviso de que o aviso está sendo tentado/ficará pendente, o app tenta SMS e
   ligações e mantém o incidente na fila com estado visível no Modo Cuidador
   (`pendente_offline`, tentativas, próximo retry); ao voltar a rede, envia em
   ordem com `Idempotency-Key` e marca `atrasado` quando aplicável.
4. Cada ação de efeito externo (pedido de ajuda, envio de localização,
   resumo diário, sync de lembrete, evento de aparelho) tem `id` idempotente
   gerado no cliente ou no Core; reenvio não duplica alerta no Telegram/Matrix.
5. Sincronização de lembretes/config: `GET` versionado com `ETag`/`updated_at`;
   conflitos resolvidos pelo servidor (last-write-wins por campo, com log) e
   nunca apagando histórico de disparos sem confirmação. Funciona igualmente
   com o **Eva Core hospedado** (padrão standalone, configurado pelo cuidador
   autenticado) ou com o Core legado no A56/host; o app não precisa de SSH,
   Tailscale ou script para sincronizar.
6. Ao reconectar, drenar fila em ordem cronológica com limite de tamanho e
   marcar itens antigos como `atrasado` (não reenviar alerta de emergência
   antigo como se fosse novo; ver regra no documento 05). A fila deve funcionar
   entre reinícios do aparelho e não crescer sem limite.

### FR-13 — Modo Cuidador e administração

1. Área protegida por PIN/biometria, com tempo de inatividade e bloqueio
   automático; para uso remoto, protegida por **conta autenticada do cuidador**
   (FR-17).
2. Telas/recursos: perfil e rotina de remédios; contatos de emergência/ordem;
   Telegram (status/teste); Alexa (status/teste); **endpoint remoto de IA**
   (tipo Eva Core/gateway/OpenGate/HermesGate, URL, modelo, token write-only
   mascarado, status, teste de conexão, aviso de `:free`/dados sensíveis,
   cadeia de fallback quando via Core); localização (última conhecida,
   histórico); logs de lembretes/ajuda/alertas; resumo diário; consentimentos;
   exportar/apagar dados; diagnóstico (permissões, bateria, memória, rede,
   fila offline, versão do app/Core, endpoint de IA ativo, limitações de
   background, **ausência de IA local**); **dispositivos e cuidadores**;
   **atualizações**; **suporte**. Não existe tela de instalar/baixar modelo ou
   runtime de IA no aparelho.
3. Alterações sensíveis (trocar contatos, apagar logs, desligar alertas,
   convidar/remover cuidador) exigem confirmação e geram auditoria.
4. O modo Cuidador pode assumir a tela para testes seguros (ex.: simular
   alerta sem acionar contatos reais, usando `dry_run`).
5. A interface padrão não mostra jargão técnico nem configurações avançadas;
   Termux/SSH/Tailscale só aparecem em “Avançado/Legado” com aviso explícito,
   nunca no onboarding comum.

### FR-14 — Privacidade, consentimento e direitos LGPD

1. Registrar consentimento versionado da titular (Dona Zete) e dos contatos
   de emergência, com data/hora, canal e versão do texto; permitir revogação
   (desligando recursos correspondentes).
2. Oferecer exportação dos dados pessoais em JSON legível e exclusão local +
   no Core, com prazo e confirmação.
3. Tela “Privacidade” no Modo Cuidador com resumo do que é coletado, para onde
   vai (Telegram, Matrix, Alexa, **endpoint remoto de IA/gateway/modelo**),
   retenção e como desligar.
4. Nenhum envio de localização, áudio ou transcrição para serviços de terceiros
   sem indicação e consentimento; logs sem tokens/áudio bruto; o áudio de
   transcrição remota é temporário e apagado após uso; ver documento 07.

### FR-15 — Acessibilidade e idioma (pt-BR)

1. Suportar TalkBack (Android) e VoiceOver (iOS) com rótulos em português,
   ordem lógica de foco e ações acessíveis.
2. Texto mínimo 20 sp (corpo) e botões mínimos 56×56 dp (preferência 64 dp),
   contraste AA (4.5:1), sem depender só de cor, suporte a fonte grande do
   sistema sem quebrar layout.
3. Interface principal em português do Brasil, linguagem simples, sem
   estrangeirismos; áudio/TTS lentos e repetíveis; botão “Ouvir de novo”.
4. Não exigir leitura para ações críticas: ícones + texto grande + fala.
5. Respeitar configurações de acessibilidade: redução de movimento, leitor de
   tela, alto contraste quando disponível; testar com fonte 200%.

### FR-16 — Distribuição, atualização automática e suporte remoto

1. **Canais de instalação:** Google Play (teste interno/fechado ou produção)
   e App Store/TestFlight para iOS; APK assinado direto como alternativa
   privada, sem exigir Termux ou terminal. Instalação e primeiro uso devem
   caber em ≤ 5 min para usuário comum, com textos em pt-BR.
2. **Atualização automática:** lojas atualizam o app automaticamente; build
   APK sideload oferece verificação de versão e atualização assinada (mesma
   chave/origem, sem código dinâmico), com aviso e opção “Atualizar agora”
   apenas quando necessário. Migrações locais são transacionais e nunca
   apagam lembretes/contatos/consentimentos.
3. **Sem etapa de servidor para o usuário comum:** o backend/endpoint de IA é
   provisionado automaticamente pelo onboarding/conta do cuidador; o app
   descobre o endpoint pelo pareamento e não pede URL, token, variável de
   ambiente, Docker, script ou linha de comando. O cuidador avançado pode
   configurar outro endpoint remoto (gateway/OpenGate/HermesGate) no Modo
   Cuidador; o app nunca instala servidor/IA no aparelho.
4. **Suporte pelo app:** tela “Preciso de ajuda” no Modo Cuidador com
   diagnóstico exportável (sem PII/segredos), código de suporte e opção de
   **sessão de suporte remoto** temporária (expira em 30 min, revogável,
   auditada, exige consentimento do cuidador). Tailscale/SSH continuam apenas
   como opção avançada de suporte técnico no host legado/Termux e na A56 atual,
   não como requisito de funcionamento do app.
5. **Modo legado/Termux:** o app deve continuar compatível com o Eva Core Go
   atual no A56 (API Mobile v1 sobre HTTPS/Tailnet), selecionável em
   “Avançado → Conectar ao meu Eva legado”; quem usa o app standalone nunca
   precisa habilitar isso.

### FR-17 — Conta do cuidador, pareamento e configuração remota

1. O cuidador pode criar/entrar em uma **conta autenticada** (e-mail/telefone
   com OTP ou senha forte + verificação; biometria opcional no aparelho),
   assumir o papel de proprietário/cuidador e criar mais de um perfil de
   pessoa cuidada (ex.: Dona Zete e outras pessoas), com isolamento de dados.
2. **Pareamento:** o cuidador autenticado gera QR + código de 6 dígitos (uso
   único, expira em 10 min, bloqueio após 5 tentativas) na tela “Adicionar
   aparelho” do app/portal. O aparelho da pessoa cuidada escaneia o QR ou
   digita o código em onboarding guiado; recebe `device_id`, tokens e a
   configuração inicial.
3. **Configuração remota:** o cuidador pode alterar perfil, remédios, contatos,
   canais, alertas, permissões e **endpoint remoto de IA** (tipo, URL, modelo,
   token write-only, teste de conexão), ver status/histórico e responder
   recados no próprio aparelho autenticado ou portal web simples, com
   sincronização segura (TLS, tokens com escopo, `version`/`ETag`, auditoria)
   via backend. A pessoa cuidada não precisa estar na mesma rede; não é
   necessário Tailscale nem SSH.
4. **Papéis e consentimento:** proprietário pode convidar até 3 cuidadores
   (MVP; QA-10), remover acesso, revogar dispositivos e encerrar sessões;
   todo acesso remoto a dados sensíveis respeita consentimento e LGPD, e
   ações administrativas exigem reautenticação/step-up.
5. **Acesso avançado de suporte:** Tailscale/SSH só podem ser usados por
   técnico autorizado em host legado/Termux ou assistência avançada, mediante
   sessão de suporte explícita e revogável; o app comum não expõe terminal,
   nunca executa comandos recebidos do backend e não depende dessa via.

## 2. Requisitos não funcionais

### NFR-01 — Confiabilidade e disponibilidade

- Lembretes locais devem disparar mesmo com app em segundo plano, tela
  apagada e após reinício (dentro do possível em cada SO).
- Falha de rede/endpoint remoto de IA/LLM/Telegram não pode impedir
  classificação de ajuda, TTS nativo, registro local e tentativa de SMS/ligação.
- Persistência local com escrita atômica; corrupção de JSON/DB não pode
  apagar configuração silenciosamente (backup/rotação).
- Recuperação após crash/reboot: restaurar alarmes/notificações e retomar
  AJUDA pendente dentro de 30 min (como `resume` do EVA atual).

### NFR-02 — Desempenho, leveza e baixo consumo (thin client)

- **Sem IA/runtime local:** nenhum binário/modelo de OpenCode, Hermes, LLM,
  `whisper.cpp`, `sherpa-onnx`, `openWakeWord`/`Porcupine` ou runtime de IA no
  pacote do app; nenhum download de modelo em runtime; nenhum processo de IA em
  segundo plano.
- **Memória:** uso típico em primeiro plano ≤ 150 MB PSS no Android e ≤ 120 MB
  no iOS; pico sob interação ≤ 250 MB; memória em background ≤ 40 MB; vazamento
  zero em teste de 24 h com lembretes/alertas.
- **Tamanho:** instalação inicial ≤ 40 MB (Android AAB/APK e iOS); sem ativos
  de modelo no APK/IPA.
- **Bateria:** uso típico ≤ 3% em 24 h sem chamadas de voz; microfone apenas
  durante interação ativa (sem serviço contínuo de escuta); alarmes exatos e
  broadcasts mínimos; medir e exibir no diagnóstico.
- Inicialização a frio do app: ≤ 2,5 s em aparelho intermediário (Android A56
  como referência e iPhone suportado).
- Botão “Falar com a Eva” → início de escuta: ≤ 1,5 s no Android; wake word do
  sistema/atalho quando disponível.
- Detecção de emergência → alerta local/registro: ≤ 1 s; envio ao endpoint
  remoto com rede: ≤ 15 s (Android) / ≤ 20 s (iOS ativo).
- TTS nativo inicia em ≤ 1,5 s após a resposta/local; reprodução completa sem
  cortes.
- Lembrete local: disparo dentro de ±60 s no Android (com alarme exato) e na
  janela permitida pelo iOS; operações locais de UI ≤ 200 ms.
- Chat remoto: esperar/tratar timeout configurado (padrão 20 s; voz 7–10 s)
  sem bloquear a UI nem o tratamento de socorro; requisição em voo cancelável
  ao sair da tela/trocar de pergunta.

### NFR-03 — Segurança

- TLS obrigatório em trânsito para app ↔ Eva Core e app ↔ endpoint remoto de
  IA; certificado validado (sem `InsecureSkipVerify` em produção). No modo
  standalone padrão, app ↔ backend hospedado usa HTTPS público com certificado
  válido e pareamento por QR/código (sem digitar endpoint); Tailnet/VPN
  continua suportada no modo legado/avançado. HTTP/IP privado sem TLS para
  endpoint de IA direto só com aviso explícito no Modo Cuidador e nunca na
  internet pública.
- Endpoint remoto de IA direto (gateway/OpenGate/HermesGate) exige
  configuração autenticada do cuidador, Bearer/token write-only no cofre do
  aparelho, URL validada (sem `file://`/redirecionamento arbitrário), nunca
  embutido no QR ou no repositório; o app não envia `X-Auto-Approve` por
  padrão e bloqueia dados sensíveis para `:free`/`allow_sensitive=false`.
- Conta do cuidador com sessões revogáveis, opção de MFA/OTP, step-up para
  ações administrativas e isolamento por família/perfil; Tailscale/SSH nunca
  são requisito de autenticação nem de configuração remota.
- Segredos em Keychain/Keystore; nunca em SharedPreferences/UserDefaults,
  logs, analytics, arquivos de backup ou repositório.
- Tokens com escopo mínimo, expiração/rotação, revogação por dispositivo;
  comparação em tempo constante no servidor.
- Criptografia em repouso para dados sensíveis (SQLCipher/Drift com chave no
  Keychain/Keystore; arquivos de áudio temporários apagados após envio).
- Sanitização de entrada, limites de corpo/tamanho, rate limit, proteção contra
  replay via idempotency key e timestamp.
- Sem execução dinâmica de comandos arbitrários no app; links/redirects
  restritos; WebView não usado para telas críticas.

### NFR-04 — Privacidade e LGPD

- Minimização: coletar só o necessário; localização sob demanda; áudio bruto
  descartado após transcrição/envio, salvo opt-in explícito.
- Consentimento e transparência; registro de base legal; política de
  privacidade acessível no app e antes do pareamento.
- Retenção configurável; exportação e exclusão; contatos de emergência
  informados sobre o tratamento; dados de saúde tratados como sensíveis
  (art. 11 da LGPD), com base legal documentada (consentimento e/ou tutela da
  saúde quando aplicável).
- Provedores de LLM/endpoint remoto/telegram/Alexa/Matrix listados como
  operadores/terceiros conforme configuração; dados sensíveis bloqueados em
  provedores `:free` por padrão; transcrição remota temporária, com retenção
  curta, e nenhum modelo/áudio local persistente no aparelho.

### NFR-05 — Acessibilidade

- Conformidade com WCAG 2.2 AA aplicável a mobile, Android Accessibility
  guidelines e Apple Accessibility/WWDC best practices; testes com TalkBack e
  VoiceOver; nenhum texto essencial abaixo de 20 sp; contraste ≥ 4.5:1;
  alvos ≥ 56 dp; suporte a fonte 200% e orientação retrato (paisagem opcional).

### NFR-06 — Compatibilidade

- **Android primeiro** (10+/API 29+, MVP operacional e piloto) e **iOS depois**
  (16+, ajustável; QA) com camada fina em Swift. Funcionar em Android com
  Termux instalado ou não; **não exigir Termux**, terminal, scripts ou SSH no
  caminho do usuário comum; não depender de root. O modo legado/Termux no A56
  (Core Go atual) continua compatível pela API Mobile v1.
- Respeitar permissões e restrições de cada versão do SO (alarmes exatos
  Android 12+, restrições de foreground service Android 14+, notificações
  runtime Android 13+).
- TTS pt-BR nativo disponível (offline) ou fallback via áudio remoto do
  endpoint; sem voz, mostrar notificação e texto. Não baixar/embutir modelo de
  STT/LLM no aparelho; STT usa sistema nativo ou endpoint remoto.

### NFR-07 — Observabilidade e manutenção

- Logs estruturados com `request_id`, `device_id`, evento e resultado, sem
  PII/token/transcrição completa em produção (ou pseudonimizada/criptografada
  com acesso restrito e retenção curta).
- Diagnóstico no Modo Cuidador: versão, permissões, conectividade com Core,
  endpoint remoto de IA ativo (tipo/URL/modelo/status/teste), fila offline,
  último lembrete/ajuda, uso de memória/bateria, confirmação de ausência de IA
  local.
- Código modular, interfaces para plataforma e transporte, cobertura de testes
  mínima 80% nas regras de negócio (classificador, agendador, alertas,
  resumo), testes de contrato do JSON.

### NFR-08 — Conformidade com lojas e atualização

- Instalação padrão por Google Play/App Store (ou APK assinado privado); o
  produto deve passar pela revisão de loja sem exigir Termux, terminal, script
  ou SSH e sem executar código dinâmico.
- Google Play: declarar uso de SMS/CALL_LOG/localização em segundo plano/
  microfone/alarmes exatos/foreground service; evitar permissões restritas
  quando houver alternativa (ex.: abrir discador em vez de `CALL_PHONE` em
  distribuição pública, se a política exigir); fornecer atualização automática
  pela loja e, para APK sideload, verificador de atualização assinado.
- Apple App Store: justificar background modes, privacidade (Privacy Manifest/
  nutrition labels), sem chamadas automáticas, sem coleta invisível, texto de
  emergência claro, exclusão de conta/dados no app quando houver login (5.1.1(v)).
- Manter a capacidade de distribuição privada (APK/TestFlight) para uso
  familiar antes de qualquer publicação pública, sempre sem pedir linha de
  comando ao usuário.

### NFR-09 — Simplicidade de instalação e uso

- Usuário comum completa instalação, onboarding, pareamento e teste em ≤ 5 min
  sem ajuda técnica e sem terminal/SSH/scripts/URL/token.
- Nenhuma tela do fluxo comum (fora de “Avançado/Legado”) pode exibir termos
  como “Termux”, “SSH”, “linha de comando”, “token”, “variável de ambiente” ou
  “servidor”; textos em pt-BR simples com ação principal única.
- Atualização automática funciona sem intervenção manual na loja; sideload APK
  oferece atualização assistida em ≤ 2 toques.
- Falha de backend/serviço hospedado/endpoint de IA nunca impede lembrete,
  socorro, TTS nativo e registro offline; o app mostra estado simples e tenta
  reconectar sozinho, deixando claro que a conversa/IA remota depende de rede
  e que não há IA local no aparelho.
