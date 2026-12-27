# 07 — Segurança, consentimento, LGPD e políticas de loja

## 1. Escopo e princípios

Este documento cobre a Eva Mobile (Kotlin Multiplatform + Compose
Multiplatform no Android e iOS, com camada fina nativa iOS) e a API Mobile v1
do Eva Core Go, incluindo dados de saúde, localização, áudio, contatos,
contas de cuidador e credenciais. Regras obrigatórias:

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
5. **Sem segredos embutidos e sem IA local:** chaves de provedor de LLM,
   tokens de bot Telegram/Alexa e senhas de Matrix ficam no Eva Core (hospedado
   por padrão no modo standalone, ou auto-hospedado/legado remoto); o app
   recebe apenas token de dispositivo, sessão do cuidador quando aplicável,
   descritor do endpoint remoto de IA e o token específico do endpoint direto
   (quando configurado pelo cuidador), guardado no Keychain/Keystore. O app não
   contém OpenCode, Hermes, LLM, modelo local nem runtime de IA (QA-16).
6. **Instalação simples também é requisito de segurança:** usuário comum não
   instala Termux, não abre terminal, não usa SSH e não cola tokens/URLs; o
   pareamento é por QR/código de uso único gerado pelo cuidador autenticado, e
   atualizações vêm da loja ou de APK assinado.
7. **Superfície mínima no aparelho:** thin client sem runtime de IA, sem
   serviço contínuo de microfone e sem modelos baixados reduz memória, bateria
   e risco de execução local não autorizada.

## 2. Classificação dos dados

| Categoria | Exemplos | Sensibilidade | Onde fica | Finalidade/Base legal (proposta) |
|---|---|---|---|---|
| Dados de saúde/rotina | nome de remédio, dose, horário, transcrição de sintomas/pedido de ajuda | **Sensível** (LGPD art. 11) | app (SQLite cifrado) + Core + Telegram/Matrix configurado | cuidado/consentimento da titular e/ou tutela da saúde; consentimento explícito registrado |
| Localização | latitude/longitude/precisão/fonte/horário | Sensível/pessoal | app + Core; enviada a Telegram/Matrix no `/loc`/alerta | consentimento específico; execução de pedido de ajuda |
| Áudio de voz | gravação do pedido de ajuda/recado | Sensível | temporário no app; enviado ao Core/Telegram quando alerta | consentimento; segurança da titular; apagado após uso/retenção curta |
| Contatos de emergência | nome, telefone, ordem, `pending` | Pessoal de terceiros | Core + cache do app (cifrado) | legítimo interesse/consentimento do contato; proteção vital |
| Credenciais | tokens de dispositivo, sessão/conta do cuidador, token do endpoint remoto de IA direto, token Telegram/Alexa, chaves LLM/OpenGate/HermesGate | **Crítico** | cofre do SO (app: tokens de dispositivo/cuidador/endpoint direto), Core hospedado (cofre/segredo gerenciado) ou host remoto/legado (arquivo 0600/env) | segurança/execução |
| Conversas/STT | mensagens texto/voz com o agente; áudio temporário para transcrição remota | Pessoal (pode conter saúde) | app (cache/retenção curta) + Core/endpoint remoto de IA + provedor escolhido; nunca modelo local no aparelho | prestação do serviço; consentimento/transparência |
| Alertas do aparelho | bateria, inatividade, movimentação | Pessoal | app + Core | cuidado; consentimento |
| Metadados técnicos | versão, modelo, logs, latência, erros | Pessoal mínimo | app/Core | segurança/observabilidade; retenção curta |
| Auditoria/consentimento | quem alterou o quê, aceite/revogação | Pessoal | Core | conformidade legal; retenção 5 anos |

**Nunca coletar:** advertising ID, IMEI/identificador de hardware permanente,
lista de contatos completa, localização contínua sem finalidade, gravação de
microfone 24 h, clipboard, histórico de navegação, biometria em si (usar apenas
API segura do SO), senhas de terceiros.

**Nunca executar/armazenar no aparelho:** OpenCode, Hermes, LLM, modelo/pesos
de IA, runtime de inferência, serviço contínuo de escuta ou o Eva Core —
decisão do dono (QA-16). O aparelho é thin client.

