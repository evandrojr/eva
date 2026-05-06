# Requisitos para implementação HTTPS no Eva

## Objetivo
Implementar suporte a HTTPS com certificado autoassinado para permitir o uso de microfone na interface web.

## Requisitos Funcionais

1. **Geração de certificado autoassinado**
   - O sistema deve gerar automaticamente um certificado SSL autoassinado na primeira execução
   - O certificado deve ser salvo em `~/.eva/ssl/cert.pem` e `~/.eva/ssl/key.pem`
   - O certificado deve ter validade de 365 dias
   - Deve suportar conexões localhost e IP local

2. **Servidor HTTPS**
   - Adicionar opção `-https` para ativar HTTPS
   - Manter compatibilidade com HTTP (porta padrão 11313)
   - HTTPS deve usar porta padrão 11333 (ou configurável via `-https-port`)
   - O servidor deve aceitar tanto HTTP quanto HTTPS simultaneamente (opcional)

3. **Configuração**
   - Adicionar flag `-https` para ativar HTTPS
   - Adicionar flag `-https-port` para configurar porta HTTPS (padrão: 11333)
   - Certificados devem ser gerados automaticamente se não existirem

4. **Interface Web**
   - Detectar se está rodando em HTTPS
   - Usar WSS (WebSocket Secure) quando em HTTPS
   - Manter compatibilidade com HTTP/WS

## Requisitos Técnicos

1. **Bibliotecas Go**
   - Usar `crypto/tls` (já importado)
   - Usar `crypto/x509` para geração de certificado
   - Usar `crypto/rsa` para chave privada
   - Usar `crypto/rand` para geração aleatória

2. **Segurança**
   - Certificado autoassinado para desenvolvimento/local
   - Chave RSA de 2048 bits (mínimo)
   - TLS 1.2 ou superior

3. **Compatibilidade**
   - Navegadores modernos (Chrome, Firefox, Edge)
   - Microfone deve funcionar em HTTPS (requisito de segurança do navegador)
   - WebSocket seguro (WSS) para comunicação em tempo real

## Critérios de Aceitação

1. Ao executar `eva -https`, o servidor deve:
   - Gerar certificados autoassinados se não existirem
   - Iniciar servidor HTTPS na porta configurada
   - Exibir URL de acesso HTTPS no log

2. Acesso via `https://localhost:11333` deve funcionar (com aviso de certificado não confiável)

3. Microfone deve funcionar na interface web quando acessado via HTTPS

4. WebSocket deve usar WSS automaticamente quando em HTTPS

## Arquivos a serem modificados

1. `internal/server/config.go` - Adicionar flags de configuração HTTPS
2. `internal/server/web.go` - Implementar geração de certificado e servidor HTTPS
3. `web/index.html` - Atualizar detecção de protocolo para WebSocket
4. `README.md` - Documentar nova funcionalidade
