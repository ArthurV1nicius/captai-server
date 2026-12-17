#!/bin/bash
# Monta o AppImage do Linux a partir do binário já compilado (usado pelo
# GitHub Actions).
#
#   scripts/appimage.sh <binário> [saída]
#
# Saída padrão: captai-server-x86_64.AppImage na pasta atual. Precisa do
# comando file. Baixa o
# appimagetool do GitHub; ele usa o runtime novo do AppImage, que não depende
# da libfuse2 (que não vem mais instalada no Ubuntu 22.04 em diante).
set -euo pipefail

BIN=$(realpath "$1")
OUT=$(realpath -m "${2:-captai-server-x86_64.AppImage}")
ROOT=$(cd "$(dirname "$0")/.." && pwd)
ID=io.github.arthurv1nicius.captai-server
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

APPDIR="$WORK/AppDir"
mkdir -p "$APPDIR/usr/bin" "$APPDIR/usr/share/applications" \
	"$APPDIR/usr/share/icons/hicolor/512x512/apps"
install -m 755 "$BIN" "$APPDIR/usr/bin/captai-server"
install -m 644 "$ROOT/assets/Icon.png" "$APPDIR/usr/share/icons/hicolor/512x512/apps/captai-server.png"
cp "$ROOT/assets/Icon.png" "$APPDIR/captai-server.png"
ln -s captai-server.png "$APPDIR/.DirIcon"
ln -s usr/bin/captai-server "$APPDIR/AppRun"

# o mesmo atalho do instalar.sh, com o Exec do AppImage
grep -v '^#' "$ROOT/packaging/linux/captai-server.desktop.in" |
	sed 's|^Exec=.*|Exec=captai-server|' >"$APPDIR/usr/share/applications/$ID.desktop"
ln -s "usr/share/applications/$ID.desktop" "$APPDIR/$ID.desktop"

TOOL="$WORK/appimagetool"
curl -fsSL -o "$TOOL" \
	https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-x86_64.AppImage
chmod 755 "$TOOL"
# sem FUSE (containers do CI): o appimagetool se extrai e roda
APPIMAGE_EXTRACT_AND_RUN=1 ARCH=x86_64 "$TOOL" --no-appstream "$APPDIR" "$OUT"
echo "AppImage: $OUT"
