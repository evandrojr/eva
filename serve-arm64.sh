#!/usr/bin/env bash
set -e
cd "$(dirname "$0")"
echo "==> Cross-compilando EVA para arm64 (Android/Termux)..."
CGO_ENABLED=0 GOARCH=arm64 GOOS=android go build -o /tmp/eva-arm64 .
chmod +x /tmp/eva-arm64
echo ""
echo "==> Iniciando install-server com binário arm64..."
echo "    No celular (Termux), execute:"
echo "    curl -sL http://<IP_DAQUI>:11314/install/eva -o /tmp/eva && chmod +x /tmp/eva && /tmp/eva -install"
echo ""
exec go run ./cmd/install-server/ /tmp/eva-arm64 "$@"
