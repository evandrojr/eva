# EVA na Alexa

Permite que Dona Zete diga **"Alexa, abrir eva"** e converse por voz. A Alexa só leva a
fala até o EVA do celular dela e devolve a resposta falada. Persona, memória e regras de saúde ficam no EVA.

```
Echo ─► Alexa ─► skill "Eva" (Alexa-hosted) ─HTTPS+Bearer─► Tailscale Funnel (serpro-01570196)
     ─► alexa-relay 127.0.0.1:11315 ─tailnet─► EVA do A56 :11314 (só rotas /api/alexa) ─► opengate ─► LLM
```

## Decisão de arquitetura

| Opção | Como | Prós | Contras |
|---|---|---|---|
| **(a) Skill Alexa-hosted + API do EVA** (escolhida) | Lambda só repassa texto ao EVA por HTTPS com token | Mesmo cérebro, uma só persona/memória/regras; chave do LLM nunca sai de casa; skill pequena e sem estado | Precisa expor um endpoint (Funnel/túnel); EVA precisa estar no ar |
| (b) Skill chama o LLM direto, memória no Alexa-hosted | Lambda fala com um LLM público | Sem endpoint para expor | Duplica persona e regras; memória divergente; chave do LLM fica na nuvem da Amazon; o opengate local não é alcançável |
| (c) Sem skill (Rotinas, Alexa+) | Rotina da Alexa dispara ação fixa | Sem frase de abertura personalizada | Rotinas não enviam fala livre a um serviço externo; Alexa+ não deixa trocar o "cérebro" por um LLM próprio. Não atende |

Escolha: **(a)**. É a mais simples que mantém um único cérebro. A skill é privada (modo
desenvolvimento), nunca publicada.

### Onde roda (deploy atual, verificado em 2026-12-25)

- **EVA do A56 (Termux, `a56-de-maria`, 100.64.159.34)**: `~/bin/eva-start` exporta `EVA_ALEXA_ADDR=0.0.0.0:11314`,
  listener que só tem `/api/alexa/chat` e `/api/alexa/result` (o resto dá 404). Token em `"alexa_token"` de `~/.eva/config.json`.
- **Memória da mãe**: `~/.eva/alexa/memory.md` no A56 (modelo em `alexa/persona/memory-mae.md`). Só o canal Alexa usa esse
  arquivo; a Web UI e o Telegram continuam com `~/.eva/default/memory.md`. Ordem: `EVA_ALEXA_MEMORY`, `"alexa_memory"` no
  config, `~/.eva/alexa/memory.md`; se não existir, cai na memória padrão.
- **Persona**: o prompt de voz trata por Dona Zete e não usa artigo antes de nomes ("Júnior ligou", não "o Júnior").
- **Modelo rápido só para a Alexa**: `"alexa_gateway"`, `"alexa_model"`, `"alexa_api_key"` no config sobrepõem os do EVA neste canal.
  No A56: `http://100.84.89.38:2211/v1/chat/completions` (opengate do host, só tailnet) com `deepseek/deepseek-flash`
  (~2 s). O caminho padrão do celular (opengate local → `bailian-cli/qwen3.8-flash`) estava em cooldown e passaria dos 8 s da Alexa.
- **HTTPS público**: o app Tailscale do Android não faz Funnel. O Funnel roda no host `serpro-01570196`
  (`https://serpro-01570196.tail7e59ee.ts.net`) e aponta para `alexa-relay` (`alexa/relay/`, serviço de usuário
  `alexa-relay.service`), que repassa só os dois caminhos ao A56. Funnel direto para o IP do celular não funcionou
  (`proxy error: context canceled`). **O host precisa estar ligado e na tailnet**; se ele cair, a skill diz "não consegui falar com Eva".

## O que o EVA ganhou

Rotas em `internal/server/alexa.go`:

- `POST /api/alexa/chat` com `{"text": "...", "session_id": "...", "wait_ms": 7000}` devolve `{"reply": "...", "pending": false}`.
- `GET /api/alexa/result?session_id=...` busca a resposta de uma conversa que ficou pendente.
- `Authorization: Bearer <token>` (tempo constante). Token de `EVA_ALEXA_TOKEN` ou `"alexa_token"`; sem token ou com menos de
  24 caracteres, 503. Texto até 500 caracteres, corpo até 8 KB, `session_id` filtrado para `[A-Za-z0-9._:-]`.
- Resposta limpa para voz (`cleanForVoice`: sem markdown, links, emojis; máx. 600 caracteres). Acima de `wait_ms`
  (padrão 6 s, máx. 7 s) devolve `pending: true` e a skill busca depois.

## Operação

```bash
# host: relay + funnel
systemctl --user status alexa-relay
tailscale funnel status            # https://serpro-01570196.tail7e59ee.ts.net -> http://127.0.0.1:11315
tailscale funnel --https=443 off   # desliga a exposição

# teste de fora (deve dar 401 sem token, 404 na raiz)
curl -s -o /dev/null -w '%{http_code}\n' -X POST https://serpro-01570196.tail7e59ee.ts.net/api/alexa/chat -d '{}'

# simulação ponta a ponta: envelope Alexa -> lambda/index.js -> Funnel -> EVA do A56
EVA_URL=https://serpro-01570196.tail7e59ee.ts.net EVA_TOKEN=$(cat ~/.eva/alexa-token-mae.txt) \
  node alexa/scripts/simulate.js Fala_oque "remédio eu tomo às oito horas"
```

Trocar o token: `openssl rand -hex 32`, grave em `"alexa_token"` no A56, mate o EVA (`kill $(cat ~/.eva/eva.pid)`; o watchdog
religa em 20 s) e atualize `secrets.js` na skill. O token atual está só em `~/.eva/alexa-token-mae.txt` (host, 600), no config do A56
e em `alexa/lambda/secrets.js` (fora do Git).

