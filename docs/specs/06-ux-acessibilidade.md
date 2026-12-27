# 06 — UX acessível e textos falados (pt-BR)

## 1. Princípios de experiência

1. **Uma coisa por vez:** cada tela tem uma ação principal grande e clara.
2. **Voz primeiro, toque como reforço:** tudo que é crítico é falado e também
   mostrado em texto grande; nunca depender só de leitura ou só de audição.
3. **Sem jargão:** palavras do dia a dia em português do Brasil; nada de
   “sincronizar”, “token”, “gateway”, “permissão de background” na tela da
   Dona Zete (isso fica no Modo Cuidador, com explicações simples).
4. **Sem cobrança:** lembrete de remédio não pergunta “já tomou?”, não pede
   confirmação e não insiste. Emergência não pede confirmação (só aceita
   cancelamento explícito quando aplicável).
5. **Calma e acolhimento:** emergência/ajuda tem resposta calma fixa e
   orienta 192 quando grave; nunca promete o que não pode cumprir no iOS.
6. **Consistência com o EVA atual:** voz lenta (0.85), persona baiana, sem
   artigo antes de nomes, respostas completas sanitizadas.
7. **Privacidade visível:** o cuidador vê de forma simples o que é coletado e
   pode desligar; a Dona Zete não é bombardeada com avisos técnicos.
8. **Instalar e usar sem Termux:** o fluxo comum nunca pede terminal, scripts,
   SSH, URL de servidor, token ou edição de arquivos; tudo acontece por loja/
   APK, onboarding guiado, QR/código e atualização automática (QA-01).
9. **Cuidador também simples:** configurar e acompanhar remotamente é entrar
   na conta do cuidador ou parear por QR/código — sem VPN, Tailscale ou SSH;
   essas opções só existem em “Avançado/Legado” para suporte técnico.

## 2. Dois modos de uso

### 2.1 Modo Dona Zete (padrão)

- Tela inicial com fundo claro de alto contraste, letras grandes, 4 áreas:
  1. **Falar com a Eva** (botão gigante com microfone e rótulo “Falar com a
     Eva”; no Android também pode dizer “Oi Eva”).
  2. **Preciso de ajuda** (cartão amarelo/laranja, botão grande; abre opções
     “Me ajuda” e “Socorro”).
  3. **Lembretes de hoje** (lista simples com horário e próximo remédio; sem
     checkbox “já tomei”).
  4. **Mandar minha localização** (botão com ícone de pin; envia sob demanda).
- Rodapé discreto: “Recado do Júnior” (último recado recebido, com botão
  “Ouvir de novo”) e “Parar voz” quando a Eva estiver falando.
- Não mostrar configurações, logs, tokens ou termos técnicos.
- Acesso ao Modo Cuidador: botão “Configurações” no canto superior, que pede
  PIN/biometria.

### 2.2 Modo Cuidador (protegido)

