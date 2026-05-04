#!/bin/bash
set -e

cd "$(dirname "$0")"

echo "🔨 Compilando..."
go build -o eva-new .

echo "🛑 Parando serviço eva..."
sudo systemctl stop eva

echo "📦 Atualizando binário..."
sudo cp eva-new /usr/local/bin/eva
rm eva-new

echo "✅ Atualização concluída! (use 'sudo systemctl start eva' ou rode com air)"
