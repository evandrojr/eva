# 01 — Visão do produto, personas e rotina da Dona Zete

## 1. Objetivos do produto

### 1.1 Objetivo geral

Entregar uma **Eva** que caiba no bolso da Dona Zete e na rotina da família:
um aplicativo para Android e iOS (entrega **Android primeiro**, iOS em
seguida) que fala, escuta, lembra, localiza, avisa e pede socorro, com a mesma
persona e as mesmas regras do EVA atual.

A Eva também precisa **servir outras pessoas além da mãe do dono**: qualquer
família deve conseguir instalar e usar o app como produto **standalone**, sem
Termux, sem terminal, sem scripts e sem SSH. O Termux fica restrito ao modo
legado/avançado do A56 atual e ao suporte técnico remoto (QA-01 decidida).

### 1.2 Objetivos específicos

1. **Cuidado diário confiável:** lembretes de remédio nos horários da rotina,
   falados e notificados, mesmo sem internet, sem exigir confirmação.
2. **Tranquilidade para a família:** pedido de ajuda/emergência chega ao
   Telegram com contexto (o que ela disse, hora, bateria, aparelho,
   localização e áudio quando houver), com ligações em sequência para os
   contatos de confiança.
3. **Acesso simples para ela:** voz primeiro, botões grandes, português do
   Brasil claro, fala lenta e volume garantido quando possível.
4. **Um só cérebro, remoto e leve:** o app é um **thin client** sem
   OpenCode/Hermes/LLM/modelo local; conversas de voz/texto e transcrição
   remota usam um **endpoint remoto de IA configurável** (Eva Core hospedado ou
   auto-hospedado, gateway OpenAI-compatível, OpenGate/HermesGate), com a
   mesma persona, memória e regras de saúde das demais entradas.
5. **Operação familiar:** familiares configuram contatos, horários e canais no
   modo Cuidador, consultam histórico e recebem resumo diário às 21h30.
6. **Privacidade por padrão:** dados sensíveis ficam no aparelho/backend
   confiável da família; integrações externas são opcionais, explícitas e
   auditáveis.
7. **Instalação e uso simples para qualquer família:** app standalone
   (loja/APK), onboarding guiado, pareamento por QR/código do cuidador,
   permissões explicadas passo a passo, atualização automática e configuração
   remota pelo Modo Cuidador autenticado — **nunca pedir linha de comando**.
8. **Termux como legado/avançado:** o A56 atual com Termux continua funcionando
   e pode ser acessado remotamente para suporte, mas não é requisito de
   instalação, uso, pareamento ou atualização para usuários comuns.
9. **Aparelho leve, sem IA local:** nenhuma instalação de OpenCode, Hermes,
   LLM, modelo local ou runtime de IA no celular; o aparelho só executa o
   núcleo determinístico de cuidado, TTS nativo quando possível e chamadas
   HTTPS ao endpoint remoto de IA configurado no pareamento/Modo Cuidador.

### 1.3 Métricas de sucesso propostas

| Métrica | Meta |
|---|---|
| Lembrete de remédio disparado no horário (com aparelho ligado) | ≥ 99% em 30 dias de teste, tolerância de ±60 s no Android e “na janela do sistema” no iOS |
| Alerta de emergência enviado ao Telegram após gatilho (com internet) | ≤ 15 s no Android; ≤ 20 s no iOS quando o app está ativo; registrar limitação quando suspenso |
| Falsa emergência por ruído/eco do próprio TTS | 0 em bateria de testes de voz; cooldown de 60 s e deduplicação ativos |
| Pedido de ajuda com localização anexada | ≥ 95% quando GPS/rede disponíveis em até 90 s |
| Satisfação da cuidadora/família no piloto | ≥ 4 de 5 em usabilidade e confiança |
| Instalação e primeiro uso por usuário comum (sem ajuda técnica) | concluir em ≤ 5 min, sem terminal/SSH/scripts, usando loja/APK + QR/código |
| Configuração remota pelo cuidador | feita de outro aparelho autenticado em ≤ 60 s, sem VPN/Tailscale/SSH |
| Leveza do app (sem IA local) | memória em uso típica ≤ 150 MB PSS no Android e ≤ 120 MB no iOS; pico ≤ 250 MB; instalação ≤ 40 MB; sem processo/runtime de IA no aparelho |
| Bateria em uso típico (sem serviço contínuo de microfone) | ≤ 3% em 24 h; medição e diagnóstico no Modo Cuidador |
| Incidentes de vazamento de token/dado sensível em log | 0 |