## 3. Arquitetura de segurança

### 3.1 Transporte

- TLS 1.2+ obrigatório entre app ↔ Eva Core e Core ↔ gateways/Telegram/Matrix;
  validar certificado e hostname; `InsecureSkipVerify` proibido em produção
  (apenas dev com flag explícita e aviso visível).
- **Padrão standalone:** app ↔ **Eva Core hospedado** por HTTPS público com
  certificado válido e reverse proxy; endpoint vem do QR de pareamento, sem
  digitação de URL/token pelo usuário. Web UI/terminal/arquivos nunca expostos.
- **Modo avançado/legado:** host remoto da família/A56 via HTTPS privado com
  certificado válido ou Tailscale/WireGuard; Tailscale/SSH ficam restritos a
  suporte avançado e não são requisito de instalação/uso/configuração remota.
- **Endpoint remoto de IA direto (opcional):** TLS validado obrigatório fora de
  rede privada/Tailnet; HTTP sem TLS só em rede privada explícita com aviso no
  Modo Cuidador; bloquear `file://`, loopback do aparelho e redirecionamentos
  arbitrários; URL e token configurados por cuidador autenticado (auditoria);
  nunca expor OpenGate/HermesGate na internet pública — preferir Eva Core
  hospedado atuando como proxy autenticado.
- Pinning de certificado opcional no app (avaliar risco de rotação; não
  obrigatório no MVP se certificado público/Tailnet).
- Headers de segurança no Core: HSTS (quando HTTPS público), `Cache-Control:
  no-store` em respostas autenticadas, `X-Content-Type-Options`, limite de
  corpo, CORS restrito (app não depende de CORS; Web UI local).

### 3.2 Autenticação e autorização

- **Conta do cuidador (standalone):** cadastro/login por e-mail/telefone com
  OTP de uso único ou senha forte + verificação; MFA disponível (recomendada
  para proprietário); sessões com refresh rotativo, detecção de reuso,
  revogação individual e por dispositivo; senhas com hash forte (Argon2id/bcrypt)
  quando aplicável; nunca logar credenciais/OTP.
- **Pareamento:** código/QR de uso único gerado pelo cuidador autenticado (ou
  pelo Core legado no modo avançado), expira em 10 min, 5 tentativas, guardar
  apenas hash; QR contém somente endpoint, código/token opaco e versão
  mínima. O aparelho pareado recebe token de dispositivo com escopo mínimo
  (`mobile:read`, `mobile:write`, `mobile:help`, `mobile:location`,
  `mobile:admin` só quando necessário), vinculado a `X-Device-Id` e
  `workspace_id`.
- **Papéis e isolamento:** `owner`/`caregiver` com permissões explícitas;
  isolamento obrigatório por `workspace_id`/`profile_id` em toda consulta e
  evento; convidar/remover cuidadores, revogar dispositivo, alterar endpoint
  remoto de IA e apagar dados exigem step-up (reautenticação/OTP) e geram
  auditoria.
- **Endpoint remoto de IA:** no modo padrão o token de dispositivo (`mobile:ai`)
  só autentica no Eva Core; no modo direto, o token/Bearer do gateway/OpenGate/
  HermesGate é write-only, mascarado, guardado no cofre do SO, revogável no
  Modo Cuidador e removido em “Sair e apagar”; nunca vai para QR, log, backup
  ou exportação; o app não envia `X-Auto-Approve` por padrão e bloqueia dados
  sensíveis em `:free`/`allow_sensitive=false`.
- **Sessão de suporte:** temporária (≤ 30 min), consentida pelo cuidador,
  revogável, auditada, com escopo apenas de diagnóstico/status; nunca expõe
  terminal/SSH. Tailscale/SSH só em host legado/local como opção avançada.
- Revogação por dispositivo no Core invalida refresh/access tokens e comanda
  limpeza segura no app quando ele conectar; remoção de cuidador invalida
  todas as sessões dele.
- Comparação de tokens em tempo constante; rate limit por IP + conta +
  dispositivo; log com `request_id`, sem token; scrub de token em mensagens
  de erro (Telegram `bot<token>`, Bearer, OTP etc.).
