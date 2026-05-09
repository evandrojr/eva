# Requisitos para Execução de Ações no Browser

## Objetivo
Permitir que Eva execute ações interativas no browser (navegar, clicar, digitar, extrair dados, capturar screenshot) usando chromedp, expandindo as capacidades atuais que se limitam a busca e fetch de páginas.

## Requisitos Funcionais

1. **Navegação**
   - Navegar para qualquer URL
   - Suporte a navegação com timeout configurável
   - Esperar por elemento específico ficar visível/presente no DOM

2. **Ações em Elementos**
   - Clicar em elementos (botões, links) via seletor CSS, XPath ou texto visível
   - Digitar texto em campos de input/textarea
   - Selecionar opções em elementos `<select>`
   - Enviar formulários
   - Clicar em coordenadas específicas da página

3. **Extração de Dados**
   - Extrair texto de um ou mais elementos via seletor CSS
   - Extrair atributos (href, src, value, etc.) de elementos
   - Extrair o HTML completo de um elemento ou da página
   - Avaliar JavaScript arbitrário na página e retornar resultado

4. **Captura de Tela (Screenshot)**
   - Capturar screenshot da página inteira (full page)
   - Capturar screenshot de viewport apenas
   - Capturar screenshot de um elemento específico
   - Salvar screenshot em arquivo no workspace

5. **Gerenciamento de Navegador**
   - Abrir múltiplas abas/janelas
   - Alternar entre abas
   - Fechar aba atual
   - Aguardar um tempo fixo (sleep)
   - Aguardar navegação completar
   - Aguardar elemento sumir do DOM

6. **Cookies e Storage**
   - Listar cookies do domínio atual
   - Definir cookies antes de navegar
   - Limpar cookies
   - Acessar localStorage/sessionStorage via JavaScript

7. **Interação Avançada (opcional)**
   - Scroll para elemento específico
   - Scroll horizontal/vertical por pixels
   - Hover (passar mouse) sobre elemento
   - Drag and drop
   - Upload de arquivo via input[type=file]
   - Autenticação básica (HTTP Basic Auth)

## Ferramentas (Tools)

### 1. `browser_navigate`
Navega para uma URL e aguarda a página carregar.
| Parâmetro | Tipo | Obrigatório | Descrição |
|-----------|------|-------------|-----------|
| url | string | sim | URL completa para navegar |
| wait_selector | string | não | Seletor CSS para aguardar antes de retornar |
| timeout_ms | int | não | Timeout em ms (padrão: 30000) |

### 2. `browser_click`
Clica em um elemento na página.
| Parâmetro | Tipo | Obrigatório | Descrição |
|-----------|------|-------------|-----------|
| selector | string | sim | Seletor CSS do elemento |
| index | int | não | Índice se houver múltiplos matches (0-based) |

### 3. `browser_type`
Digita texto em um campo de input.
| Parâmetro | Tipo | Obrigatório | Descrição |
|-----------|------|-------------|-----------|
| selector | string | sim | Seletor CSS do elemento |
| text | string | sim | Texto a digitar |
| clear_first | bool | não | Limpar campo antes de digitar (padrão: true) |
| index | int | não | Índice se houver múltiplos matches |

### 4. `browser_extract`
Extrai texto ou atributos de elementos.
| Parâmetro | Tipo | Obrigatório | Descrição |
|-----------|------|-------------|-----------|
| selector | string | sim | Seletor CSS dos elementos |
| attribute | string | não | Atributo a extrair (ex: href, src). Se omitido, extrai texto |
| index | int | não | Índice específico (-1 = todos) |

### 5. `browser_html`
Retorna o HTML completo ou de um elemento.
| Parâmetro | Tipo | Obrigatório | Descrição |
|-----------|------|-------------|-----------|
| selector | string | não | Seletor CSS. Se omitido, retorna HTML completo da página |
| outer | bool | não | Se true, retorna outerHTML (padrão: true) |

### 6. `browser_evaluate`
Executa JavaScript arbitrário na página.
| Parâmetro | Tipo | Obrigatório | Descrição |
|-----------|------|-------------|-----------|
| expression | string | sim | Código JavaScript a executar |
| async | bool | não | Aguardar Promise resolver (padrão: false) |

### 7. `browser_screenshot`
Captura screenshot da página ou de um elemento.
| Parâmetro | Tipo | Obrigatório | Descrição |
|-----------|------|-------------|-----------|
| selector | string | não | Seletor CSS. Se omitido, captura viewport |
| full_page | bool | não | Capturar página inteira (padrão: false) |
| path | string | não | Caminho para salvar. Se omitido, retorna base64 |

