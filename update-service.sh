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

echo "🚀 Iniciando serviço..."
sudo systemctl start eva

echo "✅ Atualização concluída!"
sudo systemctl status eva --no-pager -l
