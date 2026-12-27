# 07 — Segurança, consentimento, LGPD e políticas de loja

## 1. Escopo e princípios

Este documento cobre a Eva Mobile (Flutter Android/iOS) e a API Mobile v1 do
Eva Core, incluindo dados de saúde, localização, áudio, contatos e
credenciais. Regras obrigatórias:

1. **Privacidade por padrão:** nada de coleta contínua em background; localização
   sob demanda/alerta; áudio bruto temporário; nenhum envio a terceiros sem
   configuração e transparência.
2. **Minimização:** coletar somente o necessário para lembrete, ajuda,
   localização, alertas de aparelho e conversa; não coletar contatos/agenda
   completos, IMEI, advertising ID, localização em background contínua nem
   análise comportamental.
3. **Segurança em profundidade:** TLS, tokens com escopo e expiração, cofre do
   sistema, criptografia em repouso, logs sem segredos/PII, rate limit,
   idempotência e auditoria.
4. **Titular no centro:** consentimento compreensível, possibilidade de
   revogar, exportar e apagar; a Dona Zete é informada em linguagem simples.
5. **Sem segredos no cliente:** chaves de LLM, tokens de bot Telegram/Alexa e
   senhas de Matrix ficam no Eva Core; o app recebe apenas token de dispositivo
   e dados necessários para operar offline.

## 2. Classificação dos dados

| Categoria | Exemplos | Sensibilidade | Onde fica | Finalidade/Base legal (proposta) |
|---|---|---|---|---|
| Dados de saúde/rotina | nome de remédio, dose, horário, transcrição de sintomas/pedido de ajuda | **Sensível** (LGPD art. 11) | app (SQLite cifrado) + Core + Telegram/Matrix configurado | cuidado/consentimento da titular e/ou tutela da saúde; consentimento explícito registrado |
| Localização | latitude/longitude/precisão/fonte/horário | Sensível/pessoal | app + Core; enviada a Telegram/Matrix no `/loc`/alerta | consentimento específico; execução de pedido de ajuda |
| Áudio de voz | gravação do pedido de ajuda/recado | Sensível | temporário no app; enviado ao Core/Telegram quando alerta | consentimento; segurança da titular; apagado após uso/retenção curta |
| Contatos de emergência | nome, telefone, ordem, `pending` | Pessoal de terceiros | Core + cache do app (cifrado) | legítimo interesse/consentimento do contato; proteção vital |
| Credenciais | tokens de dispositivo, token Telegram/Alexa, chaves LLM/OpenGate/HermesGate | **Crítico** | cofre do SO (app) e Core (arquivo 0600/env) | segurança/execução |
| Conversas | mensagens texto/voz com o agente | Pessoal (pode conter saúde) | app + Core + provedor LLM escolhido | prestação do serviço; consentimento/transparência |
| Alertas do aparelho | bateria, inatividade, movimentação | Pessoal | app + Core | cuidado; consentimento |
| Metadados técnicos | versão, modelo, logs, latência, erros | Pessoal mínimo | app/Core | segurança/observabilidade; retenção curta |
| Auditoria/consentimento | quem alterou o quê, aceite/revogação | Pessoal | Core | conformidade legal; retenção 5 anos |

**Nunca coletar:** advertising ID, IMEI/identificador de hardware permanente,
lista de contatos completa, localização contínua sem finalidade, gravação de
microfone 24 h, clipboard, histórico de navegação, biometria em si (usar apenas
API segura do SO), senhas de terceiros.

## 3. Arquitetura de segurança

### 3.1 Transporte

- TLS 1.2+ obrigatório entre app ↔ Eva Core e Core ↔ gateways/Telegram/Matrix;
  validar certificado e hostname; `InsecureSkipVerify` proibido em produção
  (apenas dev com flag explícita e aviso visível).
- Rede privada (Tailscale/WireGuard) ou HTTPS público com certificado válido e
  reverse proxy; Web UI/terminal/arquivos nunca expostos.
- Pinning de certificado opcional no app (avaliar risco de rotação; não
  obrigatório no MVP se certificado público/Tailnet).
- Headers de segurança no Core: HSTS (quando HTTPS público), `Cache-Control:
  no-store` em respostas autenticadas, `X-Content-Type-Options`, limite de
  corpo, CORS restrito (app não depende de CORS; Web UI local).