## 2. Personas

### 2.1 Dona Zete — usuária principal

- **Nome:** Maria José (“Dona Zete” ou “Zete”; não usar artigo antes de nomes
  de pessoas: “Júnior ligou”, não “o Júnior ligou”).
- **Idade/contexto:** 87 anos, mora em Salvador (fala baiana), pós-AVC, ouve
  menos do lado esquerdo.
- **Letramento digital:** baixo; não vê texto como canal principal; prefere
  ouvir e tocar em botões grandes. Pode esquecer o celular longe ou descarregado.
- **Necessidades:** ser lembrada dos remédios sem ser cobrada; conseguir pedir
  ajuda/recado falando; ouvir a resposta do filho; saber que a família foi
  avisada; não precisar navegar em menus.
- **Dores:** letras pequenas, termos técnicos, confirmações repetitivas,
  respostas longas, volume baixo, medo de “mexer e estragar”.
- **Rotina de saúde (fonte atual: `scripts/lembretes-mae.sh`):**
  - 06:00 — Meclin (1 comprimido) e colírio Hyabak (1 gota em cada olho).
  - 08:00 — Prednisona (3 comprimidos depois do café), Labirin e Nebilet.
    Prednisona e Labirin somente por **5 dias** a partir da data de início
    configurada (script atual usa `2026-12-21`); antes/depois da janela, falar
    apenas o Nebilet.
  - 12:00 — depois do almoço: AAS Protect e Plavix.
  - 14:00 — Meclin (1 comprimido) e Hyabak (1 gota em cada olho).
  - 20:00 — Labirin (somente nos 5 dias) e Crestor; antes/depois da janela,
    falar apenas o Crestor.
  - 21:00 — Donaren e 22:00 — Meclin/Hyabak existem na planilha original, mas
    **não são lembretes** no EVA atual: nenhum lembrete de remédio dispara a
    partir das 21:00. A rotina deve manter essa regra.
- **Sinais de alerta de saúde:** tontura forte, fala enrolada, fraqueza de um
  lado, dor no peito, queda, sangramento. O EVA nunca muda, soma ou suspende
  dose; orienta falar com Júnior e, se grave, ligar 192.

### 2.2 Júnior / Evandro — filho e operador principal

- Recebe alertas no Telegram, configura o EVA, aprova dispositivos, escolhe
  gateway/modelo, responde recados (texto ou áudio; o EVA lê em voz alta).
- Quer saber logo **o que aconteceu**, **onde ela está** e **se ela atendeu**.
- Precisa conseguir testar o fluxo sem acionar emergência real.

### 2.3 Familiares de confiança (Evandro, Ana Paula, Amanda)

- **Evandro** é o contato principal e primeiro da fila de ligações.
- **Ana Paula** e **Amanda** são contatos seguintes, ligados em sequência se
  ninguém atender.
- Podem receber resumo diário das 21h30 e alertas, conforme configuração.
- Números reais nunca ficam no repositório; são cadastrados no modo Cuidador
  com opção `pending: true` (número a confirmar; não liga).

### 2.4 Cuidador(a) técnico(a) — Evandro ou pessoa autorizada

- Configura dispositivo, permissões, contatos, remédios, **endpoint remoto de
  IA** (tipo, URL, autenticação/token, modelo, teste de conexão), Telegram e
  Alexa; consulta logs; exporta/apaga dados. O endpoint remoto roda fora do
  celular; não há instalador de IA no aparelho.
- Acessa o **Modo Cuidador** protegido por PIN/biometria e, para uso remoto,
  por **conta autenticada do cuidador** (login/OTP, papéis e sessões
  revogáveis), com sincronização segura pelo backend/pareamento.
- Não é o usuário principal da tela inicial; a interface padrão é a da Dona Zete.
- Não precisa saber terminal, SSH, Tailscale, URL de servidor ou editar
  arquivos: no caminho comum, configura tudo pelo app/portal simples.

### 2.5 Persona secundária — aparelho da família (opcional)

- Um celular Android/iOS de familiar pode rodar o app em modo Cuidador para
  receber notificações, responder recados e acompanhar status, sem executar
  os alertas de dispositivo da Dona Zete.
- Esse aparelho entra com a conta do cuidador e sincroniza pelo backend; não
  depende de estar na mesma rede nem de VPN.

### 2.6 Persona secundária — outra família / usuário comum (standalone)