- PIN de 4–6 dígitos ou biometria; bloqueio após 2 min de inatividade.
- Abas com rótulos claros e ícones:
  - **Início/Diagnóstico:** status do aparelho, permissões, bateria, Core
    conectado, gateway ativo, Alexa/Telegram configurados, última sync,
    botões de teste seguro.
  - **Remédios:** lista de lembretes, editar horário/texto/janela, ligar/desligar
    todos (`/lembretes-off/on`), aplicar rotina da mãe, ver histórico (sem
    “já tomei” obrigatório), botão “Testar lembrete (sem falar?/só notificação)”
    e “Testar com voz”.
  - **Contatos:** Evandro, Ana Paula, Amanda (ordem, telefone, `pending`,
    recebe resumo), adicionar/remover com confirmação e teste `dry_run`.
  - **Canais:** Telegram (status, usuário do bot, testar conexão, token
    mascarado), Alexa (status, memória configurada, testar), Matrix opcional.
  - **Inteligência:** gateway/modelo, OpenGate/HermesGate (URL, status, testar
    conexão), cadeia de fallback, aviso de privacidade de modelos `:free`.
  - **Localização:** última localização conhecida (fonte, precisão, horário,
    mapa), histórico, pedir agora, permissões.
  - **Alertas do aparelho:** bateria e celular parado (limiares, horários,
    cooldown, fala ligada/desligada, último evento).
  - **Resumo diário:** ligar/desligar, horário 21:30, destinatários, canais,
    gerar teste.
  - **Privacidade:** consentimentos, exportar dados, apagar dados, política de
    privacidade, retenção.
  - **Aparelhos e cuidadores:** adicionar aparelho (gera QR/código), revogar
    dispositivo, convidar/remover cuidadores (até 3 no MVP), sessões ativas.
  - **Atualizações:** versão do app/Core, verificar atualização (APK sideload),
    “Atualizar agora”, histórico de migração.
  - **Suporte:** “Preciso de ajuda”, exportar diagnóstico sem PII, código de
    suporte, iniciar/encerrar sessão de suporte temporária.
  - **Avançado (oculto por padrão):** conectar a um Eva Core local/legado
    (A56/Termux) via QR/endpoint; Tailscale/SSH apenas como orientação de
    suporte avançado, nunca requisito.
  - **Sobre:** versão do app/Core, licenças, suporte, privacidade.

### 2.3 Modo Cuidador remoto (aparelho do cuidador / portal)

- No próprio aparelho, o cuidador escolhe “Sou cuidador” no onboarding e
  entra na conta (OTP/e-mail/telefone ou senha); depois pode gerenciar uma ou
  mais pessoas cuidadas e aparelhos pareados.
- A interface remota usa os mesmos cartões grandes e linguagem simples do
  Modo Cuidador, porém sem controles de dispositivo da pessoa cuidada
  (bateria/telefone/SMS/wake word) e com indicador claro de “aparelho online/
  última sincronização”.
- Para parear o aparelho da pessoa cuidada: tocar em “Adicionar aparelho”,
  mostrar QR grande e código de 6 dígitos; o outro aparelho lê o QR ou digita
  o código. O cuidador nunca digita IP, URL, token ou comando.
- Alertas e recados chegam como notificações no aparelho do cuidador e podem
  ser respondidos dali (texto/áudio), sendo lidos em voz alta no aparelho da
  pessoa cuidada.
- Funciona por HTTPS comum; Tailscale/SSH não aparecem no fluxo normal.

## 3. Fluxos críticos passo a passo

### 3.1 Primeiro uso — instalação standalone, cuidador e aparelho cuidado

**Instalação (sem terminal):** baixar da Google Play/App Store ou abrir o APK
assinado; ícone “Eva” na tela inicial; abrir o app. Nenhuma etapa pede
Termux, terminal, script, SSH, URL, token ou linha de comando. Atualizações
são automáticas pela loja; em APK sideload aparece apenas aviso “Nova versão
disponível — Atualizar agora” (≤ 2 toques).

**Fluxo A — o cuidador prepara no próprio aparelho:**

1. Boas-vindas: “Vamos preparar a Eva.” Escolher **“Sou cuidador”**.
2. Criar/entrar na conta do cuidador (e-mail/telefone com código de verificação
   ou senha) e aceitar política de privacidade/termo em linguagem simples;
   opcionalmente ativar biometria.
3. Criar PIN de 4–6 dígitos do Modo Cuidador (ou biometria) e o perfil da
   pessoa cuidada (nome/tratamento, cidade, lado de audição).
4. Configurar rotina de remédios (ou usar rotina pronta), contatos na ordem
   Evandro → Ana Paula → Amanda (podem ficar `pending`) e canais opcionais
   (Telegram/Alexa). O backend é provisionado automaticamente, sem etapa de
   servidor para o usuário.
5. Tocar em **“Adicionar aparelho”**: o app mostra QR grande + código de 6
   dígitos (10 min, uso único). Escanear no aparelho da pessoa cuidada **ou**
   digitar o código lá.

**Fluxo B — no aparelho da pessoa cuidada (instalação simples):**

