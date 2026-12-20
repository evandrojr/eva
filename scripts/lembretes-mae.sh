#!/usr/bin/env bash
# Cadastra (ou atualiza) os lembretes de remédios da Zete no agendador do EVA.
# Fonte dos horários: "Mamãe - Rotina remédios - dezembro 2026 (pós-alta).xlsx", aba Rotina.
#
# Uso:  scripts/lembretes-mae.sh [INICIO_5_DIAS] [URL_DO_EVA]
#   INICIO_5_DIAS  primeiro dia de Prednisona e Labirin (AAAA-MM-DD, padrão 2026-12-21);
#                  eles valem por 5 dias e depois param sozinhos.
#   URL_DO_EVA     padrão $EVA_URL, senão http://127.0.0.1:11313 (Termux) ou :11333.
# Reexecutar é seguro: cada lembrete tem id fixo (mae-*) e é substituído, não duplicado.
set -euo pipefail

START="${1:-2026-12-21}"
URL="${2:-${EVA_URL:-}}"
date -d "$START" +%F >/dev/null || { echo "data inválida: $START" >&2; exit 1; }
if [ -z "$URL" ]; then
  for p in 11313 11333; do
    curl -sk -m 3 "http://127.0.0.1:$p/scheduler/status" >/dev/null 2>&1 && URL="http://127.0.0.1:$p" && break
  done
fi
[ -n "$URL" ] || { echo "EVA não responde; informe a URL" >&2; exit 1; }

# tz_offset no formato do JS getTimezoneOffset (minutos, positivo = oeste de UTC).
z=$(date +%z); sign=${z:0:1}; mins=$((10#${z:1:2} * 60 + 10#${z:3:2}))
if [ "$sign" = "-" ]; then TZ_OFF=$mins; else TZ_OFF=$((-mins)); fi

post() { # id nome hora mensagem [extras json]
  local id="$1" name="$2" hh="$3" msg="$4" extra="${5:-}"
  local body
  body=$(printf '{"id":"%s","name":"%s","kind":"reminder","schedule":"daily@%s","message":"%s","enabled":true,"tz_offset":%s%s}' \
    "$id" "$name" "$hh" "$msg" "$TZ_OFF" "$extra")
  curl -sk -m 10 -X POST "$URL/scheduler/tasks" -H 'Content-Type: application/json' -d "$body" >/dev/null
  echo "ok $id $hh"
}

JANELA=$(printf ',"start_date":"%s","days":5' "$START")

post mae-06h "Remédio 6h: Meclin e Hyabak" 06:00 \
  "Zete, bom dia! São 6 horas. Agora é o Meclin, 1 comprimido, e o colírio Hyabak, 1 gota em cada olho."
post mae-08h "Remédio 8h: Prednisona, Labirin e Nebilet" 08:00 \
  "Zete, são 8 horas. Agora é a Prednisona, 3 comprimidos depois do café, o Labirin e o Nebilet." \
  "$JANELA"',"message_before":"Zete, são 8 horas. Agora é o Nebilet, depois do café.","message_after":"Zete, são 8 horas. Agora é o Nebilet, depois do café."'
post mae-12h "Remédio 12h: AAS Protect e Plavix" 12:00 \
  "Zete, são 12 horas. Depois do almoço, é o AAS Protect e o Plavix."
post mae-14h "Remédio 14h: Meclin e Hyabak" 14:00 \
  "Zete, são 14 horas. Agora é o Meclin, 1 comprimido, e o colírio Hyabak, 1 gota em cada olho."
post mae-20h "Remédio 20h: Labirin e Crestor" 20:00 \
  "Zete, são 20 horas. Agora é o Labirin e o Crestor." \
  "$JANELA"',"message_before":"Zete, são 20 horas. Agora é o Crestor.","message_after":"Zete, são 20 horas. Agora é o Crestor."'
post mae-21h "Remédio 21h: Donaren" 21:00 \
  "Zete, são 21 horas. Agora é o Donaren, uma hora antes de dormir."
post mae-22h "Remédio 22h: Meclin e Hyabak" 22:00 \
  "Zete, são 22 horas. Agora é o Meclin, 1 comprimido, e o colírio Hyabak, 1 gota em cada olho."
