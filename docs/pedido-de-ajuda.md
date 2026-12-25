# Pedido de ajuda da dona Zete ao Júnior (Telegram + ligação do celular)

Fluxo determinístico: palavras-chave decidem o nível, o LLM não participa. O canal é o Telegram do EVA (`@EvaMaraBot`) mais a ligação comum do celular dela. Matrix é opcional para a mensagem, mas é o caminho da chamada 1:1: na EMERGÊNCIA e na AJUDA sem resposta o bot manda `m.call.invite`; se não atender em 60 s, usa a ligação e o SMS do celular.

## O que ela diz (depois de "Oi Eva")

| Nível | Frases | O que o EVA faz |
|---|---|---|
| RECADO | "fala com meu filho ...", "manda um recado pro Júnior ..." | Repete o recado e pergunta "Posso mandar?". Envia só com "sim" ou "pode mandar". Só Telegram, sem ligação. |
| AJUDA | "me ajuda", "me ajudem", "me liga", "preciso de ajuda", "não estou bem" | Telegram na hora (texto, áudio e localização) e resposta calma com o SAMU 192. Sem resposta em 5 min, liga para os contatos. |
| EMERGÊNCIA | "socorro", "me socorre", "caí", "estou caída", "estou passando mal", "dor no peito", "não consigo levantar", "chama o SAMU" | Telegram na hora (texto, áudio e localização), resposta calma com o SAMU 192 e, em seguida, liga para os contatos. |

"me ajuda a/com ..." (tarefa: "me ajuda a ligar a TV") e "me ajuda" em frase longa não alertam. Sem pedir confirmação. O mesmo vale escrito no chat do EVA (só AJUDA e EMERGÊNCIA).

Resposta falada: "Calma, dona Zete, estou aqui com a senhora. Já avisei seu filho agora mesmo. Se for algo grave, ligue para o SAMU, um nove dois."

Cooldown: um segundo alerta do mesmo nível em menos de 60 s (ou a mesma fala em menos de `dedupe_sec`) não é reenviado; ela ouve a mesma resposta.

Emergência vence qualquer outro nível, mesmo dentro de um recado. Qualquer outra fala vai para o agente.

## O que o Júnior recebe

No Telegram (texto puro): nível, transcrição, hora (fuso do Android), bateria e aparelho, mais o áudio dela como mensagem de voz (ogg/opus, gerado com `ffmpeg` ou `opusenc`; sem eles vai como arquivo WAV). Em AJUDA e EMERGÊNCIA vem depois a localização (mesmo código do `/loc`: texto com link do mapa e pin nativo); se o GPS falhar em 90 s, uma mensagem diz que não achou.

## Ligações para os contatos

Na EMERGÊNCIA (e na AJUDA sem resposta), depois do Telegram, o celular liga com `termux-telephony-call`, um contato por vez, na ordem de `emergency_contacts` do help.json. Cada ligação é avisada no Telegram ("liguei para Evandro (…4766): não atendeu. Ligando para o próximo."). Para no primeiro que atende ou se o Júnior responder o pedido no Telegram. Contato com `"pending": true` é pulado (número a confirmar). Sem `emergency_contacts`, liga só para `recipient_phone`.

O Termux:API não desliga a ligação, não liga o viva-voz e não sabe ao vivo se atenderam. Por isso o EVA espera a ligação terminar e lê o registro de chamadas (`termux-call-log`, permissão READ_CALL_LOG do Termux:API): duração > 0 = atendeu, 0 = não atendeu e vai para o próximo. A não atendida termina quando a operadora desiste (em geral 30 a 60 s). Caixa postal conta como atendida. Ligação ainda em curso depois de 3 min conta como atendida. Viva-voz: não há como ligar pelo Termux.

Sem internet (Telegram falhou): SMS (`termux-sms-send`) com a transcrição. AJUDA e EMERGÊNCIA também ligam na hora. RECADO só manda SMS.

O 192 não é acionado no dia 1 (`emergency_192` é ignorado).

## Chamada 1:1 no Matrix (dia 1)

Depois de enviar a mensagem, o bot manda `m.call.invite` com uma oferta SDP válida na sala DM com o Júnior. Na EMERGÊNCIA a chamada começa na hora; na AJUDA, depois de 5 minutos sem resposta. Se o Júnior atende (`m.call.answer`), o log fica `chamada_atendida` e não usa a reserva. Se não atender em 60 s (`call_timeout_sec`), o bot manda `m.call.hangup` (reason `timeout`) e usa a reserva: `termux-telephony-call` para `recipient_phone` e `termux-sms-send` com a transcrição, a bateria e o aparelho.

Se não houver Matrix configurado ou o Matrix cair, a reserva é ligação + SMS na hora. O 192 não é acionado.

## Resposta do Júnior