- Endpoints administrativos (`/api/v1/admin/*`, workspace/members, gateway
  config, privacy delete) exigem sessão de cuidador/papel adequado e step-up
  (reautenticação/OTP/PIN no app).

### 3.3 Armazenamento no app

- Segredos/tokens: Keychain (iOS, `kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly`)
  e Android Keystore (EncryptedSharedPreferences ou equivalente com chave
  não exportável). Nunca em `SharedPreferences`/`UserDefaults`/Hive sem cifra.
  Inclui tokens de dispositivo, sessão do cuidador e token do endpoint remoto
  de IA direto.
- Banco SQLite cifrado com chave aleatória 256 bits guardada no cofre; se o
  cofre for perdido, banco fica ilegível (sem fallback inseguro).
- **Sem IA/modelos no armazenamento local:** nenhum peso, modelo, vocabulário,
  índice vetorial ou cache de inferência é baixado/guardado no aparelho.
- Arquivos temporários de áudio no diretório privado do app, apagados após
  envio/transcrição e em até 24 h; sem backup automático; limite de tamanho e
  expurgo na fila offline.
- Desabilitar backup automático de dados sensíveis (Android `allowBackup=false`
  ou regras de exclusão; iOS excluir do iCloud backup).
- Capturas de tela/visão de tarefas recentes: ocultar conteúdo sensível na
  troca de app (`FLAG_SECURE` em Android para Modo Cuidador/config; blur/ocultar
  em iOS quando possível).
- Logout/“Sair e apagar”: apaga tokens, banco local, arquivos temporários e
  chaves do cofre; notifica o Core para revogar dispositivo.

### 3.4 Armazenamento no Eva Core

- **Core hospedado (padrão standalone):** banco relacional com isolamento
  lógico por `workspace_id` e verificação obrigatória em toda consulta;
  credenciais/segredos em cofre gerenciado ou arquivo `0600` fora do
  repositório; backups cifrados; segregação de ambientes (produção/teste);
  retenção/expurgo por workspace; logs sem PII/segredos. Operador/fornecedor
  de hospedagem entra como operador na LGPD (ver 5.5).
- **Modo auto-hospedado remoto/legado:** arquivos `~/.eva/*.json` com permissão `0600` quando
  contêm segredos/dados sensíveis (`telegram.json`, `matrix.json`,
  `help.json`, `help_log.json`, `config.json`, `device_alert.json`);
  diretório `~/.eva` `0700`; credenciais em variável de ambiente/arquivo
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
- Proteção contra SSRF no Core: URLs de gateway/OpenGate/HermesGate usadas
  pelo Core vêm de configuração administrativa, não de requisição do app; não
  permitir que o app escolha URL arbitrária para o Core acessar. No modo
  endpoint direto, a URL é validada no app e no Core (sem loopback do
  aparelho/`file://`/redirecionamento aberto), configurada só por cuidador
  autenticado e auditada.
- Thin client sem IA local: nenhum arquivo executável/modelo de OpenCode,
  Hermes, LLM ou runtime de IA no pacote; verificação automatizada de build
  (tamanho, ausência de binários/modelos) e de que o app só faz chamadas HTTPS
  aos endpoints configurados (rede bloqueada em teste offline).
- Sem execução de comandos shell a partir de campos do app/Web; agente só
  executa ferramentas conforme permissões configuradas no Core (no aparelho
  da família, restringir ferramentas no canal mobile/voz quando possível).
- Atualizações: verificar assinatura/origem dos pacotes; distribuir por
  Google Play/App Store e, no caso de APK sideload, verificar assinatura e
  origem do APK de atualização antes de instalar (sem código dinâmico, proibido
  em iOS e perigoso em Android); nunca pedir comando/terminal para atualizar.
  Migrações locais com backup transacional; nunca perder lembretes/contatos/
  consentimentos.
- Dependências: travar versões, auditar libs (Kotlin/Gradle/KMP/Compose,
  Swift/CocoaPods/SPM e dependências do Core Go), SBOM opcional, remover
  bibliotecas não usadas.
