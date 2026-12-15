#!/bin/sh
# Instala o CaptaíServer só para o seu usuário: copia o programa para
# ~/.local/bin e cria o atalho no menu de aplicativos, com o ícone.
# Não pede senha e não mexe em nada fora da sua pasta pessoal.
#
# Como rodar: na pasta extraída, botão direito > Abrir terminal aqui, e
#   ./instalar.sh
# Para remover: ./desinstalar.sh
set -e
cd "$(dirname "$0")"

DATA="${XDG_DATA_HOME:-$HOME/.local/share}"
BIN="$HOME/.local/bin"
APPS="$DATA/applications"
ICONS="$DATA/icons/hicolor/512x512/apps"
ID="io.github.arthurv1nicius.captai-server"

mkdir -p "$BIN" "$APPS" "$ICONS"

# copia e renomeia: funciona mesmo com o programa aberto
cp captai-server "$BIN/.captai-server.tmp"
chmod 755 "$BIN/.captai-server.tmp"
mv -f "$BIN/.captai-server.tmp" "$BIN/captai-server"

cp captai-server.png "$ICONS/captai-server.png"
chmod 644 "$ICONS/captai-server.png"

# O atalho tem o nome do identificador do programa: assim as notificações
# aparecem como "CaptaíServer", com o ícone. (Mesmo texto de
# packaging/linux/captai-server.desktop.in no código do programa.)
rm -f "$APPS/captai-server.desktop" # nome usado pela v1.3.0
cat > "$APPS/$ID.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Name=CaptaíServer
GenericName=Servidor RTMP para OBS
Comment=Recebe o vídeo de drones e celulares e entrega ao OBS
Exec="$BIN/captai-server"
Icon=captai-server
Terminal=false
Categories=AudioVideo;Video;
Keywords=rtmp;obs;drone;dji;stream;transmissão;
StartupNotify=true
DESKTOP
chmod 644 "$APPS/$ID.desktop"

# avisa o menu (se a ferramenta existir)
update-desktop-database "$APPS" >/dev/null 2>&1 || true

echo "CaptaíServer instalado:"
echo "  programa: $BIN/captai-server"
echo "  atalho:   $APPS/$ID.desktop"
echo "Procure por CaptaíServer no menu de aplicativos."
echo "As atualizações automáticas do programa passam a trocar o arquivo em $BIN."