### 8. `browser_select`
Seleciona opção em elemento `<select>`.
| Parâmetro | Tipo | Obrigatório | Descrição |
|-----------|------|-------------|-----------|
| selector | string | sim | Seletor CSS do elemento select |
| value | string | não | Valor da opção a selecionar |
| label | string | não | Texto visível da opção a selecionar |
| index | int | não | Índice da opção |

### 9. `browser_wait`
Aguarda por uma condição na página.
| Parâmetro | Tipo | Obrigatório | Descrição |
|-----------|------|-------------|-----------|
| selector | string | não | Aguardar elemento aparecer |
| timeout_ms | int | não | Timeout em ms (padrão: 10000) |
| sleep_ms | int | não | Aguardar tempo fixo (alternativa ao selector) |
| hidden | bool | não | Aguardar elemento desaparecer |

### 10. `browser_tab`
Gerencia múltiplas abas.
| Parâmetro | Tipo | Obrigatório | Descrição |
|-----------|------|-------------|-----------|
| action | string | sim | "list", "switch", "close", "new" |
| index | int | não | Índice da aba (para switch/close) |
| url | string | não | URL para nova aba |

### 11. `browser_cookies`
Gerencia cookies.
| Parâmetro | Tipo | Obrigatório | Descrição |
|-----------|------|-------------|-----------|
| action | string | sim | "list", "clear" |
| name | string | não | Nome do cookie (para ações específicas futuras) |

### 12. `browser_scroll`
Rola a página.
| Parâmetro | Tipo | Obrigatório | Descrição |
|-----------|------|-------------|-----------|
| selector | string | não | Rolar até elemento ficar visível |
| x | int | não | Scroll horizontal em pixels |
| y | int | não | Scroll vertical em pixels |

## Requisitos Técnicos

1. **Reutilizar infraestrutura chromedp existente**
   - Aproveitar as funções `doWebSearch()` e `fetchWithBrowser()` como referência
   - Reutilizar a lógica de detecção de binários do browser
   - Manter contexto headless como padrão, mas permitir modo headful via configuração

2. **Gerenciamento de contexto do browser**
   - Criar um contexto de browser persistente por sessão (não criar/fechar a cada ação)
   - Manter o browser aberto para múltiplas ações sequenciais
   - Fechar o browser ao final da sessão ou após timeout de inatividade
   - Suportar reconexão se o browser fechar inesperadamente

3. **Timeout e resiliência**
   - Timeout configurável por ação (padrão 30s)
   - Tratamento de erros específicos: elemento não encontrado, timeout, navegação falha
   - Retry automático em caso de falha de rede

4. **Segurança**
   - Bloquear navegação para `file://` por segurança
   - Validar URLs (apenas http/https permitidos)
   - Respeitar flag `PermInternet` para permitir/bloquear acesso
   - Respeitar lista de sites bloqueados no harness de segurança
   - Timeout máximo global para evitar browser zumbi

5. **Performance**
   - Pool de contexto para reuso de browser
   - Limitar número de abas simultâneas (máx 5)
   - Cache de seções de página para evitar re-buscas
   - Modo headless obrigatório em servidores sem display

## Arquivos a serem criados/modificados

1. `internal/agent/browser.go` — Nova implementação com todas as ações do browser
2. `internal/agent/executor.go` — Adicionar definições das novas tools no array `tools` e handlers no `handleResponse`
3. `internal/agent/system_prompt.go` (ou no `buildSystemPrompt`) — Atualizar sistema com descrição das novas capacidades
4. `README.md` — Documentar novas ferramentas de browser

## Critérios de Aceitação

1. **AC1** — Chamar `browser_navigate("https://example.com")` carrega a página e retorna sucesso
2. **AC2** — Chamar `browser_click("button#submit")` clica no botão e aguarda navegação
3. **AC3** — Chamar `browser_type("input#search", "eva agent")` digita o texto no campo
4. **AC4** — Chamar `browser_extract("h1")` retorna o texto do primeiro h1 encontrado
5. **AC5** — Chamar `browser_screenshot()` retorna screenshot em base64
6. **AC6** — Executar 3 ações sequenciais (navegar → clicar → extrair) no mesmo browser
7. **AC7** — Timeout de 5s em `browser_wait` com seletor inexistente retorna erro amigável
8. **AC8** — Bloquear navegação para `file:///etc/passwd` com mensagem de segurança
9. **AC9** — Fechar browser automaticamente após 5 minutos de inatividade
10. **AC10** — `browser_evaluate("document.title")` retorna o título da página