- Família que nunca ouviu falar de Termux, servidor ou linha de comando:
  instala a Eva pela loja (ou APK), abre o app, segue o onboarding guiado em
  português, pareia com QR/código e recebe atualização automática.
- O cuidador pode ser uma pessoa com pouco letramento técnico: configura
  remédios, contatos e permissões tocando em cartões explicados, e pode
  configurar à distância pelo próprio celular autenticado. O endpoint de IA
  padrão vem do pareamento/backend hospedado; trocar para um gateway/OpenGate/
  HermesGate próprio é opção avançada do Modo Cuidador (URL + autenticação).
- O suporte técnico é acionado por botão/“Preciso de ajuda”, não por terminal;
  Tailscale/SSH existem apenas como ferramenta avançada de suporte no host
  legado, nunca como passo exigido do usuário.

## 3. Jornada e cenários principais

### 3.1 Cenário A — Bom dia, remédio das 6h

1. Às 06:00 o app dispara o lembrete local (mesmo sem internet).
2. Mostra notificação de alta prioridade e fala:
   “Zete, bom dia! São 6 horas. Agora é o Meclin, 1 comprimido, e o colírio
   Hyabak, 1 gota em cada olho.”
3. Toca som/vibração; registra `enviado` com data/hora. **Não pergunta se ela
   tomou**, não repete e não exige toque.
4. Se o aparelho estava desligado no horário, aplica política de atraso: no
   máximo um disparo ao religar dentro da janela definida (ver FR-03), sem
   despejar lembretes antigos.

### 3.2 Cenário B — Ela fala “Oi Eva, socorro”

1. O botão “Falar com a Eva” (ou atalho/assistente do sistema no Android; sem
   serviço contínuo de microfone) abre o ouvido; o reconhecimento de fala usa o
   serviço nativo do sistema ou o endpoint remoto de transcrição quando há
   rede, e transcreve (ex.: “Só Corvo!” por erro fonético).
2. O classificador determinístico do app (sem LLM e sem rede) reconhece
   **EMERGÊNCIA**.
3. O app responde em voz calma (TTS nativo, funciona offline):
   “Calma, dona Zete, estou aqui com a senhora. Já avisei seu filho agora
   mesmo. Se for algo grave, ligue para o SAMU, um nove dois.”
4. Em paralelo e sem esperar o GPS: envia ao endpoint remoto/Eva Core → Telegram
   o texto (nível, transcrição, hora, bateria, aparelho) e o áudio dela; se
   estiver sem rede, guarda na fila local, avisa com clareza e tenta SMS/ligação.
   Em seguida busca localização (GPS → rede → último local, até 90 s) e envia
   texto + pin quando houver conexão.
5. Se o Telegram/Matrix falhar, usa SMS e ligações pelo aparelho.
6. Liga em sequência para Evandro, Ana Paula e Amanda até alguém atender ou o
   Júnior responder no Telegram; cada passo é registrado e avisado.
7. Se o Júnior responder no Telegram, o app lê em voz alta: “Recado do Júnior:
   …” e interrompe as ligações.
8. Cooldown de 60 s por nível e deduplicação de 120 s evitam alerta repetido.

### 3.3 Cenário C — Remoto: filho manda `/loc`

1. O Júnior envia `/loc` (ou `/localizacao`) no Telegram do EVA.
2. O Eva Core pede a localização ao aparelho da Dona Zete (via push/comando
   pendente) ou usa a última localização conhecida, respeitando consentimento.
3. O app tenta GPS (30 s) → rede (15 s) → último local (10 s), e devolve
   latitude, longitude, precisão, fonte, horário, link do Google Maps e pin
   nativo no Telegram.
4. Se o aparelho estiver offline ou sem permissão, responde com o último
   local conhecido e o horário, nunca inventa posição.

### 3.4 Cenário D — Recado para o Júnior

1. “Oi Eva, fala com meu filho que eu já almocei.”
2. O app repete: “Vou mandar para o seu filho: que eu já almocei. Posso mandar?”
3. Aguarda até 10 s com ouvido aberto (e aceita “Oi Eva, sim”); só envia com
   “sim”, “pode mandar”, etc.; “não”/“deixa” cancela.
4. Envia apenas pelo Telegram/Matrix, sem ligação e sem SMS em caso de sucesso.

### 3.5 Cenário E — Bateria acabando

1. Bateria < 15% sem carregar: envia alerta ao Telegram uma vez por queda.
2. Bateria < 5%: alerta crítico.
3. Entre 7h e 21h, o app também fala: “Dona Zete, a bateria do celular está
   acabando. Por favor, coloque o celular para carregar.” (cooldown 30 min).
