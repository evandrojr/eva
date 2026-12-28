# Eva — MVP Android (Kotlin + Jetpack Compose)

App nativo Android de cuidador para a Dona Zete (Salvador), **sem IA e sem internet**.
Implementa apenas as funções de cuidado determinísticas combinadas com o repositório
`origin/main` (scripts `lembretes-mae.sh` e `internal/server/*.go`), ignorando as partes
de IA remota da PR #18.

> Este é um **MVP**. Não instale em aparelho real, não faça ligações/SMS reais e não
> use em situação de emergência sem teste. O SAMU 192 é sugerido na fala, mas o app
> **nunca** discar 192 automaticamente.

---

## O que foi implementado

1. **Lembretes de remédio no horário exato**
   - Alarmes exatos (`AlarmManager.setExactAndAllowWhileIdle`) para hoje e amanhã,
     remarcados após reboot (`BOOT_COMPLETED`).
   - Rotina padrão portada do `scripts/lembretes-mae.sh`: 06h, 08h, 12h, 14h e 20h,
     janela de 5 dias a partir de 2026-12-21. **Nenhum lembrete das 21h às 23h**
     (Donaren 21h e Meclin/Hyabak 22h existem na planilha, mas não são lembretes).
   - Fala em pt-BR nativa (TextToSpeech) dizendo o **remédio exato de cada hora**,
     ritmo 0.85, falando “um nove dois” para 192. Nunca pergunta “já tomei”.
   - Registro de disparo (`reminderLogs`) e recuperação de **no máximo um** lembrete
     perdido após reboot (tolerância de 15 min, antes das 21h).

2. **Resumo diário determinístico às 21:30**
   - Conta lembretes enviados, pedidos de ajuda, alertas de bateria/celular parado e
     última localização, usando **apenas registros** (adesão é registrada exclusivamente
     pelo cuidador). Não afirma adesão sem registro explícito. Sem texto gerado por IA.

3. **Localização e relato de localização**
   - GPS/rede via `FusedLocationProvider`-style gateway (última localização conhecida
     como fallback). O SMS de socorro inclui coordenadas e link de mapas.

4. **Botão de socorro grande (sem gatilho de voz)**
   - Sequência de chamadas **Evandro → Ana Paula → Amanda** (por prioridade), pulando
     contatos pendentes/sem número válido. Envia SMS com localização + bateria.
   - Resposta calma falada (“Calma, dona Zete… SAMU, um nove dois”), cooldown de 60 s
     por nível e deduplicação de 120 s (portado de `internal/server/help.go`).
   - **Nunca** disca 192 automaticamente. Contatos padrão nascem `pending` com telefone
     vazio, então nada disca/enviar SMS sem preenchimento no Modo Cuidador.

5. **Alertas de bateria e celular parado**
   - Bateria baixa/crítica com histerese (rearma a 20%), janela de fala configurável.
   - “Celular parado” = **apenas ausência de interação do usuário** (broadcasts de
     screen-on/user-present/user-interaction) durante a janela diária (8–21h). **Não**
     usa acelerômetro e **não** detecta queda.

6. **Modo Cuidador protegido por PIN (4–6 dígitos) com biometria opcional**
   - Edita remédios/horários/janelas, contatos e limites; onboarding guiado com
     explicação de permissões; interface grande em pt-BR para a Dona Zete.

---

## Fora do MVP (explicitamente)

- **Qualquer IA**: nenhum LLM, modelo local, OpenCode/Hermes, ASR/voz para gatilho,
  API de IA, ou endpoint remoto. O app **não tem permissão `INTERNET`**.
- Detecção de queda / acelerômetro (não implementada nem proposta).
- Gatilho de voz/Alexa (Alexa fala lembretes da casa, fora deste app).
- Termux/terminal/scripts/SSH para o usuário.
- Discagem automática do 192; integração com A56, mara, gateway ou qualquer dispositivo externo.
- Sincronização em nuvem, múltiplos usuários, histórico longo, exportação/backup automático
  além do rotação local de backups (2).
- Áudio de chamada real, localização em tempo real contínua (usa última fixa quando indisponível).

---

## Requisitos

- Android 10 (API 29) ou maior (`minSdk 29`), `targetSdk`/`compileSdk 35`.
- JDK 17, Android SDK Platform 35, Build-Tools 34/35.
- Gradle 8.11.1 (wrapper incluso em `mobile/gradlew`).

---

## Instalação / build

Do diretório `mobile/`:

```bash
# Debug APK
./gradlew :app:assembleDebug
# Saída: app/build/outputs/apk/debug/app-debug.apk

# Testes unitários (JVM, sem dispositivo)
./gradlew :app:testDebugUnitTest

# Limpar e reconstruir
./gradlew clean :app:assembleDebug :app:testDebugUnitTest
```