### 3.2 Autenticação e autorização

- Pareamento por código de uso único/curto (10 min, 5 tentativas) ou token
  estático de ambiente `EVA_MOBILE_TOKEN` em instalação doméstica; guardar
  apenas hash do código/token no Core.
- Tokens de dispositivo: aleatórios ≥ 256 bits (ou JWT assinado com segredo
  do Core), `expires_in` curto (ex.: 1 h), refresh token rotativo revogável,
  escopo mínimo (`mobile:read`, `mobile:write`, `mobile:help`,
  `mobile:location`, `mobile:admin`), `X-Device-Id` vinculado ao token.
- Revogação por dispositivo no Core invalida refresh/access tokens e comanda
  limpeza segura no app quando ele conectar.
- Comparação de tokens em tempo constante; rate limit por IP + dispositivo;
  log com `request_id`, sem token; scrub de token em mensagens de erro
  (Telegram `bot<token>`, Bearer etc.).
- Endpoints administrativos (`/api/v1/admin/*`, gateway config, privacy
  delete) exigem escopo `mobile:admin` e, idealmente, confirmação por PIN
  reautenticado no app (step-up).

### 3.3 Armazenamento no app

- Segredos/tokens: Keychain (iOS, `kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly`)
  e Android Keystore (EncryptedSharedPreferences ou equivalente com chave
  não exportável). Nunca em `SharedPreferences`/`UserDefaults`/Hive sem cifra.
- Banco SQLite cifrado com chave aleatória 256 bits guardada no cofre; se o
  cofre for perdido, banco fica ilegível (sem fallback inseguro).
- Arquivos temporários de áudio no diretório privado do app, apagados após
  envio/transcrição e em até 24 h; sem backup automático.
- Desabilitar backup automático de dados sensíveis (Android `allowBackup=false`
  ou regras de exclusão; iOS excluir do iCloud backup).
- Capturas de tela/visão de tarefas recentes: ocultar conteúdo sensível na
  troca de app (`FLAG_SECURE` em Android para Modo Cuidador/config; blur/ocultar
  em iOS quando possível).
- Logout/“Sair e apagar”: apaga tokens, banco local, arquivos temporários e
  chaves do cofre; notifica o Core para revogar dispositivo.

### 3.4 Armazenamento no Eva Core

- Arquivos `~/.eva/*.json` com permissão `0600` quando contêm segredos/dados
  sensíveis (`telegram.json`, `matrix.json`, `help.json`, `help_log.json`,
  `config.json`, `device_alert.json`); diretório `~/.eva` `0700`.
- Se o Core usar banco relacional, credenciais em variável de ambiente/arquivo
  `0600`, backups cifrados.
- Logs: rotação, sem tokens/chaves, transcrição apenas quando indispensável e
  com retenção curta/pseudonimização; nunca logar corpo completo de chat/áudio
  em produção.
- Escrita atômica (temp + rename) para JSONs; validação de schema; permissões
  conferidas no start (alertar se frouxas).
- Separação de segredos por finalidade: token Telegram não serve para Alexa;
  token OpenGate/HermesGate não vai para o app.

### 3.5 Segurança de aplicação

- Validar e limitar toda entrada (JSON ≤ 64 KB, texto ≤ limites por campo,
  `session_id` filtrado, telefone normalizado, coordenadas válidas, `level`
  em enum). Escapar conteúdo em respostas de texto puro/Telegram (sem HTML).
- Proteção contra SSRF no Core: URLs de gateway/OpenGate/HermesGate vêm de
  configuração administrativa, não de requisição do app; não permitir que o
  app escolha URL arbitrária para o Core acessar.
- Sem execução de comandos shell a partir de campos do app/Web; agente só
  executa ferramentas conforme permissões configuradas no Core (no aparelho
  da família, restringir ferramentas no canal mobile/voz quando possível).
- Atualizações: verificar assinatura/origem dos pacotes; distribuir APK/IPA
  por canais confiáveis; não usar atualização dinâmica de código (proibido em
  iOS e perigoso em Android).
- Dependências: travar versões, auditar libs (Flutter/Dart/npm/Gradle/CocoaPods),
  SBOM opcional, remover plugins não usados.
- Jailbreak/root: detectar e avisar no diagnóstico (não bloquear
  necessariamente); não confiar em armazenamento local em aparelho
  comprometido.