4. Ao carregar ou atingir ≥ 20%, o alerta rearma (histerese).
5. Bateria/estado devem funcionar sem pedir confirmação à Dona Zete.

### 3.6 Cenário F — Celular parado por muitas horas

1. Sem movimento nem interação por 4 h entre 8h e 21h, o app envia ao Telegram
   um aviso de celular parado (uma vez por episódio, cooldown 60 min).
2. A noite não conta; dia novo zera o contador.
3. **Não existe detecção de queda** por acelerômetro neste produto.

### 3.7 Cenário G — Resumo diário das 21h30

1. Às 21:30 o Eva Core (ou o app, se offline) monta o resumo do dia e envia
   ao(s) destinatário(s) configurado(s), com registro no app.
2. Conteúdo mínimo: lembretes de remédio enviados (sem afirmar que tomou),
   pedidos de ajuda/emergência e status, alertas de bateria/celular parado,
   última localização compartilhada (se houver), mensagens/recados relevantes
   e próximos lembretes do dia seguinte.
3. O resumo é um recurso separado do lembrete de remédio; pode ser enviado
   depois das 21h por decisão explícita (ver QA-05).

### 3.8 Cenário H — Conversa livre com o agente remoto

1. “Oi Eva, que horas são?” → STT nativo/remoto → classificador local não
   reconhece ajuda/recado → app envia ao **endpoint remoto de IA configurado**
   (Eva Core hospedado/auto-hospedado → gateway → OpenGate → HermesGate,
   conforme política; ou gateway/OpenGate/HermesGate configurado direto no
   Modo Cuidador) → resposta sanitizada e falada por inteiro com TTS nativo.
2. Sem rede ou endpoint indisponível: o app avisa com clareza “Estou sem
   internet agora. Os remédios e o socorro continuam funcionando.” e não tenta
   rodar IA local; socorro/lembretes continuam locais e determinísticos.
3. Se o endpoint falhar com rede: responde com calma que não conseguiu
   processar e tenta fallback; não deixa o ouvido surdo (uma pergunta por vez;
   socorro é tratado na hora).
4. O histórico fica associado à sessão `voz`/dispositivo e aparece no modo
   Cuidador (respeitando retenção/consentimento).

### 3.9 Cenário I — Instalação standalone e pareamento por QR/código

1. O cuidador instala a Eva na loja/APK, abre o app e escolhe “Sou cuidador”;
   cria/entra na conta, aceita privacidade e configura perfil, rotina,
   contatos e, se quiser, o endpoint remoto de IA (padrão já vem do backend
   hospedado). O backend é provisionado automaticamente — sem servidor,
   terminal, scripts ou SSH; nenhuma IA é instalada no celular.
2. No aparelho da pessoa cuidada, instala a Eva pela loja/APK, escolhe “Vou
   usar a Eva” e escaneia o QR ou digita o código de 6 dígitos exibido pelo
   cuidador.
3. O app explica permissões uma a uma (notificações, microfone, localização,
   telefone/SMS, bateria/atividade, alarmes exatos) com “Permitir”/“Agora
   não”; negar não trava.
4. O app carrega a rotina (ex.: Dona Zete), mostra texto grande e rodada de
   teste (`dry_run`); ao final, “Pronto! Agora é só usar.”
5. O cuidador pode alterar remédios, contatos e canais do próprio aparelho
   autenticado; o aparelho da pessoa cuidada sincroniza com segurança quando
   houver rede. O modo legado/Termux só aparece se o cuidador avançado optar
   por conectar o Core atual no A56/host.

## 4. Persona de voz e regras de conteúdo

- Tratar por **Dona Zete** ou **Zete**; linguagem simples, calorosa, baiana,
  sem termos técnicos.
- **Nunca** usar artigo antes de nome de pessoa: “Júnior ligou”, “Evandro
  atendeu”, “Ana Paula respondeu”.
- Falar devagar (referência atual: Piper `voice_piper_speed = 0.85`; Alexa
  SSML `rate=85%`, `volume=x-loud`), em frases curtas, uma ideia por vez.
- Sem markdown, listas, emojis, links, código ou símbolos; escrever números,
  horários e “192” como se fala (“um nove dois”).
- Resposta falada é a resposta **inteira** do agente, sanitizada para fala,
  sem cortar em 3 frases nem mandar “veja na Web UI”; limite técnico de
  segurança para canais de voz com orçamento curto (ex.: Alexa ~600 caracteres).