1. Abrir a Eva; escolher **“Vou usar a Eva”** (ou “Escanear QR do cuidador”).
2. Escanear o QR do cuidador ou digitar o código de 6 dígitos. O app mostra
   “Conectado! Encontrei o perfil da Dona Zete” e carrega configuração; nunca
   pede URL/token.
3. Revisar permissões **uma a uma**, com cartões explicando **para que serve**,
   o que muda se negar e botão “Permitir” / “Agora não”:
   - Notificações (lembretes e alertas) — obrigatório para lembrar.
   - Microfone (falar com a Eva) — opcional.
   - Localização (pedir /loc e alertas) — recomendado.
   - Telefone (ligar para contatos na emergência) — recomendado.
   - SMS (aviso sem internet) — opcional (Android).
   - Contatos (nomes/números dos contatos) — opcional.
   - Bateria/atividade (alertas de aparelho) — recomendado.
   - Alarmes exatos/ignorar otimização de bateria — Android, recomendado.
4. Confirmar rotina de remédios carregada (mostrar 5 horários: 06h, 08h,
   12h, 14h, 20h; explicar que 21h/22h não tocam por regra do EVA).
5. Confirmar contatos na ordem Evandro → Ana Paula → Amanda (números mascarados
   ou completos apenas nesta tela autenticada; `pending` visível).
6. Teste seguro: disparar notificação/voz de teste local e `POST /help/test`
   em modo simulado (sem ligar para contatos reais).
7. Tela final: “Pronto! Entregue o celular para a Dona Zete” + botão “Abrir
   modo Dona Zete”. Em ≤ 5 min, sem ajuda técnica.

**Fluxo C — configuração remota depois:**

- O cuidador abre a Eva no próprio aparelho, entra na conta e altera remédios,
  contatos, canais ou alertas; a mudança sincroniza em segundos no aparelho da
  pessoa cuidada (indicador “Sincronizado”/“Vai sincronizar quando tiver
  internet”).
- Se precisar de ajuda técnica, toca em “Preciso de ajuda → Exportar
  diagnóstico” ou autoriza uma sessão de suporte temporária (30 min,
  revogável). Tailscale/SSH só aparecem em “Avançado/Legado”, nunca no fluxo
  comum.

**Modo legado (oculto):** apenas para o A56 atual com Termux/Core Go: em
“Modo Cuidador → Avançado → Conectar ao meu Eva legado”, escanear o QR
gerado pelo Core legado ou digitar o código exibido nele. O restante do app
continua igual; nenhum usuário comum passa por aqui.

### 3.2 Lembrete de remédio (Dona Zete)

- Notificação de alta prioridade no canal “Remédios”:
  - título: `Lembrete`;
  - texto: mensagem completa (ex.: “Zete, são 8 horas...”);
  - ações: “Ouvir de novo” (repete TTS), “Parar voz”;
  - **sem** checkbox “já tomei”, **sem** botão “sim/não”, **sem** reenvio.
- No Android: tela/voz conforme configuração; vibrar e tocar som; TTS em
  sequência, volume de mídia ≥ 80% se possível.
- No iOS: notificação local agendada com som; se o app estiver em primeiro
  plano ou despertado, TTS; ação “Ouvir lembrete” fala o texto; nunca fingir
  que falou quando o sistema não permitiu.
- Ao tocar na notificação, abrir a tela “Lembretes de hoje” com o texto em
  letras grandes e botão “Ouvir de novo”.

### 3.3 Socorro/ajuda por voz

1. “Oi Eva” → bipe curto; tela escurece/fica em modo escuta com indicador
   grande “Estou ouvindo…”.
2. Fala reconhecida → se emergência/ajuda, mostrar cartão grande vermelho/
   laranja com o nível e a transcrição (para o cuidador/registro) e falar a
   resposta calma.
3. Emergência envia imediatamente; Ajuda envia e aguarda 5 min por resposta
   do Júnior.
4. Mostrar discretamente “Avisando sua família…” e, quando o Júnior responder,
   tocar bipe e falar “Recado do Júnior: …”.