## O que o dono precisa fazer (login Amazon é seu)

Precisa de um Echo na casa da mãe ligado à **mesma conta Amazon** da conta de desenvolvedor (skill em desenvolvimento só roda
nos aparelhos dessa conta; se for outra conta, convide-a como testadora em Distribution → Beta test).

Antes: `alexa/scripts/package.sh` gera `alexa/dist/eva-lambda.zip` (código + `secrets.js` já preenchido) e
`alexa/dist/eva-skill-package.zip`.

### Caminho A: console (sem instalar nada)

1. <https://developer.amazon.com/alexa/console/ask> → **Create Skill**: nome `Eva`, **Portuguese (BR)**, **Custom**,
   **Alexa-hosted (Node.js)**, **Start from scratch**.
2. **Build → Interaction Model → JSON Editor**: cole `alexa/skill-package/interactionModels/custom/pt-BR.json` → **Save** → **Build skill**.
3. **Build → Permissions**: ative **Reminders**.
4. **Code → Import Code**: escolha `alexa/dist/eva-lambda.zip` (substitui os arquivos de `lambda/`) → **Deploy**.
5. **Test** → "Development" → digite `abrir eva` e depois `o que remédio eu tomo às oito horas`. Deve responder em ~5 s.

### Caminho B: ask-cli (login interativo seu no navegador)

```bash
npx ask-cli@2 configure            # abre o navegador para o login Amazon; sem AWS (Alexa-hosted)
npx ask-cli@2 new                  # Node.js, Alexa-hosted, pt-BR, nome Eva -> cria a pasta com git
cd Eva
cp ../alexa/skill-package/skill.json skill-package/
cp ../alexa/skill-package/interactionModels/custom/pt-BR.json skill-package/interactionModels/custom/
cp ../alexa/lambda/{index,config,prefixes,speech,eva-client,reminders,secrets}.js ../alexa/lambda/package.json lambda/
git add -A && git commit -m "Eva" && git push   # o push publica no ambiente de desenvolvimento
npx ask-cli@2 dialog -l pt-BR      # teste: "abrir eva"
```

Não envie para certificação: é skill pessoal (`skill.json` já diz isso).

### 4. Ligar no Echo da mãe

Com o Echo na mesma conta Amazon, a skill em desenvolvimento já funciona nele. Diga **"Alexa, abrir eva"** ou
**"Alexa, pedir para eva ..."**.

No app Alexa, para ela: **Mais → Configurações → Configurações da conta → Modo de conversa continuada**
(Follow-Up Mode) e volume do Echo mais alto. A skill já fala devagar e em volume alto (SSML), mas o volume
máximo é o do aparelho. Posicione o Echo do lado direito dela.

### 5. Lembretes de remédio

Na skill, diga **"configurar lembretes"**. Na primeira vez a Alexa manda um cartão para o app Alexa pedindo
a permissão de Lembretes (aceite). Diga o comando de novo e a skill cria lembretes diários nos horários de `LEMBRETES`
em `config.js`. Os lembretes são fixos e genéricos; a planilha de remédios continua sendo a fonte da verdade.
Para refazer, apague os antigos no app Alexa (Lembretes) antes, senão duplica.

## Limitações

- **Frase de abertura obrigatória.** Skill personalizada precisa de "Alexa, abrir eva" ou "pedir para eva". Depois disso a
  sessão fica aberta e ela fala sem repetir "Alexa", mas o Echo fecha a sessão após cerca de 8 s de silêncio
  (e uma repetição de pergunta). Uma Rotina da Alexa pode abrir a skill por uma frase mais curta (ex.: "Alexa, Eva"),
  configurada no app Alexa; isso ainda abre a skill, não é fala livre.
- **Fala "livre" não é 100% livre.** O slot `AMAZON.SearchQuery` exige uma palavra de apoio ao lado. O modelo cobre ~40 inícios
  comuns ("como", "quero", "estou", "tomei", "o que"...). Frases que começam de outro jeito caem no Fallback e a Eva pede
  para repetir. Dá para ampliar a lista em `lambda/prefixes.js` e rodar `node alexa/scripts/build-model.js`.
- **Limite de ~8 s por resposta.** A skill usa até 7 s. Aos 2,5 s fala "um instante, deixa eu pensar" (resposta progressiva,
  que preenche o silêncio mas, a confirmar, não aumenta o limite). Se o LLM não responder a tempo, a Eva diz "ainda estou pensando,
  diga: pode falar" e a resposta é entregue na fala seguinte. Modelos grandes com ferramentas podem demorar mais que isso com frequência.
- A resposta pendente continua no EVA; se o EVA reiniciar, perde-se.
- Lembretes: só podem ser criados dentro de uma sessão aberta pelo usuário. Confirme na documentação atual da Amazon
  que a API de Reminders aceita `pt-BR` no seu Echo.
- O Echo e a skill não conseguem alertar a mãe por iniciativa própria fora dos lembretes agendados.
- Memória: a conversa por voz fica na memória em processo do EVA do A56 (some ao reiniciar); não aparece na Web UI nem no Telegram.
- Segurança: quem tiver o token manda texto ao EVA (que gasta LLM). Guarde o token só em `secrets.js` e no serviço
  do A56. `secrets.js` fica no repositório privado da skill dentro da conta Amazon.

## Testes

```bash
go test ./internal/server/ -run Alexa      # endpoint
cd alexa/lambda && npm install && npm test  # skill (Node 18+)
node alexa/scripts/build-model.js          # regenera o modelo pt-BR
```
