# Especificações — Eva Mobile (Android + iOS)

> **Status:** especificação para geração de código. Nenhum código do aplicativo
> foi implementado nesta etapa e nada foi instalado nos celulares.
>
> **Público:** dono do produto, gerador de código/agente de IA, time de
> desenvolvimento e revisão de privacidade/segurança.

## 1. Objetivo desta pasta

Definir, em português do Brasil, uma nova Eva que rode como aplicativo nativo
em **Android** e **iOS**, preservando as funcionalidades já construídas no EVA
atual (Go + Termux) e no gateway da casa (OpenGate/HermesGate/AI-gatiator).

**Direção decidida (QA-01):** a Eva precisa servir outras pessoas além da mãe
do dono. Para usuários comuns, a Eva é um **app standalone** que se instala
sem Termux, sem terminal, sem scripts e sem SSH — por loja de aplicativos ou
APK, com onboarding guiado, pareamento por QR/código do cuidador e atualização
automática. O Termux permanece apenas como **modo legado/avançado** para o A56
atual da mãe e para suporte técnico remoto.

**Direção decidida (QA-16 — app fino / thin client, sem IA local):** o dono
decidiu **não instalar OpenCode, Hermes nem modelo/IA local no celular**
(rodar os dois no aparelho consumia muita memória). O app é um **cliente leve
de cuidado**: mantém local e determinístico o que precisa funcionar sem rede
(lembretes/alarmes de remédio, TTS nativo quando possível, registro de adesão,
localização, alerta de bateria/celular parado e socorro com fila/retry) e
chama um **endpoint remoto de IA configurável** (Eva Core hospedado ou
auto-hospedado, gateway OpenAI-compatível, OpenGate ou HermesGate) com URL,
autenticação/pareamento e configuração pelo Modo Cuidador. Nenhum runtime de
OpenCode, Hermes, LLM ou modelo local é embutido, baixado ou executado no
aparelho.

A Eva Mobile deve ser capaz de:

- acompanhar a **Dona Zete** (87 anos, Salvador, pós-AVC, ouve menos do lado
  esquerdo) com voz lenta, clara e carinhosa em pt-BR;
- lembrar os **remédios** nos horários certos, **sem perguntar “já tomei?”**,
  sem reenvio e sem confirmação obrigatória;
- enviar **resumo diário às 21h30** para a família;
- atender comandos de **voz sob demanda** (com atalho/assistente do sistema
  opcional) e **TTS nativo**;
- responder **/loc** e compartilhar **localização GPS** (sob demanda e em
  alertas);
- acionar **pedido de socorro** com classificação determinística, resposta
  calma (incluindo SAMU 192), alerta por **Telegram** (texto, áudio, bateria,
  aparelho, localização) e **ligações em sequência para Evandro, Ana Paula e
  Amanda**;
- avisar sobre **bateria baixa/crítica** e **celular parado** durante o dia;
- integrar-se ao **Telegram**, à **Alexa** (skill existente) e a um
  **endpoint remoto de IA** configurável (**Eva Core**, gateway
  OpenAI-compatível, **OpenGate** ou **HermesGate**), sem IA local no celular;
- respeitar **privacidade, consentimento e LGPD**, além das políticas das
  lojas de aplicativos.

**Fora de escopo nesta etapa:** implementar o app, gerar binários, publicar nas
lojas, alterar o código Go existente, instalar APK/IPA em celulares ou alterar
configurações dos aparelhos da família.

## 2. Fontes consultadas

Foram lidos o repositório `/home/s932743005/p/eva` e as branches/PRs abertas
relevantes:

| Fonte | Conteúdo preservado na spec |
|---|---|
| `main` / código atual | Agente Go, Web UI, Telegram, voz (`vox/`), agendador, workspaces, configuração `~/.eva/` |
| PR #14 `feat/localizacao-gps` | `/localizacao` e `/loc`, `termux-location` (GPS → rede → último local), texto + pin nativo, `docs/localizacao-e-adb.md` |
| PR #15 `feat/alerta-celular-parado-bateria` | Alerta de bateria baixa/crítica e celular parado, histerese, cooldown, fala para carregar, sem pedir confirmação |
| PR #16 `feat/alexa-publicar` | `POST /api/alexa/chat`, `GET /api/alexa/result`, listener dedicado, persona/memória da Dona Zete, skill Alexa-hosted, relay/Tailscale Funnel, limites de ~8 s |
| PR #17 `feat/alerta-socorro` | Classificação emergência/ajuda/recado, frases e tolerância fonética a “socorro”, resposta calma, localização no alerta, cooldown 60 s, ligações em sequência, leitura de chamada por `termux-call-log` |
| `integ/a56-socorro` | Integração verificada no A56 de todas as features acima |
| `scripts/lembretes-mae.sh` e memória da mãe | Rotina de remédios, janela de 5 dias de Prednisona/Labirin, corte às 21h, textos exatos |
| `opengate` (`/home/s932743005/p/opengate`) | Proxy OpenAI-compatível sobre `opencode` (roda no host/remoto, nunca no celular), `/v1/models`, `/v1/chat/completions`, headers `X-Session-Id`, `X-Auto-Approve`, Bearer token, fallback de modelos |
| `hermesgate` (`/home/s932743005/p/hermesgate`) | Proxy OpenAI-compatível sobre `hermes` (roda no host/remoto, nunca no celular), modelos `:free`, `auto-free`, `/healthz`, SSE em bloco único, Bearer token |

## 3. Documentos

| Documento | O que contém |
|---|---|
| [01-visao-personas-rotina.md](01-visao-personas-rotina.md) | Objetivos, personas, rotina da Dona Zete, cenários e não objetivos |
| [02-requisitos-funcionais.md](02-requisitos-funcionais.md) | Requisitos funcionais numerados (`FR-xx`) e não funcionais (`NFR-xx`) |
| [03-arquitetura-plataformas.md](03-arquitetura-plataformas.md) | Arquitetura recomendada (**Kotlin Multiplatform + Compose Multiplatform**, Android primeiro e iOS depois), comparação atualizada com Flutter/React Native e limitações Android/iOS |
| [04-modelo-de-dados.md](04-modelo-de-dados.md) | Entidades, schemas, armazenamento local/servidor, retenção e migração dos JSONs atuais |
| [05-api-contratos-gateways.md](05-api-contratos-gateways.md) | API Mobile Eva v1, eventos, contratos de ajuda/localização, integração OpenGate/HermesGate/gateway, Alexa e Telegram |
| [06-ux-acessibilidade.md](06-ux-acessibilidade.md) | UX para idosa em pt-BR, fluxos, textos falados, acessibilidade e modos Dona Zete/Cuidador |
| [07-seguranca-lgpd.md](07-seguranca-lgpd.md) | Segurança, consentimento, LGPD, permissões, políticas de loja e tratamento de dados sensíveis |
| [08-testes-criterios-aceite.md](08-testes-criterios-aceite.md) | Plano de testes e critérios de aceite por funcionalidade |
| [09-fases-marcos.md](09-fases-marcos.md) | Fases, marcos, entregáveis e critérios de saída |
| [10-prompts-geracao-codigo.md](10-prompts-geracao-codigo.md) | Prompts/tarefas prontos para gerar o app por módulo |

## 4. Decisões propostas (defaults para não travar a geração)

Estas decisões são recomendações; se o dono quiser mudar, basta responder às
perguntas abertas da seção 5.