- Saúde: nunca mudar, somar ou suspender dose; em dúvida, orientar falar com
  Júnior e, se grave, ligar 192.
- Emergência: resposta calma fixa, sem pedir confirmação:
  - Emergência: “Calma, dona Zete, estou aqui com a senhora. Já avisei seu
    filho agora mesmo. Se for algo grave, ligue para o SAMU, um nove dois.”
  - Ajuda: “Calma, já avisei seu filho. Se for algo grave, ligue para o SAMU,
    um nove dois.”

## 5. Escopo funcional herdado (checklist de preservação)

| Funcionalidade existente | Obrigatória na Eva Mobile? | Observação de plataforma |
|---|---|---|
| Rotina de remédios da mãe sem “já tomei” | Sim | iOS usa notificação local agendada; Android pode usar alarme exato |
| Nada de detecção de queda por acelerômetro | Sim (não fazer) | Movimento só para “celular parado” |
| Lembretes por voz/TTS | Sim | Voz nativa pt-BR local quando disponível; opcional Piper/Supertonic via endpoint remoto (nunca modelo local no celular) |
| Alexa | Sim (integrar ao backend existente) | O app não executa a skill; Echo é aparelho separado |
| Resumo diário 21h30 | Sim (novo) | Pode ser gerado no backend e/ou app |
| `/loc` e localização GPS | Sim | Permissões e segundo plano variam por SO |
| Socorro com ligações em sequência Evandro/Ana Paula/Amanda | Sim | Automático garantido no Android; no iOS requer confirmação do sistema |
| Alerta de bateria baixa e celular parado | Sim | Background limitado no iOS |
| Telegram (alertas, comandos, respostas lidas em voz) | Sim | Bot e token ficam no Eva Core |
| Voz/wake word | Sim, leve | Botão “Falar com a Eva” + assistente/atalho do sistema; **sem** serviço contínuo de microfone nem modelo de wake word embutido; STT nativo ou remoto |
| OpenGate/HermesGate/gateway/endpoint remoto de IA | Sim | Configurados no Eva Core ou no Modo Cuidador como endpoint remoto (URL + autenticação); app nunca embute OpenCode/Hermes/LLM/modelo local |
| App fino sem IA local | Sim (novo, QA-16) | Sem OpenCode/Hermes/LLM/runtime de IA no aparelho; baixo consumo de memória/bateria; funções de cuidado locais e determinísticas |
| Privacidade/segurança/LGPD | Sim | Ver documento 07 |
| Instalação standalone sem Termux/terminal/scripts/SSH | Sim (novo, decidido em QA-01) | Loja/APK, onboarding guiado, QR/código, permissões passo a passo, atualização automática |
| Configuração remota pelo cuidador autenticado | Sim (novo) | Conta + sincronização segura pelo backend/pareamento; Tailscale/SSH só suporte avançado |
| Modo legado/Termux no A56 atual | Sim (compatibilidade) | Mantido como opção legado/avançado e suporte técnico remoto; não exigido do usuário comum |

## 6. Não objetivos (MVP)

- Detecção automática de queda (acelerômetro, giroscópio ou visão).
- Acionar o SAMU/192 automaticamente (continua explícito: quem liga é a pessoa;
  o EVA orienta e mostra o número).
- Substituir a Alexa ou fazer o Echo falar sem comando/lembrete da Amazon.
- Rodar shell/terminal irrestrito no iPhone ou no Android comum.
- Instalar, embutir ou executar OpenCode, Hermes, LLM, modelo/IA local,
  runtime de IA, serviços como `whisper.cpp`/`sherpa-onnx`/`openWakeWord`/
  `Porcupine` ou o Eva Core dentro do celular (decisão do dono, QA-16).
- Garantir conversa livre/STT remoto sem internet: sem rede, o app só mantém
  as funções locais determinísticas e avisa com clareza.
- Exigir Termux, terminal, scripts, SSH, edição de arquivos, URL de servidor
  ou variáveis de ambiente do usuário comum para instalar, parear, usar,
  atualizar ou configurar a Eva pelo cuidador.
- Publicar a Web UI/terminal do EVA na internet aberta.
- Diagnóstico ou prescrição médica; o app apenas lembra e registra.
- Suporte a múltiplos idiomas, tablet/watch/desktop nesta fase.
- Publicação aberta nas lojas sem revisão de privacidade (ver Fase 7).
