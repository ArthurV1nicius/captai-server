#!/bin/bash
# Monta o CaptaiServer.app (Intel + Apple Silicon num arquivo só) e o zip.
# Roda num Mac (o GitHub Actions usa macos-latest). Uso:
#   scripts/macos-app.sh 1.2.3
# Gera: CaptaiServer.app e CaptaiServer-macos.zip
set -euo pipefail
V="${1:-0.0.0}"
APP=CaptaiServer.app

# 1. compila para as duas arquiteturas e junta num executável "universal"
for ARCH in arm64 amd64; do
  CGO_ENABLED=1 GOOS=darwin GOARCH=$ARCH \
    go build -ldflags "-s -w -X main.version=$V" -o "captai-server-$ARCH" .
done
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
lipo -create -output "$APP/Contents/MacOS/CaptaiServer" captai-server-arm64 captai-server-amd64
rm captai-server-arm64 captai-server-amd64
lipo -info "$APP/Contents/MacOS/CaptaiServer"

# 2. ícone: assets/Icon.png → icon.icns
ICONSET=$(mktemp -d)/icon.iconset
mkdir -p "$ICONSET"
for S in 16 32 128 256 512; do
  sips -z $S $S assets/Icon.png --out "$ICONSET/icon_${S}x${S}.png" >/dev/null
  D=$((S * 2))
  sips -z $D $D assets/Icon.png --out "$ICONSET/icon_${S}x${S}@2x.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o "$APP/Contents/Resources/icon.icns"

# 3. Info.plist (nome, versão, ícone)
cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>CaptaíServer</string>
  <key>CFBundleDisplayName</key><string>CaptaíServer</string>
  <key>CFBundleIdentifier</key><string>io.github.arthurv1nicius.captai-server</string>
  <key>CFBundleExecutable</key><string>CaptaiServer</string>
  <key>CFBundleIconFile</key><string>icon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$V</string>
  <key>CFBundleVersion</key><string>$V</string>
  <key>LSMinimumSystemVersion</key><string>12.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>NSLocalNetworkUsageDescription</key><string>Para receber o vídeo dos aparelhos (drones, celulares) na rede local.</string>
</dict>
</plist>
PLIST
plutil -lint "$APP/Contents/Info.plist"

# 4. assinatura "ad hoc" (sem conta de desenvolvedor da Apple): o Mac com
#    Apple Silicon não abre um programa sem nenhuma assinatura
codesign --force --deep --sign - "$APP"
codesign --verify --verbose "$APP"

# 5. zip que mantém o .app inteiro (permissões e assinatura)
rm -f CaptaiServer-macos.zip
ditto -c -k --keepParent "$APP" CaptaiServer-macos.zip
ls -l CaptaiServer-macos.zip
