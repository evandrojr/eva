# Localização GPS (/localizacao) e adb por Wi-Fi/Tailscale no A56

## Comando do Telegram

`/localizacao` ou `/loc` (só usuários em `AllowedUsers`; os demais recebem "Acesso negado").
O Eva roda `termux-location` no celular, nesta ordem:

1. GPS (`-p gps -r once`, timeout 30 s)
2. Rede (`-p network -r once`, 15 s)
3. Último local conhecido (`-p passive -r last`, 10 s), marcado como "pode estar desatualizado"

Responde com latitude, longitude, precisão, fonte, horário e link do Google Maps, e envia o pin nativo (`sendLocation`).

Requisitos no celular: `pkg install termux-api`, app **Termux:API** instalado, permissão de Localização concedida a ele (sempre/durante o uso) e GPS ligado.

Para rodar o Eva em outra máquina apontando para o celular (dev/teste):
`EVA_TERMUX_SSH="-i ~/.ssh/id_ed25519 -p 8022 u0_a56@100.64.159.34"`.
Teste real: `EVA_TERMUX_SSH=... go test ./internal/server -run RealDevice -v`.

## adb por Wi-Fi via Tailscale (A56, 100.64.159.34)

Estado verificado: `adb connect 100.64.159.34:5555` conecta e `adb devices` lista
`100.64.159.34:5555  device` (SM-A566E).

`adb tcpip 5555` só funciona com um adb já autorizado, e o Termux não liga a depuração sozinho.
Configuração (uma vez, no celular):

1. Configurações > Opções do desenvolvedor > **Depuração sem fio** ligada.
2. "Parear dispositivo com código" e, no PC: `adb pair 100.64.159.34:<porta_de_pareamento>` (código de 6 dígitos).
3. `adb connect 100.64.159.34:<porta_da_tela_Depuração_sem_fio>` e depois
   `adb -s 100.64.159.34:<porta> tcpip 5555`.

Reconectar:

```
adb connect 100.64.159.34:5555
adb devices
```

Atenção:
- A porta de conexão do Depuração sem fio muda toda vez que ele é religado/reiniciado (no A56 foi a 43323). Outras portas altas abertas, como a 43799, são outro serviço: conectar nelas deixa o aparelho `offline`. Use a porta mostrada na tela de Depuração sem fio.
- O `tcpip 5555` se perde ao reiniciar o celular. Depois do reboot, refaça o passo 3 (`adb connect` na porta nova, depois `adb tcpip 5555`).
- `offline`/`unauthorized`: refaça o pareamento (passo 2) e aceite o prompt no celular.
