# EVA na Alexa

Permite que a mãe diga **"Alexa, fala com a Eva"** e converse por voz. A Alexa só leva a
fala até o EVA e devolve a resposta falada. Persona, memória e regras de saúde ficam no EVA.

```
Echo ──► Alexa (nuvem) ──► skill "Eva" (Lambda, Alexa-hosted) ──HTTPS + token──► EVA (mara) ──► opengate ──► LLM
```

## Decisão de arquitetura

| Opção | Como | Prós | Contras |
|---|---|---|---|
| **(a) Skill Alexa-hosted + API do EVA** (escolhida) | Lambda só repassa texto ao EVA por HTTPS com token | Mesmo cérebro, uma só persona/memória/regras; chave do LLM nunca sai de casa; skill pequena e sem estado | Precisa expor um endpoint (Funnel/túnel); EVA precisa estar no ar |
| (b) Skill chama o LLM direto, memória no Alexa-hosted | Lambda fala com um LLM público | Sem endpoint para expor | Duplica persona e regras; memória divergente; chave do LLM fica na nuvem da Amazon; o opengate local não é alcançável |
| (c) Sem skill (Rotinas, Alexa+) | Rotina da Alexa dispara ação fixa | Sem frase de abertura personalizada | Rotinas não enviam fala livre a um serviço externo; Alexa+ não deixa trocar o "cérebro" por um LLM próprio. Não atende |

Escolha: **(a)**. É a mais simples que mantém um único cérebro. A skill é privada (modo
desenvolvimento), nunca publicada.

### Onde roda o EVA da Alexa

O Tailscale Funnel precisa de um nó Linux/macOS/Windows. O app Tailscale do Android não
serve de ponto de Funnel (confirme na documentação atual). Por isso o endpoint roda no **mara**
(antiX, sempre ligado), em uma segunda instância do EVA:

- a memória é lida de `~/.eva/default/memory.md` **do mara**. Sincronize esse arquivo a partir do celular
  da mãe (Syncthing ou `rsync` por Tailscale, só no sentido celular → mara);
- no canal de voz o EVA **não tem shell nem acesso a arquivos** (só leitura de memória, hora e busca na web), então
  não grava nada na memória do mara;
- o mara precisa alcançar o LLM. O opengate daqui escuta só em `127.0.0.1:2211`. Opções: rodar um opengate
  no mara, ou escutar no IP Tailscale desta máquina (rede privada, **nunca** na internet) e apontar o `gateway` do
  mara para ele. Não use Funnel no opengate.

## O que o EVA ganhou

Rotas em `internal/server/alexa.go`:

- `POST /api/alexa/chat` com `{"text": "...", "session_id": "..."}` devolve `{"reply": "...", "pending": false}`.
- `GET /api/alexa/result?session_id=...` busca a resposta de uma conversa que ficou pendente.

Detalhes:

- Autenticação `Authorization: Bearer <token>`, comparação em tempo constante. O token vem de `EVA_ALEXA_TOKEN` ou de
  `"alexa_token"` em `~/.eva/config.json`. Sem token, ou com menos de 24 caracteres, as rotas respondem 503.
- Texto até 500 caracteres, corpo até 8 KB, `session_id` filtrado para `[A-Za-z0-9._:-]`.
- Mesmo agente do EVA (gateway, modelo e chave de `~/.eva/config.json`; memória padrão). Um bloco extra no
  prompt pede voz: até 3 frases curtas, sem markdown, e as regras de saúde (nunca mexer em dose, tontura forte,
  fala enrolada, dor no peito, queda ou sangramento: avisar o Júnior e, se grave, ligar 192).
- A resposta passa por `cleanForVoice` (sem markdown, links, emojis, máx. 600 caracteres).
- Se o LLM demorar mais que `wait_ms` (padrão 6 s, máx. 7 s), a rota devolve `pending: true`, o trabalho continua
  em segundo plano e a skill busca depois em `/api/alexa/result`.
- `EVA_ALEXA_ADDR=127.0.0.1:11314` abre um listener extra **só com essas duas rotas**. É ele que deve ir para a
  internet. A Web UI (terminal, arquivos, configuração) nunca deve ser exposta.

## O que o dono precisa fazer

É preciso ter **um Echo** (ou outro aparelho com Alexa) na casa da mãe, ligado ao Wi-Fi e à conta Amazon
que será usada para o teste. Skill em modo desenvolvimento só roda em aparelhos da mesma conta do desenvolvedor.
Se a conta da mãe for outra, use a conta de desenvolvedor dela, ou convide-a como testadora (Console → aba Distribution/Teste).

### 1. Preparar o EVA no mara