| Tema | Decisão proposta |
|---|---|
| Stack | **Kotlin Multiplatform + Compose Multiplatform** compartilhando UI e domínio em Kotlin; **Android nativo em Kotlin** (alvo primeiro) e **camada fina em Swift** no iOS (chamadas/SMS, segundo plano, notificações, TTS, GPS, helper de voz do sistema). **Flutter não é obrigatório**; trade-offs registrados no doc 03. Núcleo local determinístico em Kotlin/nativo embutido no app (sem IA); Eva Core permanece em Go e roda fora do celular |
| Backend e IA | **Thin client:** o app é leve e não contém OpenCode, Hermes, LLM, modelo local nem runtime de IA. Conversa/STT usam um **endpoint remoto de IA configurável**: Eva Core (Go) hospedado ou auto-hospedado expondo a **API Mobile v1 autenticada**, ou gateway OpenAI-compatível/OpenGate/HermesGate configurado no Modo Cuidador. O app nunca guarda chaves de provedor de LLM embutidas, token do bot Telegram ou token da skill Alexa; quando o endpoint for direto/OpenGate/HermesGate, o token de acesso fica apenas no cofre seguro do aparelho |
| Onde o Eva Core roda | **Padrão (usuário comum):** hospedado/gerenciado, acessado por HTTPS; o QR de pareamento já traz o endpoint e a configuração de IA, sem digitar URL/token. **Avançado/legado:** host da família/Docker acessado remotamente por HTTPS/Tailscale (nunca embutido no celular) ou A56 com Termux atual. O app conecta por saída (cliente), inclusive no iOS |
| Instalação e uso | **Sem Termux, terminal, scripts ou SSH** no caminho do usuário comum: loja (Google Play/App Store) ou APK assinado; onboarding guiado em pt-BR; pareamento por QR/código de 6 dígitos gerado pelo cuidador; permissões explicadas uma a uma; **atualização automática** |
| Modo legado/Termux | Apenas para o A56 atual da Dona Zete (e quem optar explicitamente) e para suporte técnico remoto; não é requisito para instalar, usar, parear ou atualizar o app |
| Cuidador e configuração remota | **Modo Cuidador autenticado** (conta do cuidador com login/OTP, papéis e sessões revogáveis) e sincronização segura pelo backend/pareamento; o cuidador pode configurar e acompanhar de outro aparelho sem VPN. Tailscale/SSH ficam só como opção avançada de suporte |
| Atualizações | Loja (automática) ou verificador de atualização para APK assinado, com migração local transacional e aviso no Modo Cuidador; nunca atualização dinâmica de código |
| Offline | Funções críticas (lembretes/alarmes, classificação determinística de socorro, TTS nativo quando disponível, notificações, registro de adesão, localização, alerta de bateria/celular parado, fila/retry) funcionam **offline-first** no núcleo determinístico do app; conversa/IA remota, STT remoto, Telegram e sync dependem de rede/endpoint e têm mensagens claras + fila/idempotência. Nada de IA local é usado como fallback |
| Leveza | App fino sem IA embutida: sem OpenCode/Hermes/modelo local/Go via FFI; metas de memória, bateria e tamanho no doc 02 (NFR-02); STT/TTS sem modelos baixados no aparelho |
| Classificador de ajuda | Regras determinísticas portadas de `internal/help/classify.go` para Kotlin comum, com os mesmos vetores de teste; o LLM nunca decide emergência |
| Contatos de socorro | Ordem padrão: **Evandro → Ana Paula → Amanda**, configuráveis no modo Cuidador; números reais ficam fora do repositório |
| Remédios | Fonte da rotina atual (`scripts/lembretes-mae.sh`), lembrete único sem confirmação, sem “já tomei”, corte às 21:00 para lembretes de remédio |
| Resumo diário | Novo recurso: gerado/agendado às **21:30**, separado dos lembretes de remédio (não conta como lembrete para o corte das 21:00) |
| Sem detecção de queda | **Não** usar acelerômetro para detectar queda. Movimento/atividade só pode ser usado para “celular parado”, como já ocorre no EVA atual |
| Alexa | Manter a skill Alexa-hosted atual e o backend; o app não tenta embutir a Alexa. O app pode exibir status/ajustes e lembrar que o Echo continua separado |
| Lojas | Android: teste interno/fechado ou APK privado primeiro; iOS: TestFlight/lista privada ou App Store com justificativas de privacidade. Publicação aberta é decisão posterior do dono |
| Idioma | Português do Brasil apenas no MVP; textos, TTS e permissões em pt-BR |
| Plataformas mínimas propostas | Android 10+ (API 29+) e iOS 16+ (aberto para ajuste conforme aparelhos reais); entrega **Android primeiro**, iOS em seguida |
| Ordem de plataformas | **Android primeiro** (MVP operacional, piloto e distribuição), **iOS depois** com camada Swift fina e limitações explícitas |