## 4. Modelo de ameaças (resumo)

| Ameaça | Mitigação |
|---|---|
| Celular perdido/roubado | bloqueio de tela do SO, banco/tokens cifrados, PIN no Modo Cuidador, `FLAG_SECURE`, revogação remota do dispositivo, retenção mínima |
| Acesso não autorizado ao Core via internet | não expor diretamente; Tailnet/HTTPS, token forte, rate limit, escopo, bloqueio de rotas internas |
| Token do bot Telegram/Alexa vazado | segredos só no Core, máscara em UI/logs, rotação documentada, escopo de bot privado, revogação |
| Mensagem falsa de socorro (spoof) | classificação local/autenticada, token de dispositivo, `Idempotency-Key`, log/auditoria; alerta só via Core autenticado; contatos veem aparelho/hora |
| Sobrecarga/abuso de LLM | rate limit, orçamento de tokens, circuit breaker, autenticação; não expor gateway direto |
| Vazamento de dados de saúde para LLM `:free` | `allow_sensitive=false` por padrão no HermesGate; aviso e opt-in explícito; preferir gateway local/OpenGate |
| Escuta indevida/microfone | indicador de serviço em primeiro plano, botão para desligar, retenção mínima, sem upload contínuo de áudio |
| Localização usada para vigilância | coleta sob demanda/alerta, indicador do SO, histórico curto, botão “parar compartilhamento”/revogar consentimento |
| Injeção de prompt/texto no agente | canais voz/ajuda não executam ferramentas de shell; prompt de sistema com regras; sanitização de saída para fala/Telegram |
| Replay/duplicidade de alerta | `Idempotency-Key` + dedupe por `event_id`/janela de tempo + cooldown |
| Dependência/plugin malicioso | revisão de plugins, permissões mínimas, builds reprodutíveis e revisão de PRs |

## 5. LGPD — bases legais, consentimento e direitos

> Este documento é uma proposta técnica; o texto jurídico final deve ser
> revisado pelo encarregado/advogado da família (QA-09).

### 5.1 Papéis

- **Controlador:** o dono/família responsável pela Eva (Evandro e/ou pessoa
  jurídica definida na QA-09).
- **Operadores/terceiros:** provedores de LLM escolhidos (AI-gatiator local,
  OpenGate local, HermesGate/`hermes` e provedores por trás dos modelos
  `:free`), Telegram, Matrix, Amazon Alexa e serviços de push (FCM/APNs).
- **Titulares:** Dona Zete (usuária principal), cuidadores e contatos de
  emergência.

### 5.2 Bases legais propostas

| Tratamento | Base legal (proposta) | Observação |
|---|---|---|
| Lembretes de remédio e rotina | consentimento da titular + tutela da saúde (art. 11, II, “f”) quando aplicável | registrar consentimento versionado, explicar em linguagem simples |
| Pedido de ajuda/emergência e ligações | tutela da saúde/proteção da vida (art. 11) + consentimento | contatos de emergência devem ser informados |
| Localização em `/loc`/alerta | consentimento específico | não coletar em background contínuo |
| Localização em background (se ativada) | consentimento específico e destacado | opt-in separado no Modo Cuidador |
| Áudio de pedido de ajuda | consentimento/tutela da saúde | apagar após uso/retenção |
| Conversas com agente/LLM | consentimento/execução do serviço | indicar provedores e transferência internacional |
| Alertas de aparelho | consentimento | desligável; não é dispositivo médico |
| Auditoria/consentimento | cumprimento de obrigação legal/segurança | retenção 5 anos após revogação |

### 5.3 Consentimento

- Deve ser **livre, informado, inequívoco e específico por finalidade**; texto
  em linguagem simples (versão resumida na tela + completa em link/arquivo),
  com explicação do que é coletado, por quê, para quem vai, por quanto tempo e
  como revogar.
- Registrar por finalidade (`lembretes`, `ajuda`, `localizacao_alerta`,
  `localizacao_background`, `resumo_diario`, `telegram`, `alexa`, `llm`,
  `alertas_aparelho`) com `ConsentRecord` (documento 04), data/hora, versão,
  quem registrou e canal.
- Para a Dona Zete, registrar em canal assistido pelo cuidador (ex.: leitura
  em voz alta + confirmação no app) e guardar evidência; revisar anualmente
  ou quando mudar provedor/finalidade.
