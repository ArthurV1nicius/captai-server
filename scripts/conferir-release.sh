#!/bin/bash
# Confere uma versão antes de compilar a release (usado pelo GitHub Actions).
#
#   scripts/conferir-release.sh <tag> [arquivo-com-as-notas]
#
# Falha se:
#   - o CHANGELOG.md não tem a seção "## vX.Y.Z" (tag criada no commit errado
#     ou CHANGELOG esquecido);
#   - o pkgver do PKGBUILD do AUR não é X.Y.Z;
#   - a seção do CHANGELOG ou as notas da release têm @nome fora de crases (o
#     GitHub transforma em menção e avisa a pessoa com esse nome).
set -uo pipefail

TAG=$1
NOTAS=${2:-}
V=${TAG#v}
ROOT=$(cd "$(dirname "$0")/.." && pwd)
ERROS=0

erro() {
	echo "ERRO: $*"
	ERROS=$((ERROS + 1))
}

if ! [[ $V =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
	erro "a tag \"$TAG\" não é do tipo vX.Y.Z"
fi

# seção do CHANGELOG: da linha "## vX.Y.Z" até a próxima "## "
SECAO=$(awk -v h="## v$V" '
	index($0, h) == 1 && (length($0) == length(h) || substr($0, length(h) + 1, 1) == " ") { on = 1; next }
	on && /^## / { exit }
	on { print }
' "$ROOT/CHANGELOG.md")
if [ -z "$SECAO" ]; then
	erro "o CHANGELOG.md não tem a seção \"## v$V\" (a tag foi criada no commit certo?)"
fi

PKGVER=$(sed -n 's/^pkgver=//p' "$ROOT/packaging/aur/PKGBUILD")
if [ "$PKGVER" != "$V" ]; then
	erro "o PKGBUILD do AUR está com pkgver=$PKGVER, e a tag é $V"
fi

# @nome fora de blocos ``` e de `crases`; e-mails (x@y) não contam
# shellcheck disable=SC2016 # as crases são literais
mencoes() {
	awk '/^[[:space:]]*```/ { bloco = !bloco; next } !bloco' |
		sed 's/`[^`]*`//g' |
		grep -noE '(^|[^[:alnum:]_./`-])@[[:alnum:]][[:alnum:]-]*' |
		sed 's/:[^@]*@/: @/'
}
if M=$(printf '%s\n' "$SECAO" | mencoes) && [ -n "$M" ]; then
	erro "a seção v$V do CHANGELOG tem @ fora de crases (vira menção no GitHub): $M"
fi
if [ -n "$NOTAS" ] && M=$(mencoes <"$NOTAS") && [ -n "$M" ]; then
	erro "as notas da release têm @ fora de crases (vira menção no GitHub); edite as notas e rode o workflow de novo: $M"
fi

if [ "$ERROS" -gt 0 ]; then
	exit 1
fi
echo "v$V: CHANGELOG, PKGBUILD e notas conferidos."