- Jailbreak/root: detectar e avisar no diagnóstico (não bloquear
  necessariamente); não confiar em armazenamento local em aparelho
  comprometido.

## 4. Modelo de ameaças (resumo)

| Ameaça | Mitigação |
|---|---|
| Celular perdido/roubado | bloqueio de tela do SO, banco/tokens cifrados, PIN no Modo Cuidador, `FLAG_SECURE`, revogação remota do dispositivo, retenção mínima |
| Acesso não autorizado ao Core via internet | HTTPS público/Hosted com TLS validado (padrão standalone) ou Tailnet/HTTPS privado (avançado/legado); token forte, rate limit, escopo, isolamento por workspace, bloqueio de rotas internas |
| Conta de cuidador comprometida | OTP/MFA, senha forte, sessões revogáveis, step-up em ações administrativas, alerta de novo dispositivo/login, auditoria |
| Pareamento indevido (QR/código vazado) | código/QR de uso único com 10 min, 5 tentativas, hash no Core, vínculo a perfil/workspace, revogação e auditoria; QR sem segredos/dados de saúde |
| Sessão de suporte abusada | consentimento explícito do cuidador, expiração ≤ 30 min, escopo só diagnóstico/status, revogável, auditada; sem terminal/SSH no app comum |
| Vazamento entre famílias no Core hospedado | isolamento por workspace em queries/eventos/backups, testes de autorização por papel, segregação de segredos, revisão de multi-tenancy |
| Token do bot Telegram/Alexa vazado | segredos só no Core (hospedado ou legado), máscara em UI/logs, rotação documentada, escopo de bot privado, revogação |
| Token do endpoint remoto de IA direto vazado no aparelho | token write-only no cofre do SO, mascarado em UI/log, ausente de QR/backup/exportação, escopo mínimo, revogação e “Sair e apagar”; preferir Eva Core como proxy |
| Endpoint remoto de IA falso/sequestrado (URL adulterada) | configuração só por cuidador autenticado + step-up/auditoria; TLS validado; sem redirecionamento arbitrário; aviso e confirmação ao trocar URL; pinned opcional |
| Aparelho comprometido executando IA local/servindo conteúdo | arquitetura thin client não embute runtime/modelo de IA; sem FFI Go; validação de build e auditoria de dependências; jailbreak/root apenas alertado |
| Mensagem falsa de socorro (spoof) | classificação local/autenticada, token de dispositivo, `Idempotency-Key`, log/auditoria; alerta só via Core autenticado; contatos veem aparelho/hora |
| Sobrecarga/abuso de LLM | rate limit, orçamento de tokens, circuit breaker, autenticação; não expor gateway direto na internet; token de endpoint direto limitado/rotativo |
| Vazamento de dados de saúde para LLM `:free` | `allow_sensitive=false` por padrão no HermesGate e no app em endpoint direto; aviso e opt-in explícito; preferir gateway/OpenGate remoto self-hosted ou Eva Core hospedado |
| Escuta indevida/microfone | captura só sob demanda com indicador visível/botão para parar, sem serviço contínuo de escuta, retenção mínima, sem upload contínuo de áudio |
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
- **Operadores/terceiros:** provedor de hospedagem do Eva Core no modo
  standalone (conforme contrato do operador), provedores de LLM escolhidos
  (AI-gatiator, OpenGate, HermesGate/`hermes` e provedores por trás dos
  modelos `:free`, todos executados **fora do celular**), provedor de STT
  remoto quando habilitado, Telegram, Matrix, Amazon Alexa e serviços de push
  (FCM/APNs).