5. Botões grandes para o cuidador/usuária: “Cancelar pedido” (confirmação
   simples) e “Ligar 192” (abre discador do sistema, sempre com confirmação
   do SO).

### 3.4 Socorro/ajuda por botão

- Botão **Preciso de ajuda**: abre cartão com dois botões grandes:
  - **ME AJUDA** (laranja): envia AJUDA sem confirmação; fala resposta calma.
  - **SOCORRO** (vermelho): envia EMERGÊNCIA sem confirmação; fala resposta
    calma; inicia ligações em sequência (Android) ou tela assistida (iOS).
- Ações não dependem de leitura: ícone + texto grande + fala ao tocar.
- Para reduzir toque acidental, o botão SOCORRO pode exigir pressão contínua
  de 1 s com feedback visual/sonoro, mas **não** um diálogo de confirmação;
  decisão final de interação fica registrada como ajuste de UX (QA).

### 3.5 Recado

1. “Oi Eva, fala com meu filho que eu já almocei.”
2. App repete em voz e mostra: “Vou mandar para o seu filho: que eu já almocei.
   Posso mandar?” com dois botões grandes **Pode mandar** (verde) e **Não**
   (neutro).
3. O ouvido fica aberto por até 10 s (3 seguimentos) esperando “sim”/“pode
   mandar”/“não”; botões também funcionam.
4. Envia só após confirmação; responde “Pronto, avisei seu filho.” ou “Tudo
   bem, não mandei.”

### 3.6 Localização

- Botão “Mandar minha localização”: mostra “Procurando o seu lugar…” com
  progresso, depois “Pronto, mandei sua localização para o seu filho.” e o
  endereço/mapa em texto grande (link opcional).
- Se falhar: “Não consegui ver onde a senhora está agora. Ligue para o seu
  filho.” (sem culpar a usuária; oferecer tentar de novo).
- `/loc` remoto: quem manda é o Júnior; a Dona Zete pode ouvir um bipe/aviso
  discreto “Seu filho pediu sua localização.” (configurável).

### 3.7 Resumo diário

- No app (Modo Cuidador) e no Telegram: cartão “Resumo do dia — 25/12” com
  seções legíveis (remédios enviados, pedidos de ajuda, aparelho, localização,
  próximos lembretes). No app da Dona Zete, não exibir resumo por padrão
  (evitar confusão); apenas se o cuidador ativar.

## 4. Textos e tom (pt-BR)

### 4.1 Regras de escrita

- Tratar por **Dona Zete** ou **Zete**; nunca “a Zete”/“o Júnior”.
- Frases curtas (ideal ≤ 15 palavras na fala), voz ativa, verbo no presente.
- Números, horas e valores escritos como se fala em textos de fala:
  “seis horas”, “um nove dois”, “três comprimidos”.
- Sem emojis em textos falados; em Telegram, emojis discretos são aceitos nos
  alertas já existentes, mas evitar nos textos para a usuária.
- Call to action sempre explícito: “Toque no botão vermelho para pedir
  socorro.” Evitar “clique”, “OK”, “Cancelar” ambíguo.
- Erros nunca culpam a usuária: “Não consegui ouvir. Pode falar de novo?”,
  “Não consegui avisar agora. Vou tentar de novo.”

### 4.2 Textos fixos principais

| Situação | Texto falado |
|---|---|
| Emergência | “Calma, dona Zete, estou aqui com a senhora. Já avisei seu filho agora mesmo. Se for algo grave, ligue para o SAMU, um nove dois.” |
| Ajuda | “Calma, já avisei seu filho. Se for algo grave, ligue para o SAMU, um nove dois.” |
| Recado (confirmação) | “Vou mandar para o seu filho: {texto}. Posso mandar?” |
| Recado enviado | “Pronto, avisei seu filho.” |
| Recado cancelado | “Tudo bem, não mandei.” |
| Recado do Júnior | “Recado do Júnior: {texto}” |
| Bateria acabando | “Dona Zete, a bateria do celular está acabando. Por favor, coloque o celular para carregar.” |
| STT não entendeu | “Desculpe, não entendi. Pode falar de novo?” |
| Gateway indisponível | “Desculpe, não consegui responder agora. Pode tentar de novo daqui a pouco.” |
| Sem canal de alerta | “Não consegui avisar seu filho. Ligue para ele.” |
| Localização falhou | “Não consegui ver onde a senhora está agora. Ligue para o seu filho.” |