Instalação em um aparelho/depois de gerar o APK (opcional, não feito nesta entrega):

```bash
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

O `local.properties` (com `sdk.dir`) é gerado localmente e está no `.gitignore`.

---

## Uso

1. Abra o app e siga o **onboarding** (consentimento, permissões, PIN do cuidador).
2. **Tela principal (Dona Zete)**: botões grandes de lembrete/repetir fala e o botão
   grande de socorro. Não há pergunta “já tomei”.
3. **Modo Cuidador** (botão/senha): configure remédios (nome, hora, mensagem falada,
   janela de dias), contatos (nome, telefone, prioridade) e limites de bateria/
   celular parado/janelas de fala. Contatos **pendentes** não discam nem enviam SMS.
4. Os lembretes usam alarmes exatos; o app pede a permissão de alarme exato e sugere
   desativar a otimização de bateria para o pacote (ver Diagnóstico).
5. Ao 21:30, o resumo do dia é gerado localmente (notificação/TTS conforme config).

### Permissões (explicadas no onboarding)

- `POST_NOTIFICATIONS` (13+), `SCHEDULE_EXACT_ALARM`/`USE_EXACT_ALARM`, 
  `RECEIVE_BOOT_COMPLETED` (remarcação após reboot), `FOREGROUND_SERVICE` (+`PHONE`/`SHORT_SERVICE`).
- `CALL_PHONE`, `SEND_SMS`, `READ_PHONE_STATE`, `READ_CALL_LOG` — apenas para o fluxo
  de socorro configurado pelo cuidador; sem números padrão reais.
- `ACCESS_FINE_LOCATION`/`ACCESS_COARSE_LOCATION` — para o local no SMS de socorro.
- Sem `INTERNET`: o app é 100% offline.

> Guia contra morte por sistema: mantenha o app fora de “bateria restrita”, concede
> exceção de otimização e, em aparelhos com limpeza agressiva, verifique Diagnóstico.

---

## Testes

Testes unitários JVM (`src/test`) cobrindo as regras determinísticas:

- `ReminderRulesTest` (13): rotina padrão/sem 21h–22h, textos exatos, janela
  `messageBefore`/`messageAfter`, upsert idempotente, validação (recusa ≥21h),
  recuperação de um único lembrete, preset de alta, contatos pendentes.
- `SpeechRulesTest` (4): sem artigo antes de nomes (estilo Salvador), sanitização de
  markdown/emojis/links, “192” → “um nove dois”, respostas calmas sem “já tomou”.
- `EmergencyRulesTest` (7): ordem Evandro→Ana Paula→Amanda, pula pendentes/inválidos,
  mascaramento de telefone, cooldown 60 s/dedupe 120 s, SMS com localização/SAMU,
  sem auto-discagem de 192.
- `DeviceAlertRulesTest` (9): histerese/rearme de bateria, janela de fala, celular
  parado só no dia e zera no novo dia, desligado, e ausência de queda/acelerômetro.
- `DailySummaryBuilderTest` (6): resumo determinístico, sem afirmar adesão não registrada,
  contagem de incidentes/alertas/localização, próximo lembrete.
- `EvaStateSerializerTest` (3) / `JsonFileStoreTest` (5): round-trip JSON, fallback para
  estado inicial, rotação de arquivo corrompido para `.corrupt-*` e fallback de backup,
  `erase`.

Comandos:

```bash
./gradlew :app:testDebugUnitTest
# relatórios: app/build/reports/tests/testDebugUnitTest/
# resultados brutos: app/build/test-results/testDebugUnitTest/
```

**Nota**: criptografia em repouso usa Android Keystore (AES/GCM) e não é testada em
JVM; requer instrumentação/emulador. Testes instrumentados (Compose) ficam fora do MVP
por falta de dispositivo neste ambiente.

---

## Estrutura (resumo)

```
mobile/app/src/main/java/com/eva/mvp/
  domain/model/EvaModels.kt          modelos, estado inicial, rotina/contatos padrão
  domain/rules/                      regras determinísticas (fonte de verdade)
  domain/store/                      repositório, criptografia AES-GCM, serializer, JSON+backups
  platform/                          serviços (cuidado/socorro), alarmes, TTS, receivers, notificações
  ui/                                Compose: onboarding, home, abas do cuidador, diagnóstico
mobile/app/src/test/java/...         testes unitários das regras e persistência
```

---

## Status / pendências

- Compilação e testes: `./gradlew clean :app:assembleDebug :app:testDebugUnitTest` → **BUILD SUCCESSFUL** (47 testes).
- Não executado: instalação em aparelho, chamadas/SMS reais, testes instrumentados,
  criptografia Keystore em JVM, testes de UI Compose.
- Próximos passos sugeridos (fora deste MVP): testes instrumentados de UI, testar
  alarme exato em aparelho real, e validar comportamento de reinicialização em dispositivos específicos.