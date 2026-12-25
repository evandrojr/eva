#!/usr/bin/env bash
# Gera alexa/dist/eva-lambda.zip para "Code → Import Code" no console da Alexa
# e alexa/dist/eva-skill-package.zip (manifest + modelo pt-BR) para o ask-cli.
# Inclui lambda/secrets.js só se existir (ele não vai para o Git).
set -euo pipefail
cd "$(dirname "$0")/.."
node scripts/build-model.js >/dev/null
(cd lambda && npm test >/dev/null)
rm -rf dist && mkdir -p dist
files=(index.js package.json config.js prefixes.js speech.js eva-client.js reminders.js)
[ -f lambda/secrets.js ] && files+=(secrets.js) || echo "aviso: lambda/secrets.js ausente; crie no console a partir de secrets.example.js" >&2
(cd lambda && zip -q -X ../dist/eva-lambda.zip "${files[@]}")
zip -q -r -X dist/eva-skill-package.zip skill-package
ls -l dist