## 5. Perguntas abertas para o dono

Nenhuma pergunta abaixo bloqueia a geração inicial: a spec adota um default e
marca o ponto para confirmação. Responder antes da fase indicada evita retrabalho.

| # | Pergunta | Default da spec | Fase que precisa da resposta |
|---|---|---|---|
| QA-01 | O app substitui o Termux no Android ou convive com ele? Em qual aparelho/servidor roda o Eva Core? | **Decidida pelo dono:** para usuários comuns a Eva é um app **standalone** sem Termux, terminal, scripts ou SSH; Core hospedado por padrão (ou host da família remoto em modo avançado; nunca embutido no celular). Termux fica apenas como modo legado/avançado no A56 atual e suporte técnico remoto | Resolvida (docs 01–10) |
| QA-16 | O OpenCode/Hermes/modelo de IA roda no celular ou remoto? | **Decidida pelo dono:** **não** instalar OpenCode, Hermes nem modelo/IA local no celular (consumo alto de memória). App **fino/thin client**, leve, sem runtime de IA; chama endpoint remoto de IA configurável (Eva Core hospedado/auto-hospedado, gateway OpenAI-compatível, OpenGate/HermesGate) com URL, autenticação/pareamento e configuração pelo Modo Cuidador. Funções de cuidado locais e determinísticas permanecem no aparelho | Resolvida (docs 01–10) |
| QA-02 | Quais são os números reais de Evandro, Ana Paula e Amanda (com DDD/país) e quais estão confirmados (`pending`)? | Ordem Evandro → Ana Paula → Amanda; números só em configuração local do Cuidador | F2/F4 |
| QA-03 | Qual é a data de início da janela de 5 dias de Prednisona e Labirin? O script usa `2026-12-21`. | Data configurável; default inicial `2026-12-21` | F2 |
| QA-04 | Quem recebe o resumo diário das 21h30, por qual canal e com qual conteúdo? Deve ser falado no celular? | Telegram para o primeiro `allowed_users` + registro no app (modo Cuidador); sem fala às 21h30 | F2 |
| QA-05 | O resumo das 21h30 pode ser enviado depois do corte das 21h? | Sim: é resumo, não lembrete de remédio | F2 |
| QA-06 | O dono/who paga e administra contas Google Play, Apple Developer e Amazon Alexa? Quer distribuição pública ou privada? | Privada/teste interno primeiro; contas a definir | F6/F7 |
| QA-07 | No iOS, chamadas e SMS automáticos não são permitidos pelo sistema. A Dona Zete usará Android e os cuidadores podem usar iPhone, ou aceitamos limitação no iPhone dela? | App suporta ambos, mas alerta de socorro totalmente automático é garantido no Android; no iOS exige confirmação do usuário | F1/F4 |
| QA-08 | Podemos usar HermesGate (`:free`) com transcrições/localização/dados de saúde? | **Não** por padrão: dados sensíveis só em gateway/modelo aprovado; HermesGate apenas para perguntas genéricas se o dono autorizar | F3 |
| QA-09 | Quem é o controlador dos dados na LGPD, qual o texto do consentimento e qual o prazo de retenção de logs/localização/áudio? | Controlador: família/dono; consentimento registrado no app; retenção padrão 90 dias para localização e 30 dias para recortes de áudio, logs de ajuda 300 entradas | F5/F7 |
| QA-10 | O app deve suportar só a Dona Zete ou múltiplos perfis/cuidadores? | MVP com um perfil principal (Dona Zete) e até 3 cuidadores autorizados | F1/F6 |
| QA-11 | Preferência de voz TTS: voz nativa do aparelho ou voz Piper/Supertonic via backend? | Nativa pt-BR para offline; opcional Piper/Supertonic em streaming pelo endpoint remoto (nunca baixar/embutir modelo no celular) | F2/F3 |
| QA-12 | Quem pode editar remédios/horários e de onde vem a fonte da verdade (app ou planilha)? | Edição no modo Cuidador; planilha vira carga inicial/importação | F2 |
| QA-13 | O alerta de “celular parado” deve usar atividade física/última interação em vez de acelerômetro bruto? A bateria do iPhone permite coleta em segundo plano? | Usar detecção de atividade/último desbloqueio quando disponível; acelerômetro bruto só no Android se necessário; nunca para queda | F6 |
| QA-14 | Podemos solicitar à Apple a entitlement de Critical Alerts e usar notificações de alarme no Android? | Não solicitar no MVP; usar notificação de alta prioridade + som + TTS em primeiro plano/foreground service | F6 |
| QA-15 | O endereço público do Eva Core será Tailscale Funnel, domínio próprio com TLS ou outro? | Tailnet/TLS privado; sem exposição pública da Web UI/terminal | F1 |