Enquanto há pedido aberto (enviado há menos de 30 min), o que o Júnior escrever ou gravar para o bot é lido pelo EVA: bipe, "Recado do Júnior:" e o texto. Áudio é transcrito antes (ffmpeg + Voxtype). A resposta cancela a escalada. Comandos (`/fale`, `/volume`...) e outros usuários não contam. Sem pedido aberto, o bot funciona como sempre.

## Configuração

`~/.eva/matrix.json` (permissão 600; é aqui que ficam a conta do bot, o Júnior e o número para a reserva):

```json
{
  "homeserver": "https://matrix.org",
  "user_id": "@eva-zete:matrix.org",
  "access_token": "COLE_O_TOKEN_AQUI",
  "recipient": "@evandrojr-5acfc379d73408ce4f9570f3:gitter.im",
  "recipient_phone": "+55DDDNUMERO_DO_JUNIOR",
  "device_name": "A56 da dona Zete",
  "emergency_192": false
}
```

`~/.eva/help.json` (opcional, permissão 600): tempos, aparelho e chat do Telegram do Júnior. O `recipient_phone` fica no matrix.json; o help.json não precisa ter.

```json
{
  "device_name": "A56 da dona Zete",
  "recipient_phone": "+55DDDNUMERO_DO_JUNIOR",
  "ajuda_escalate_sec": 300,
  "dedupe_sec": 120,
  "emergency_contacts": [
    {"name": "Evandro", "phone": "+55DDDNUMERO"},
    {"name": "Outra pessoa", "phone": "+55DDDNUMERO", "pending": true}
  ]
}
```

- `telegram_chat_id` (opcional no help.json): chat do Júnior. Padrão: primeiro de `allowed_users` do `~/.eva/telegram.json`.
- `telegram_token` (opcional no help.json): token usado só para mandar o alerta, sem ligar o bot. É para o notebook usar o mesmo bot do celular sem disputar o `getUpdates` (no notebook não há `telegram.json`; `telegram_chat_id` é obrigatório nesse caso). As respostas do Júnior chegam no celular, não no notebook.
- Aparelho sem `termux-telephony-call` (notebook): o alerta diz "este aparelho não faz ligações. Ligue você para ela." Sem `termux-location`: uma mensagem diz que não há GPS.
- `disabled: true` desliga tudo. O número não tem valor padrão no código.
- `~/.eva/matrix.json` é obrigatório para a chamada 1:1; sem ele o EVA usa só Telegram e a reserva do celular. Se existir e estiver pronto, o texto e o áudio também vão para a sala Matrix e respostas de texto lá também valem. Não existir não é erro para o Telegram.

## Conta do bot (dono)

1. Criar uma conta no matrix.org (por exemplo `@eva-zete:matrix.org`), aceitando os termos.
2. Copiar o access token: Element > Configurações > Ajuda e sobre > Avançado > Access token. Em vez do token, dá para colocar `password` no matrix.json: o EVA faz o login, grava o token e apaga a senha do arquivo.
3. Preencher `homeserver`, `user_id`, `recipient` (o Júnior), `recipient_phone` (número do Júnior, sem valor inventado) e `device_name`; `chmod 600 ~/.eva/matrix.json`.
4. Conferir com `curl -sk https://localhost:11333/help/status`, que deve mostrar `matrix_ready: true`.
5. Testar com `curl -sk -X POST https://localhost:11333/help/test?level=recado`: manda só uma mensagem, sem chamar nem ligar. AJUDA e EMERGÊNCIA usam o fluxo real (a emergência liga o celular do Júnior após 60 s sem atendimento); use com cuidado.

## Limitações

- A chamada é só para tocar: o SDP é válido, mas não há mídia; ao atender, a chamada cai. Áudio ao vivo fica para o dia 2.
- Element X ignora `m.call.invite`; só Element clássico/Web tocam. Se o Júnior usa Element X, a reserva do celular entra depois de 60 s. Para tocar no Element X é preciso o evento de notificação MatrixRTC (dia 2).
- O homeserver gitter.im é SSO-only e com registro desligado: o bot não pode ser conta gitter.im, mas pode convidar o Júnior de uma conta matrix.org. Confirme com ele que a conta recebe convite, mensagem e chamada 1:1 no Element; se não, crie uma conta matrix.org para ele.

## API local

- `GET /help/status`, `GET /help/log`.
- `POST /help/test?level=recado|ajuda|emergencia` (padrão `recado`) roda o fluxo real com a frase "teste do EVA, pode ignorar". AJUDA liga após a espera e EMERGÊNCIA liga na hora.

Log: `~/.eva/help_log.json` (permissão 600). O mesmo pedido em até 2 minutos não sai duplicado.

## Limites

- O ouvido segue aberto por 10 s depois do "Posso mandar?", e "Oi Eva, sim" também funciona.
- Sem localização. O Telegram do bot não é cifrado ponta a ponta.
