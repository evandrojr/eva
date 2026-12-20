# Pedido de ajuda da dona Zete ao Júnior (Telegram + ligação do celular)

Fluxo determinístico: palavras-chave decidem o nível, o LLM não participa. O canal é o Telegram do EVA (`@EvaMaraBot`) mais a ligação comum do celular dela. Matrix é opcional.

## O que ela diz (depois de "Oi Eva")

| Nível | Frases | O que o EVA faz |
|---|---|---|
| RECADO | "fala com meu filho ...", "manda um recado pro Júnior ..." | Repete o recado e pergunta "Posso mandar?". Envia só com "sim" ou "pode mandar". Só Telegram, sem ligação. |
| AJUDA | "me liga", "preciso de ajuda", "não estou bem" | Telegram na hora e "Já avisei seu filho". Sem resposta em 5 min, liga para o Júnior. |
| EMERGÊNCIA | "socorro", "caí", "estou passando mal", "dor no peito", "não consigo levantar" | Telegram na hora e, em seguida, liga para o Júnior. |

Emergência vence qualquer outro nível, mesmo dentro de um recado. Qualquer outra fala vai para o agente.

## O que o Júnior recebe

No Telegram (texto puro): nível, transcrição, hora, bateria e aparelho, mais o áudio dela como mensagem de voz (ogg/opus, gerado com `ffmpeg` ou `opusenc`; sem eles vai como arquivo WAV). A ligação é `termux-telephony-call` para `recipient_phone`.

Sem internet (Telegram falhou): SMS (`termux-sms-send`) com a transcrição. AJUDA e EMERGÊNCIA também ligam na hora. RECADO só manda SMS.

O 192 não é acionado no dia 1 (`emergency_192` é ignorado).

## Resposta do Júnior

Enquanto há pedido aberto (enviado há menos de 30 min), o que o Júnior escrever ou gravar para o bot é lido pelo EVA: bipe, "Recado do Júnior:" e o texto. Áudio é transcrito antes (ffmpeg + Voxtype). A resposta cancela a escalada. Comandos (`/fale`, `/volume`...) e outros usuários não contam. Sem pedido aberto, o bot funciona como sempre.

## Configuração

`~/.eva/help.json` (permissão 600):

```json
{
  "recipient_phone": "+5571982864766",
  "device_name": "A56 da dona Zete",
  "ajuda_escalate_sec": 300,
  "dedupe_sec": 120
}
```

- `telegram_chat_id` (opcional): chat do Júnior. Padrão: primeiro de `allowed_users` do `~/.eva/telegram.json`.
- `disabled: true` desliga tudo. O número não tem valor padrão no código.
- `~/.eva/matrix.json` (opcional, veja `docs/matrix.json.example`): se existir e estiver pronto, o texto e o áudio também vão para a sala Matrix e respostas de texto lá também valem. Não existir não é erro.

## API local

- `GET /help/status`, `GET /help/log`.
- `POST /help/test?level=recado|ajuda|emergencia` (padrão `recado`) roda o fluxo real com a frase "teste do EVA, pode ignorar". AJUDA liga após a espera e EMERGÊNCIA liga na hora.

Log: `~/.eva/help_log.json` (permissão 600). O mesmo pedido em até 2 minutos não sai duplicado.

## Limites

- O ouvido segue aberto por 10 s depois do "Posso mandar?", e "Oi Eva, sim" também funciona.
- Sem localização. O Telegram do bot não é cifrado ponta a ponta.