Variações de alertas Telegram e mensagens de remédio devem seguir os textos
existentes em `scripts/lembretes-mae.sh`, `internal/server/help.go` e
`internal/server/devicealert.go`.

## 5. Acessibilidade (requisitos práticos)

### 5.1 Visual

- Fonte base configurável: **20 sp** mínimo no corpo; títulos 28–32 sp;
  botões críticos 24–28 sp. Suportar `textScaleFactor` do sistema até 200%
  sem cortar texto (usar quebra/scroll, não truncar ações).
- Contraste mínimo 4.5:1 (texto normal) e 3:1 (texto grande/ícones);
  paleta de alto contraste disponível; não usar verde/vermelho como único
  indicador (sempre ícone + rótulo + posição).
- Alvos de toque ≥ 56×56 dp (recomendado 64 dp) com espaçamento ≥ 12 dp;
  botão de pânico não fica colado no botão de configurações.
- Layout retrato, uma coluna; evitar rolagem horizontal; evitar animações
  excessivas; respeitar “Reduzir movimento”.

### 5.2 Leitor de tela

- TalkBack/VoiceOver: toda imagem/ícone tem `semanticsLabel`; botões anunciam
  ação (“Falar com a Eva, botão”); notificações anunciam o texto completo;
  agrupamentos lógicos; foco inicial no título; ordem de leitura = visual.
- Anunciar mudanças de estado importantes (ex.: “Avisando sua família”,
  “Localização enviada”) via `liveRegion`/`announce`.
- Nunca usar gesto sem alternativa de botão; botões físicos/assistentes
  opcionais.

### 5.3 Audição e fala

- Persona com audição reduzida à esquerda: orientar no onboarding a colocar o
  aparelho do lado direito/mais perto; oferecer áudio mono e volume alto.
- TTS lento por padrão (`rate` baixo equivalente a 0.85), com botão “Ouvir de
  novo” e “Parar voz”; texto sempre disponível na tela.
- Em emergência, TTS não deve competir com chamada telefônica: pausar/abaixar
  fala durante ligação; priorizar áudio da ligação (no Android, modo de áudio
  apropriado).
- Evitar depender só de bipe/som: mostrar também texto e vibração.

### 5.4 Cognitiva

- Vocabulário simples, uma pergunta por vez, sem menus profundos no Modo
  Dona Zete (máximo 2 toques para ajuda/socorro/recado).
- Lembretes não usam termos de adesão (“você ainda não tomou”); apenas
  informam o que fazer agora.
- Botões de cancelamento claros: “Não, obrigado” em vez de “Cancelar” sozinho
  quando o contexto for recado.

### 5.5 Checklist de aceite de acessibilidade

- [ ] TalkBack percorre a tela inicial em ordem lógica e anuncia todos os botões.
- [ ] VoiceOver idem no iPhone; Dynamic Type 200% sem truncar.
- [ ] Todos os botões críticos ≥ 56 dp e contraste ≥ 4.5:1.
- [ ] Fluxo “Pedir ajuda” realizado só com leitor de tela em ≤ 2 gestos.
- [ ] Vídeo/áudio de teste com usuária idosa (piloto) aprovado pela família.
- [ ] Textos revisados por falante pt-BR/Salvador, sem artigo antes de nomes.
- [ ] Onboarding com QR/código e permissões passo a passo concluído em ≤ 5 min
      por usuário comum, sem terminal/SSH/scripts/URL/token.
- [ ] Modo Cuidador remoto autenticado funciona de outro aparelho por HTTPS
      comum, sem VPN/Tailscale/SSH.

## 6. Design tokens sugeridos

