# Pacote do AUR (Arch, CachyOS, Manjaro, EndeavourOS)

O `PKGBUILD` compila o CaptaíServer a partir do código da tag e instala:

- `/usr/bin/captai-server`
- o atalho no menu de aplicativos e o ícone
- a licença e o README

Instalado pelo AUR, o programa **não se atualiza sozinho** (a pasta `/usr/bin` é do sistema): ele avisa da
versão nova e a atualização vem pelo gerenciador de pacotes (`paru -Syu` ou `yay -Syu`).

## Publicar pela primeira vez

1. Crie uma conta em <https://aur.archlinux.org> e cadastre a sua chave SSH pública no perfil.
2. Clone o repositório (vazio) do pacote:
   ```sh
   git clone ssh://aur@aur.archlinux.org/captai-server.git aur-captai-server
   ```
3. Copie o `PKGBUILD` desta pasta para dentro dele e siga os passos de "Publicar uma versão nova".

## Publicar uma versão nova

Depois que a release `vX.Y.Z` estiver no GitHub:

```sh
cd aur-captai-server
# no PKGBUILD: pkgver=X.Y.Z e pkgrel=1
updpkgsums                          # preenche o sha256sums
makepkg -si                         # compila, testa e instala no seu PC
makepkg --printsrcinfo > .SRCINFO
git add PKGBUILD .SRCINFO
git commit -m "X.Y.Z"
git push
```

Para quem usa: `paru -S captai-server` (ou `yay -S captai-server`).
