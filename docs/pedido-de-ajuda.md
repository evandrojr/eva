# Pedido de ajuda da dona Zete ao Júnior (Matrix/Element)

Dia 1. Fluxo determinístico: palavras-chave decidem o nível, o LLM não participa.

## O que ela diz (depois de "Oi Eva")

| Nível | Frases | O que o EVA faz |
|---|---|---|
| RECADO | "fala com meu filho ...", "manda um recado pro Júnior ..." | Repete o recado e pergunta "Posso mandar?". Envia só com "sim" ou "pode mandar". "Não, deixa" cancela. |
| AJUDA | "me liga", "preciso de ajuda", "não estou bem" | Envia na hora e diz "Já avisei seu filho". Sem resposta em 5 min, chama o Júnior. |
| EMERGÊNCIA | "socorro", "caí", "estou passando mal", "dor no peito", "não consigo levantar" | Envia na hora, diz "Já avisei seu filho" e chama o Júnior pelo Element. |

Emergência vence qualquer outro nível, mesmo dentro de um recado. Qualquer outra fala vai para o agente.

## O que o Júnior recebe

Numa sala direta (DM) criada pelo bot: mensagem em texto puro com nível, transcrição, hora, bateria e aparelho, mais o áudio dela (só o trecho depois de "Oi Eva", WAV) como m.audio. Na emergência, e na ajuda sem resposta em 5 min, o bot manda `m.call.invite` com uma oferta SDP. Sem atendimento em 60 s ele manda `m.call.hangup` e o celular dela faz `termux-sms-send` e `termux-telephony-call` para `recipient_phone`.

Sem internet ou sem Matrix, a emergência vai direto para SMS + ligação do celular. O 192 não é acionado no dia 1 (`emergency_192` é ignorado).

Quando o Júnior escreve na sala, o EVA toca um bipe, diz "Recado do Júnior:" e lê a mensagem (termux-tts-speak, volume mínimo 80%). Escrever na sala também cancela a escalada da AJUDA e da chamada. O mesmo pedido em até 2 minutos não sai duplicado.

Log: `~/.eva/help_log.json` (permissão 600). API local: `GET /help/status`, `GET /help/log`, `POST /help/test` (manda só uma mensagem de teste, sem chamar nem ligar).

## Criar a conta do bot (o dono faz; o EVA não cria contas)

1. Abra https://app.element.io (ou o Element) em uma janela anônima e crie a conta, por exemplo `eva-zete` em matrix.org. ID final: `@eva-zete:matrix.org`.
2. Pegue o token: no Element, Configurações > Ajuda e sobre > Avançado > Token de acesso. Copie e não saia da sessão pelo botão "Sair" (isso invalida o token). Alternativa: coloque `password` no lugar de `access_token` e o EVA faz o login, grava o token e apaga a senha do arquivo.
3. No celular dela (Termux) e/ou no notebook:
   ```
   mkdir -p ~/.eva
   cp docs/matrix.json.example ~/.eva/matrix.json   # ou crie o arquivo à mão
   chmod 600 ~/.eva/matrix.json
   nano ~/.eva/matrix.json
   ```
   Preencha `access_token` (ou `password`) e `recipient_phone` (número do Júnior com +55 e DDD; não há valor padrão). Mantenha `emergency_192` como `false`.
4. O EVA relê o arquivo sozinho (até 30 s). Confira: `curl -sk https://localhost:11333/help/status` deve mostrar `"matrix_ready": true`.
5. Teste: `curl -sk -X POST https://localhost:11333/help/test`. O bot cria a sala e convida o Júnior. Ele aceita o convite no Element.
6. Peça a ele para escrever uma resposta na sala e confira que o aparelho fala "Recado do Júnior: ...".

Campos opcionais: `ajuda_escalate_sec` (300), `call_timeout_sec` (60), `dedupe_sec` (120), `disabled` (true desliga tudo).

## Limites conhecidos do dia 1

- O Element X (Android e iOS) ignora chamadas antigas (`m.call.invite`); só tocam no Element clássico (app "Element" antigo) e no Element Web/Desktop. Se o Júnior usar o Element X, a chamada não toca, e a reserva do celular entra após 60 s. Tocar no Element X exige o evento de notificação do MatrixRTC (dia 2).
- A oferta SDP é válida, mas não há mídia: ao atender, a chamada cai logo. Basta para tocar.
- O ouvido segue aberto por 10 s depois do "Posso mandar?", e "Oi Eva, sim" também funciona.
- Sem localização e sem criptografia ponta a ponta (a sala é sem E2EE; o bot não é um cliente cifrado).
