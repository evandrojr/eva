#!/usr/bin/env bash
set -e
cd "$(dirname "$0")"
echo "==> Cross-compilando EVA para amd64..."
GOARCH=amd64 GOOS=linux go build -o /tmp/eva-amd64 .
chmod +x /tmp/eva-amd64
echo ""
echo "==> Iniciando install-server com binário amd64..."
exec go run ./cmd/install-server/ /tmp/eva-amd64 "$@"
