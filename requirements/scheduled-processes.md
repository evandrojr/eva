# Processos Agendados (Scheduler Interno)

## Objetivo
Permitir que Eva execute tarefas automaticamente em horários ou intervalos definidos, sem depender de cron ou systemd timers — já que Eva roda como serviço systemd contínuo.

## Requisitos Funcionais

1. **Agendamento por horário fixo**
   - Executar tarefa em horário específico (ex: "toda segunda 09:00", "todo dia 18:00")
   - Suporte a formato cron-like ou sintaxe simplificada (ex: `daily@09:00`, `weekly@mon-09:00`)

2. **Agendamento por intervalo**
   - Executar tarefa a cada N minutos/horas (ex: `every 30m`, `every 2h`)

3. **Definição de tarefas**
   - Tarefas armazenadas em `~/.eva/scheduler.json`
   - Cada tarefa contém:
     - `id`: identificador único
     - `name`: nome descritivo
     - `schedule`: expressão de agendamento
     - `task`: texto do prompt a ser enviado para Eva
     - `enabled`: booleano (ativado/desativado)
     - `workspace_id` (opcional): workspace para executar a tarefa
     - `last_run`: timestamp da última execução
     - `next_run`: timestamp da próxima execução

4. **Gerenciamento via Web UI**
   - Listar tarefas agendadas
   - Criar/editar/remover tarefas
   - Ativar/desativar tarefas
   - Ver histórico de execuções (resultado, erro, timestamp)

5. **Notificação de resultados**
   - Resultados de tarefas agendadas enviados para o chat da Web UI
   - Se Telegram estiver configurado, notificar também por Telegram

6. **Execução**
   - Eva verifica a cada 30s se há tarefas a executar
   - Tarefa executa no mesmo processo Eva (sem spawn de novo binário)
   - Usa o mesmo pipeline do chat (envia prompt, recebe resposta, executa tools)

## Requisitos Técnicos

1. **Scheduler em Go**
   - Usar `time.Ticker` para o loop de verificação (30s)
   - Usar `time.AfterFunc` ou goroutines para execução no horário exato
   - Armazenar e carregar `scheduler.json` com mutex para acesso concorrente
   - Calcular `next_run` após cada execução

2. **Parsing de schedule**
   - `daily@HH:MM` → executa todo dia no horário
   - `weekly@DDD-HH:MM` → executa toda semana no dia/horário (DDD = mon/tue/wed/thu/fri/sat/sun)
   - `every@N` → executa a cada N minutos (N >= 1)
   - `every@Nh` → executa a cada N horas (N >= 1)

3. **Persistência**
   - Arquivo `~/.eva/scheduler.json`
   - Formato JSON com array de tarefas
   - Atualizar `last_run` e `next_run` após cada execução
   - Histórico opcional em `~/.eva/scheduler_history.json` (últimas 100 execuções)

4. **Integração**
   - Web UI: nova aba "Agendamento" ou seção nas configurações
   - API: endpoints REST para CRUD de tarefas (`/scheduler/...`)
   - Telegram: comandos `/schedule list`, `/schedule add`, `/schedule remove`

5. **Segurança**
   - Tarefas herdam as permissões da sessão principal (PermRead, PermExec, etc.)
   - Não permitir agendar tarefas que violem as regras do harness de segurança
   - Timeout máximo por tarefa (30 min) para evitar execução infinita

6. **Tratamento de erros**
   - Se tarefa falhar, logar erro e notificar no chat
   - Se tarefa estourar timeout, cancelar e logar
   - Não bloquear o scheduler principal se uma tarefa individual falhar

## Arquivos a serem criados/modificados

1. `internal/agent/scheduler.go` — Novo: loop do scheduler, parsing, execução
2. `internal/agent/executor.go` — Modificar: iniciar scheduler no `Execute()` ou `New()`
3. `internal/server/web.go` — Modificar: adicionar endpoints REST `/scheduler/...`
4. `internal/server/scheduler.go` — Novo (ou no web.go): handlers HTTP das tarefas
5. `web/index.html` — Modificar: UI para gerenciar tarefas
6. `README.md` — Documentar nova funcionalidade

## Critérios de Aceitação

1. **AC1** — Agendar tarefa `daily@09:00` com prompt "bom dia" executa todo dia às 09:00
2. **AC2** — Agendar tarefa `every@30` executa a cada 30 minutos
3. **AC3** — Tarefa desabilitada (`enabled: false`) não executa
4. **AC4** — Remover tarefa para de executar permanentemente
5. **AC5** — Resultado da tarefa aparece no chat da Web UI
6. **AC6** — Após reiniciar Eva, tarefas são carregadas do scheduler.json e continuam agendadas
7. **AC7** — Histórico mostra as últimas 10 execuções com timestamp e resultado
8. **AC8** — Tarefa com timeout de 30 min é cancelada automaticamente
9. **AC9** — Scheduler continua rodando mesmo se uma tarefa individual paniquar
