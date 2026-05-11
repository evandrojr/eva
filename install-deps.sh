#!/bin/bash
set -e

echo "Installing dev dependencies..."

go install github.com/air-verse/air@latest

# Chromium for chromedp (web search / fetch)
if ! command -v chromium-browser &>/dev/null && ! command -v google-chrome-stable &>/dev/null && ! command -v google-chrome &>/dev/null; then
    echo "Installing Chromium (required for chromedp web search)..."
    if command -v apt &>/dev/null; then
        sudo apt update -qq && sudo apt install -y chromium
    elif command -v pacman &>/dev/null; then
        sudo pacman -S --noconfirm chromium
    elif command -v dnf &>/dev/null; then
        sudo dnf install -y chromium
    else
        echo "WARNING: unknown package manager. Install chromium manually for web search support."
    fi
else
    echo "Chrome/Chromium already installed."
fi

echo "dev dependencies installed!"
echo "Run 'make dev-reload' to start dev mode with hot reload."