```bash
# token forte (guarde, vai para a skill também)
openssl rand -hex 32

# no mara, na unidade do serviço do EVA (ex.: systemctl edit eva):
[Service]
Environment=EVA_ALEXA_TOKEN=<token>
Environment=EVA_ALEXA_ADDR=127.0.0.1:11314

curl -s -X POST http://127.0.0.1:11314/api/alexa/chat \
  -H "Authorization: Bearer <token>" -H 'Content-Type: application/json' \
  -d '{"text":"bom dia","session_id":"teste"}'
```

Sem o token a resposta deve ser 401. Ajuste também `~/.eva/default/memory.md` do mara com a persona
e a rotina da mamãe (copie a seção de regras do `spec-eva-cuidado-mamae.md`).

### 2. Expor com segurança (Tailscale Funnel)

No painel admin do Tailscale, ative HTTPS e Funnel para o mara (`nodeAttrs` com `funnel`). No mara:

```bash
tailscale funnel --bg 11314     # publica https://mara.<tailnet>.ts.net -> 127.0.0.1:11314
tailscale funnel status
```

Teste de fora da Tailscale (por exemplo, celular no 4G):

- `https://mara.<tailnet>.ts.net/api/alexa/chat` sem token deve dar 401;
- `https://mara.<tailnet>.ts.net/` deve dar 404 (a Web UI não está ali).

Alternativa: Cloudflare Tunnel ou ngrok apontando para `127.0.0.1:11314` (exige conta; aponte só para essa porta).
Para desligar: `tailscale funnel reset`. Para trocar o token: mude `EVA_ALEXA_TOKEN`, reinicie o EVA e atualize a skill.

### 3. Criar a skill no console da Amazon

1. Entre em <https://developer.amazon.com/alexa/console/ask> com a conta Amazon do Echo (cria a conta de desenvolvedor, grátis).
2. **Create Skill** → nome `Eva`, locale **Portuguese (BR)**, tipo **Custom**, hosting **Alexa-hosted (Node.js)**,
   região padrão. Template **Start from scratch**.
3. Aba **Build** → **JSON Editor** → cole o conteúdo de `alexa/skill-package/interactionModels/custom/pt-BR.json`
   → **Save** → **Build Skill**. (Invocation Name `eva`; mude no JSON se a Alexa confundir.)
4. Aba **Code** (editor): substitua `index.js`, `package.json` e crie `config.js`, `prefixes.js`, `speech.js`,
   `eva-client.js`, `reminders.js` com os arquivos de `alexa/lambda/`. Crie `secrets.js` a partir de `secrets.example.js` com a
   URL do Funnel e o token. Ajuste `NOME`, `PROSODY` e `LEMBRETES` em `config.js`. **Save** → **Deploy**.
   (A pasta de testes `lambda/test` não precisa ser colada.)
5. Em **Build → Permissions**, ative **Reminders**.
6. Aba **Test** → "Development". Digite ou fale `abrir eva`.

### 4. Ligar no Echo da mãe

Com o Echo na mesma conta Amazon, a skill em desenvolvimento já funciona nele. Diga **"Alexa, abrir eva"** ou
**"Alexa, fala com a eva"**.

No app Alexa, para ela: **Mais → Configurações → Configurações da conta → Modo de conversa continuada**
(Follow-Up Mode) e volume do Echo mais alto. A skill já fala devagar e em volume alto (SSML), mas o volume
máximo é o do aparelho. Posicione o Echo do lado direito dela.

### 5. Lembretes de remédio

Na skill, diga **"configurar lembretes"**. Na primeira vez a Alexa manda um cartão para o app Alexa pedindo
a permissão de Lembretes (aceite). Diga o comando de novo e a skill cria lembretes diários nos horários de `LEMBRETES`
em `config.js`. Os lembretes são fixos e genéricos; a planilha de remédios continua sendo a fonte da verdade.
Para refazer, apague os antigos no app Alexa (Lembretes) antes, senão duplica.

## Limitações

- **Frase de abertura obrigatória.** Skill personalizada precisa de "Alexa, abrir eva" ou "fala com a eva". Depois disso a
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
- Memória: a conversa por voz fica na memória em processo do mara (some ao reiniciar); o Júnior não a vê no celular dela.
- Segurança: quem tiver o token manda texto ao EVA (que gasta LLM). Guarde o token só em `secrets.js` e no serviço
  do mara. `secrets.js` fica no repositório privado da skill dentro da conta Amazon.

## Testes

```bash
go test ./internal/server/ -run Alexa      # endpoint
cd alexa/lambda && npm install && npm test  # skill (Node 18+)
node alexa/scripts/build-model.js          # regenera o modelo pt-BR
```
