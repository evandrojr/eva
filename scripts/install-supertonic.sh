#!/usr/bin/env bash
set -euo pipefail

# install-supertonic.sh — Instala Supertonic TTS em ambiente virtual isolado
#
# Uso:  ./scripts/install-supertonic.sh
# Pós:  supertonic tts "texto" -o output.wav --lang pt
#
# Nota: Em ARM64 (ex: TV box), a compilação do numpy pode levar
# vários minutos. O timeout padrão do pip é de ~15 minutos.

SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
VENV_DIR="${HOME}/.eva/venvs/supertonic"
BIN_DIR="${HOME}/.local/bin"

echo "==> Criando diretório ${VENV_DIR}..."
mkdir -p "${VENV_DIR%/*}"

echo "==> Criando virtual environment em ${VENV_DIR}..."
python3 -m venv --clear "${VENV_DIR}"

echo "==> Atualizando pip..."
"${VENV_DIR}/bin/pip" install --upgrade pip

echo "==> Instalando supertonic (pode levar vários minutos em ARM64)..."
echo "    O numpy será compilado a partir do código fonte."
"${VENV_DIR}/bin/pip" install supertonic

echo "==> Criando wrapper em ${BIN_DIR}/supertonic..."
mkdir -p "${BIN_DIR}"
cat > "${BIN_DIR}/supertonic" <<WRAPPER
#!/usr/bin/env bash
exec "${VENV_DIR}/bin/supertonic" "\$@"
WRAPPER
chmod +x "${BIN_DIR}/supertonic"

# Verifica se BIN_DIR está no PATH
case ":${PATH}:" in
  *":${BIN_DIR}"*) ;;
  *) echo "⚠️  ${BIN_DIR} não está no PATH."
     echo "   Adicione ao ~/.zshrc ou ~/.bashrc:"
     echo "   export PATH=\"\${PATH}:${BIN_DIR}\"" ;;
esac

echo ""
echo "✅ Supertonic instalado em:"
echo "   Venv:  ${VENV_DIR}"
echo "   CLI:   ${BIN_DIR}/supertonic"
echo ""
echo "Teste rápido:"
echo "   ${BIN_DIR}/supertonic tts 'Olá, mundo!' -o /tmp/test.wav --lang pt"
echo ""
echo "⚠️  Na primeira execução o modelo (~305MB) será baixado do HuggingFace."
echo ""
echo "✅ Supertonic instalado em:"
echo "   Venv:  ${VENV_DIR}"
echo "   CLI:   ${BIN_DIR}/supertonic"
echo ""
echo "Teste rápido:"
echo "   ${BIN_DIR}/supertonic tts 'Olá, mundo!' -o /tmp/test.wav --lang pt"
echo ""
