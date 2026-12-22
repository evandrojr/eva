#!/bin/bash
# Instala/atualiza os wrappers versionados em scripts/eva-voice/ no diretório
# da voz do EVA (padrão ~/.local/share/eva-voice, o mesmo de
# voice_stt_binary/voice_capture_binary/voice_play_binary do config.json).
#
# Uso: scripts/eva-voice/install.sh [DESTINO]
# Faz backup dos arquivos atuais em $DESTINO/backup-<data-hora>/ antes de trocar.
set -euo pipefail

SRC="$(cd "$(dirname "$0")" && pwd)"
DEST="${1:-$HOME/.local/share/eva-voice}"
PY="$DEST/venv/bin/python"
[ -x "$PY" ] || PY="$(command -v python3)"

STAMP="$(date +%Y%m%d-%H%M%S)"
BACKUP="$DEST/backup-$STAMP"
mkdir -p "$DEST/bin" "$BACKUP/bin"

archive() {
  local rel="$1"
  if [ -e "$DEST/$rel" ]; then
    cp -a "$DEST/$rel" "$BACKUP/$rel"
  fi
}

# Scripts Python: o shebang versionado é `#!/usr/bin/env python3`; no destino
# vira o python do venv da voz (onde estão openwakeword, edge-tts etc.).
install_py() {
  local rel="$1" mode="$2"
  archive "$rel"
  sed -e "1s|^#!.*|#!$PY|" "$SRC/$(basename "$rel")" > "$DEST/$rel"
  chmod "$mode" "$DEST/$rel"
}

# Wrappers shell (eva-play usa common.sh do mesmo diretório).
for f in common.sh eva-play; do
  archive "bin/$f"
  install -m 0755 "$SRC/$f" "$DEST/bin/$f"
done

for f in voxtype eva-capture eva-voice; do
  install_py "bin/$f" 0755
done

for f in evanotice.py wake_sidecar.py tts_sidecar.py skstub.py; do
  install_py "$f" 0644
done

echo "wrappers atualizados em $DEST (backup em $BACKUP)"
echo "reinicie o EVA para carregar: sudo sv restart eva  (ou systemctl --user restart eva)"