- Contatos de emergência: avisar (mensagem/termo) que receberão nome,
  telefone e alertas da titular; guardar consentimento ou base de proteção da
  vida documentada.
- Revogação deve ser tão fácil quanto o consentimento: desliga a função
  correspondente, registra data e orienta consequências (ex.: “sem localização,
  o alerta não enviará onde ela está”).

### 5.4 Direitos do titular (art. 18 LGPD)

- **Confirmação e acesso:** tela “Meus dados”/exportação JSON no Modo Cuidador.
- **Correção:** editar perfil/contatos/lembretes.
- **Portabilidade:** exportação JSON estruturada (com `schema_version`) e
  download autenticado.
- **Eliminação:** exclusão local + Core; respeitar retenção legal/auditoria
  (documento 04) e informar o que permanece e por quê.
- **Informação sobre compartilhamento:** lista de destinatários (Telegram,
  Matrix, Alexa, LLM, push) e países/provedores quando conhecidos.
- **Revogação:** conforme 5.3.
- Prazo de resposta operacional: até 15 dias (política interna; ajustar ao
  texto legal), com confirmação registrada.

### 5.5 Transferência internacional e operadores

- Telegram/Matrix/Alexa/FCM/APNs e provedores LLM podem processar dados fora
  do Brasil. Informar no aviso de privacidade e obter consentimento
  específico quando exigido; avaliar cláusulas/DPA dos provedores.
- HermesGate/`:free` deve ficar **desligado para dados sensíveis** por padrão;
  se o dono optar por usar, mostrar aviso claro no Modo Cuidador e registrar
  consentimento/aceite.
- Preferir gateways locais/self-hosted (AI-gatiator, OpenGate, HermesGate
  rodando na casa) e modelos locais para minimizar transferência.

### 5.6 Incidentes de segurança

- Procedimento mínimo: detectar (alertas de log/abuso), conter (revogar
  tokens/dispositivos, desligar integração), avaliar dados afetados, comunicar
  titulares/ANPD quando aplicável (prazo legal), registrar em `AuditLog`.
- Plano de resposta documentado no Modo Cuidador/guia operacional.

## 6. Permissões e políticas de lojas de apps

### 6.1 Android (Google Play)

| Permissão/recurso | Uso | Política/estratégia |
|---|---|---|
| `POST_NOTIFICATIONS` | lembretes/alertas | pedir em contexto; explicar benefício |
| `SCHEDULE_EXACT_ALARM` / `USE_EXACT_ALARM` | lembrete no horário | declarar finalidade; fallback WorkManager se negado; revisar política Play |
| `RECORD_AUDIO` | voz/wake word | pedir em contexto; serviço em primeiro plano com notificação; política de foreground service tipo microfone |
| `FOREGROUND_SERVICE` (+ `microphone`, `location`, `dataSync` conforme versão) | voz/localização/alertas | declarar tipos e justificativa; notificação persistente; Android 14+ exige tipo e permissão |
| `ACCESS_FINE_LOCATION` / `ACCESS_COARSE_LOCATION` | `/loc`, alertas | pedir quando necessário; não coletar em background contínuo |
| `ACCESS_BACKGROUND_LOCATION` | localização em alerta com app fechado (opcional) | opt-in separado, explicação; Play exige formulário/justificativa |
| `CALL_PHONE` | ligações em sequência automáticas | runtime + política Play (pode exigir revisão ou usar `ACTION_DIAL` em build pública); distribuição privada evita bloqueio |
| `READ_CALL_LOG` | detectar atendimento/duração | restrito no Play (apenas discador padrão ou política especial); em sideload possível; fallback por temporizador |
| `SEND_SMS` / `READ_SMS`? | SMS fallback | Play restringe; não pedir `READ_SMS`; usar `ACTION_SENDTO`/intent em build pública; sideload privado pode usar `SmsManager` |
| `READ_CONTACTS` | escolher contatos no cuidador | opcional; alternativa: digitar número manualmente (evitar permissão) |
| `BODY_SENSORS` / `ACTIVITY_RECOGNITION` | celular parado (não queda) | usar ActivityRecognition; explicar; sem detecção de queda |
| `RECEIVE_BOOT_COMPLETED` | reagendar alarmes/serviço | necessário para lembretes após reboot |
| `REQUEST_IGNORE_BATTERY_OPTIMIZATIONS` | manter voz/alertas | só com explicação no cuidador; Play restringe essa permissão direta; preferir orientar o usuário |
| `CAMERA` | ler QR de pareamento | opcional; pedir só ao abrir scanner; não obrigatória |
| `VIBRATE` | lembretes/alertas | normal |

