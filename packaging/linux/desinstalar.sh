#!/bin/sh
# Remove o que o instalar.sh copiou. As configurações ficam em
# ~/.config/captai-server (apague a pasta se quiser removê-las também).
DATA="${XDG_DATA_HOME:-$HOME/.local/share}"

rm -f "$HOME/.local/bin/captai-server" \
	"$DATA/applications/io.github.arthurv1nicius.captai-server.desktop" \
	"$DATA/applications/captai-server.desktop" \
	"$DATA/icons/hicolor/512x512/apps/captai-server.png"

update-desktop-database "$DATA/applications" >/dev/null 2>&1 || true

echo "CaptaíServer removido. As configurações continuam em ~/.config/captai-server."
