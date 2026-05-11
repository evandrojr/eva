# Development Workflow

## Hot Reload (air)

O projeto usa [air](https://github.com/air-verse/air) para live-reload.
O arquivo `.air.toml` configura o watch de arquivos `.go`, `.html`, `.tpl`, `.tmpl`.

**Não faça deploy manual.** O `air` já monitora alterações, compila e reinicia o serviço automaticamente.

Comando para iniciar o watcher:
```
air
```

O que `air` faz quando detecta uma mudança:
1. `sudo systemctl stop eva`
2. `go build -o eva .`
3. `sudo cp eva /usr/local/bin/eva`
4. `sudo systemctl start eva`

Se o `air` não estiver rodando, execute `make dev-reload` no terminal.

## Porta

O servidor roda em `https://localhost:11333` (com HTTPS auto-assinado).