- Declarar **Data Safety** coerente com o código e a política de privacidade.
- Evitar permissões desnecessárias no build público; manter build privado
  (APK assinado) para uso da família se as automações conflitarem com políticas.

### 6.2 iOS (App Store)

- `NSMicrophoneUsageDescription`: “Para você falar com a Eva.”
- `NSSpeechRecognitionUsageDescription`: “Para entender o que você fala.”
- `NSLocationWhenInUseUsageDescription`: “Para mandar sua localização quando
  você pedir ou pedir ajuda.”
- `NSLocationAlwaysAndWhenInUseUsageDescription`: somente se background
  location for ativado; explicar claramente.
- `NSContactsUsageDescription`: somente se o cuidador escolher contatos da
  agenda; alternativa manual.
- `NSFaceIDUsageDescription`: biometria do Modo Cuidador.
- Background modes: `audio` (TTS reprodução), `location` (se ativado),
  `fetch`/`processing` (best-effort) — justificar cada um no App Review.
- **Critical Alerts:** entitlement especial Apple; não solicitar no MVP;
  notificações time-sensitive/alta prioridade como alternativa.
- **Privacy Manifest** (`PrivacyInfo.xcprivacy`) e nutrition labels coerentes;
  declarar coleta de dados de saúde/localização/áudio/contatos conforme uso.
- Conta de desenvolvedor Apple, TestFlight/lista privada primeiro; App Review
  pode questionar chamadas automáticas/SMS (não existem no iOS de forma
  silenciosa) e coleta em background; textos de emergência devem deixar claro
  que o app não substitui SAMU/192.
- Se houver login/conta, oferecer exclusão de conta no app (App Store 5.1.1(v));
  no MVP o pareamento por dispositivo dispensa conta de usuário, mas oferecer
  “Sair e apagar dados” e política de privacidade.

## 7. Segurança na integração com Alexa/Telegram/Matrix

- **Alexa:** token forte ≥ 24 caracteres, listener dedicado só com as duas
  rotas, corpo/texto limitados, resposta limpa e limite de tamanho; Funnel/relay
  restrito; nunca expor Web UI; skill privada (não publicar na loja Alexa sem
  revisão); segredo `secrets.js` fora do Git.
- **Telegram:** `allowed_users` obrigatório; token só no Core; texto puro;
  scrub de token em erros; não aceitar comandos de terceiros; resposta do
  Júnior só é lida com pedido aberto e do chat autorizado; mascarar telefone
  nos avisos.
- **Matrix:** opcional; `matrix.json` 0600; token/password protegidos; sem
  E2E no bot (documentar); chamada 1:1 atual é só sinalização/convite (sem
  mídia).
- **OpenGate/HermesGate:** rodar em localhost/tailnet com token; nunca expor
  na internet; OpenGate executa ferramentas no host (risco alto); HermesGate
  `:free` não recebe dados sensíveis; logs sem chaves.

## 8. Checklist de privacidade/segurança para release

- [ ] Todos os segredos fora do app e do repositório; `.gitignore` cobre
      `.env`, `secrets.js`, `matrix.json`, configs com token.
- [ ] Tokens mascarados em UI/logs; teste automatizado garante que token não
      aparece em resposta de erro/log.
- [ ] Banco local cifrado; backup automático desabilitado; logout apaga tudo.
- [ ] TLS validado; sem `InsecureSkipVerify` em produção; Web UI/terminal não
      expostos.
- [ ] Permissões solicitadas em contexto com texto claro; negar não quebra.
- [ ] Consentimentos registrados com versão; revogação funciona e desliga a
      função; exportar/apagar dados testados.
- [ ] Retenção/expurgo rodando; logs sem PII; áudio temporário apagado.
- [ ] HermesGate/`:free` bloqueado para dados sensíveis por padrão; aviso no
      Modo Cuidador.
- [ ] Privacy Manifest/Data Safety/termos de uso/política de privacidade
      publicados e coerentes com o código.
- [ ] Plano de resposta a incidentes e contatos definidos.
