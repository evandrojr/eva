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

`adb tcpip 5555` só funciona com um adb já autorizado (USB ou pareado), e o Termux não tem
permissão para ligar a depuração sozinho. Passo único, no celular:

1. Configurações > Opções do desenvolvedor > **Depuração sem fio** ligada.
2. Tocar em "Parear dispositivo com código" e, no PC:
   `adb pair 100.64.159.34:<porta_de_pareamento>` (digitar o código de 6 dígitos).
3. Com o PC autorizado, fixar a porta 5555 (sobrevive até reiniciar o celular):
   `adb connect 100.64.159.34:<porta_da_tela_depuração_sem_fio>` e depois
   `adb -s 100.64.159.34:<porta> tcpip 5555`.

Reconectar depois:

```
adb connect 100.64.159.34:5555
adb devices
```

Se der "Connection refused": o celular reiniciou (a 5555 some). Refaça o passo 3 (a porta da tela
de Depuração sem fio muda a cada vez que ela é religada; descubra com `nmap -p 30000-45000 100.64.159.34`).
Se aparecer `offline`/`unauthorized`: refaça o pareamento (passo 2) e aceite o prompt no celular.