## 6. Glossário

- **Eva Core:** servidor Go existente (ou evolução dele) que concentra agente,
  Telegram, Alexa, configuração, sincronização e roteamento de IA. Roda sempre
  **fora do celular**: **hospedado** (padrão para usuários comuns),
  auto-hospedado no host da família (acessado por HTTPS/Tailscale) ou no modo
  legado/Termux do A56.
- **Eva Mobile:** novo aplicativo **Kotlin Multiplatform + Compose Multiplatform** (Android nativo em Kotlin primeiro; camada fina em Swift no iOS depois) especificado aqui, no modelo **thin client** (cliente fino sem IA local).
- **Eva Standalone:** instalação e uso padrão do app, sem Termux, terminal,
  scripts ou SSH; inclui núcleo local determinístico embutido (sem OpenCode,
  Hermes, LLM ou runtime de IA).
- **Endpoint remoto de IA:** serviço externo ao aparelho que executa o agente
  conversacional/STT — Eva Core hospedado/auto-hospedado ou gateway
  OpenAI-compatível/OpenGate/HermesGate — configurado por URL, autenticação e
  modo Cuidador.
- **Thin client / app fino:** arquitetura em que o celular só faz cuidado local
  determinístico, captura de voz/localização e chamadas HTTP autenticadas ao
  endpoint remoto; nenhum runtime de IA ou servidor embutido no aparelho.
- **Modo Dona Zete:** interface simplificada, voz primeiro, botões grandes.
- **Modo Cuidador:** área protegida por PIN/biometria para configurar e auditar;
  com conta autenticada e papéis para acesso local e remoto.
- **Pareamento por QR/código:** código temporário de uso único gerado pelo
  cuidador (ou pelo Core) para vincular o aparelho ao perfil; nunca exige URL,
  token ou comando manual.
- **Modo legado/Termux:** uso do Eva Core atual no A56 da mãe ou em host
  avançado; compatibilidade mantida, não requisito para usuários comuns.
- **Sessão de suporte:** autorização temporária, auditável e revogável para
  diagnóstico remoto; Tailscale/SSH são opção avançada, não requisito.
- **Recado / Ajuda / Emergência:** níveis do pedido de ajuda já existentes;
  Emergência vence todos, Ajuda espera 5 min por resposta antes de escalar.
- **Gateways:** OpenGate (`opencode`), HermesGate (`hermes`), AI-gatiator ou
  qualquer API OpenAI-compatível configurada pelo dono.
- **Eva Core remoto/auto-hospedado:** instância no host da família ou no A56
  legado (Termux), acessada por rede; no modo standalone padrão o Core fica
  hospedado. O Core nunca roda como biblioteca/processo dentro do app; o núcleo
  local determinístico do app garante as funções offline.

## 7. Regra de ouro de escopo

Toda vez que uma funcionalidade já existe no EVA atual, a Eva Mobile deve
**manter o comportamento observado e testado**, salvo onde a plataforma iOS
impedir tecnicamente; nesses casos, a diferença deve ser explícita na UX, nos
critérios de aceite e nos testes, nunca silenciosa.