- **Titulares:** Dona Zete (usuária principal), pessoas cuidadas de outras
  famílias, cuidadores e contatos de emergência.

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
  `localizacao_background`, `resumo_diario`, `telegram`, `alexa`,
  `endpoint_ia_remoto`, `stt_remoto`, `alertas_aparelho`) com `ConsentRecord`
  (documento 04), data/hora, versão, quem registrou e canal.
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
- Preferir gateways self-hosted **remotos** (AI-gatiator, OpenGate, HermesGate
  rodando na casa/host, nunca no celular) e o Eva Core hospedado como proxy
  autenticado para minimizar exposição. Modelos/IA local no aparelho estão
  **proibidos** por decisão do dono (QA-16) — não são alternativa de
  privacidade/offline. No modo standalone hospedado, informar o provedor de
  hospedagem, região e DPA; o cuidador pode optar pelo modo auto-hospedado
  remoto ou legado se quiser manter o processamento em casa.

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
| `RECORD_AUDIO` | captura de voz sob demanda (“Falar com a Eva”) | pedir em contexto; mic ativo só durante a interação; sem serviço contínuo de escuta/wake word embutido; sem modelo local |
| `FOREGROUND_SERVICE` (+ `location`, `dataSync` conforme versão; `microphone` apenas durante sessão de voz ativa) | localização/alertas/sessão de voz curta | declarar tipos e justificativa; notificação visível; Android 14+ exige tipo e permissão; encerrar ao fim da coleta/sessão |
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
- Distribuição padrão por loja com atualização automática; APK sideload usa
  atualização assinada verificada. Nenhum fluxo de loja/instalação pode pedir
  Termux, terminal, scripts ou SSH ao usuário.

### 6.2 iOS (App Store)

- `NSMicrophoneUsageDescription`: “Para você falar com a Eva quando tocar no botão (sem escuta contínua).”
- `NSSpeechRecognitionUsageDescription`: “Para entender o que você fala (reconhecimento do sistema ou envio seguro ao endpoint configurado).”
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
- **OpenGate/HermesGate/endpoint remoto de IA:** rodar no servidor/host
  remoto (nunca no celular) em localhost/tailnet com token; nunca expor na
  internet pública; OpenGate executa ferramentas no host (risco alto); no
  endpoint direto do app, usar HTTPS/Tailnet, Bearer no cofre, sem
  `X-Auto-Approve` por padrão; HermesGate `:free` não recebe dados sensíveis;
  logs sem chaves/tokens.

## 8. Checklist de privacidade/segurança para release

- [ ] Todos os segredos fora do app e do repositório; `.gitignore` cobre
      `.env`, `secrets.js`, `matrix.json`, configs com token.
- [ ] Tokens mascarados em UI/logs; teste automatizado garante que token não
      aparece em resposta de erro/log.
- [ ] Banco local cifrado; backup automático desabilitado; logout apaga tudo.
- [ ] TLS validado; sem `InsecureSkipVerify` em produção; Web UI/terminal não
      expostos.
- [ ] Permissões solicitadas em contexto com texto claro; negar não quebra.
- [ ] Onboarding standalone não exige Termux/terminal/scripts/SSH/URL/token;
      pareamento por QR/código de uso único funciona e expira/bloqueia após 5
      tentativas.
- [ ] Conta do cuidador tem OTP/MFA/sessões revogáveis, isolamento por
      workspace testado e step-up em ações administrativas.
- [ ] Sessão de suporte temporária expira, é revogável/auditada e não expõe
      terminal; Tailscale/SSH não são requisito de instalação/uso/configuração.
- [ ] Atualização automática (loja) e APK assinado preservam dados/migração.
- [ ] Consentimentos registrados com versão; revogação funciona e desliga a
      função; exportar/apagar dados testados.
- [ ] Retenção/expurgo rodando; logs sem PII; áudio temporário apagado.
- [ ] HermesGate/`:free` bloqueado para dados sensíveis por padrão; aviso no
      Modo Cuidador; o mesmo bloqueio vale no endpoint direto configurado no app.
- [ ] App fino sem IA local comprovado no build (sem OpenCode/Hermes/LLM/modelo/
      runtime/biblioteca de inferência/FFI Go; tamanho/memória/bateria dentro
      das metas NFR-02); serviço contínuo de microfone ausente.
- [ ] Endpoint remoto de IA configurado/testado pelo Modo Cuidador com URL
      validada, token write-only mascarado, ausente de QR/log/backup/exportação
      e removido em “Sair e apagar”; canal offline/fila de socorro testado com
      aviso claro.
- [ ] Privacy Manifest/Data Safety/termos de uso/política de privacidade
      publicados e coerentes com o código.
- [ ] Plano de resposta a incidentes e contatos definidos.