| Token | Valor |
|---|---|
| Cor primária | Azul calmo `#0B5FFF` (alto contraste com branco) |
| Cor de ajuda | Laranja `#B45309` / fundo `#FEF3C7` |
| Cor de socorro | Vermelho `#B91C1C` / fundo `#FEE2E2` |
| Cor de sucesso | Verde escuro `#166534` |
| Fundo | `#FFFFFF` / superfície `#F8FAFC` |
| Texto | `#0F172A` (contraste > 15:1 no branco) |
| Raio | 16 dp (cartões), 24 dp (botões grandes) |
| Espaçamento | 8/16/24/32 dp |
| Fonte | Roboto (Android) / San Francisco (iOS) ou fonte system; suportar escala 200% |
| Tamanho corpo | 20–22 sp; título 28 sp; botão crítico 26 sp |
| Duração de animação | ≤ 200 ms; respeitar reduce motion |

## 7. Mensagens de erro e estados vazios

- **Sem permissão:** “Para {função}, a senhora precisa permitir {permissão}.
  Peça ajuda ao seu filho.” (no modo Dona Zete) / explicação técnica no modo
  Cuidador com botão “Abrir configurações”.
- **Sem internet:** “Estou sem internet agora. Os remédios e o socorro
  continuam funcionando.” (não assustar).
- **Sincronização/servidor offline:** “Estou sem conexão com a Eva agora. Os
  remédios e o socorro continuam funcionando.” O estado fica visível no
  diagnóstico do cuidador; no modo comum não usar termos como “Core”,
  “gateway” ou “variável de ambiente”.
- **Gateway offline:** “Não consegui pensar nisso agora, tente daqui a
  pouco.” Nunca chamar ajuda/socorro de “erro de gateway”.
- **Atualização disponível (APK sideload):** “Nova versão da Eva disponível.
  Toque em Atualizar agora para continuar tudo funcionando.” A atualização
  mantém lembretes, contatos e consentimentos.
- **Suporte:** “Peça ajuda tocando em Preciso de ajuda no Modo Cuidador. Você
  pode exportar o diagnóstico ou autorizar uma sessão de suporte temporária.”
- **Lista vazia (cuidador):** texto explicativo + botão de ação (ex.: “Aplicar
  rotina de remédios da Dona Zete”).
- **Confirmação de ação sensível (cuidador):** explicar consequência em uma
  frase (“Se desligar os lembretes, a Dona Zete não ouvirá os avisos de
  remédio. Desligar?”).

## 8. Adaptações por plataforma na UX

Ordem de entrega: **Android primeiro** (MVP operacional e piloto com a família
no Android/A56), **iOS em seguida** com as limitações explicitadas. A
experiência visual e os textos são compartilhados via Compose Multiplatform;
as diferenças de sistema abaixo ficam na camada fina de plataforma.

| Situação | Android | iOS |
|---|---|---|
| Abrir escuta | Botão grande “Falar com a Eva” + wake word “Oi Eva” (serviço em primeiro plano com notificação persistente) | Botão grande + atalho Siri/App Intents + Live Activity/Widget opcional; explicar que escuta contínua não é possível |
| Notificação de remédio | Canal “Remédios” com prioridade alta, som/vibração, ações “Ouvir de novo”/“Parar voz” | Notificação local agendada com som, ações interativas; sem botão de confirmação de tomada |
| Emergência | Ligações automáticas em sequência; SMS fallback automático se permitido | Tela de chamada do sistema com confirmação; sequência assistida com botões grandes e fala; SMS abre compositor |
| Permissões | Guiar para configurações do sistema com botões diretos (alarmes exatos, otimização de bateria) | Guiar para Ajustes; solicitar “Sempre” em localização só com explicação |
| Volume | Subir stream de música para 80% ao chamar | Ajustar volume relativo da fala + orientar volume do aparelho |
| Diagnóstico | Mostrar serviço em primeiro plano, permissões e otimização de bateria | Mostrar background refresh, permissões, limitações do iOS explicitamente |
