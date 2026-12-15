#!/bin/sh
# Instala o CaptaíServer só para o seu usuário: copia o programa para
# ~/.local/bin e cria o atalho no menu de aplicativos, com o ícone.
# Não pede senha e não mexe em nada fora da sua pasta pessoal.
# Para remover: ./desinstalar.sh
set -e
cd "$(dirname "$0")"

DATA="${XDG_DATA_HOME:-$HOME/.local/share}"
BIN="$HOME/.local/bin"
APPS="$DATA/applications"
ICONS="$DATA/icons/hicolor/512x512/apps"

mkdir -p "$BIN" "$APPS" "$ICONS"

# copia e renomeia: funciona mesmo com o programa aberto
cp captai-server "$BIN/.captai-server.tmp"
chmod 755 "$BIN/.captai-server.tmp"
mv -f "$BIN/.captai-server.tmp" "$BIN/captai-server"

cp captai-server.png "$ICONS/captai-server.png"
sed "s|@EXEC@|$BIN/captai-server|" captai-server.desktop > "$APPS/captai-server.desktop"
chmod 644 "$ICONS/captai-server.png" "$APPS/captai-server.desktop"

# avisa o menu (se a ferramenta existir)
update-desktop-database "$APPS" >/dev/null 2>&1 || true

echo "CaptaíServer instalado:"
echo "  programa: $BIN/captai-server"
echo "  atalho:   $APPS/captai-server.desktop"
echo "Procure por CaptaíServer no menu de aplicativos."
echo "As atualizações automáticas do programa passam a trocar o arquivo em $BIN."
