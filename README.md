# CaptaíServer

**Servidor RTMP para OBS.**

Recebe o vídeo de **drones DJI, celulares ou qualquer aparelho RTMP** e entrega ao **OBS Studio**
com o **menor atraso possível**. Não precisa de VLC, nginx nem MonaServer.

- Vários aparelhos ao mesmo tempo, cada um com seu nome: `rtmp://IP-DO-PC:1935/live/nome-do-dispositivo`.
- A janela mostra o tutorial, a lista de aparelhos conectados, o **atraso** de cada um e um botão
  **Ir para o ao vivo**.
- Não decodifica vídeo: só recebe e repassa pacotes. Usa CPU e RAM quase nulas.
- Windows, Linux e macOS (**experimental**). Não precisa instalar: é só executar.

![Janela do programa com um aparelho conectado](docs/tela-principal.png)

## Download

Na página de [Releases](https://github.com/ArthurV1nicius/captai-server/releases/latest), baixe o arquivo
do seu sistema:

| Sistema | Arquivo |
|---|---|
| Windows 10 ou 11 (64 bits) | `CaptaiServer.exe` |
| Linux 64 bits (Ubuntu 22.04, Debian 12, Mint 21, Fedora 36 ou mais novos) | `captai-server-x86_64.AppImage` (um arquivo só) ou `captai-server-linux-amd64.tar.gz` (com atalho no menu) |
| macOS 12 ou mais novo (Intel e Apple Silicon) | `CaptaiServer-macos.zip` |

No Arch, CachyOS, Manjaro e EndeavourOS também dá para instalar pelo AUR, quando o pacote estiver
publicado: `paru -S captai-server` (veja [`packaging/aur`](packaging/aur/LEIAME.md)).

Para conferir se o download veio inteiro, a release traz o `SHA256SUMS.txt` com a soma de cada arquivo:
`sha256sum -c SHA256SUMS.txt --ignore-missing` (Linux e macOS) ou `Get-FileHash CaptaiServer.exe` (PowerShell).

Cada arquivo também tem uma *attestation* do GitHub, que prova que ele foi compilado pelo GitHub Actions a
partir do código deste repositório (e não no computador de alguém). Com o [GitHub CLI](https://cli.github.com):
`gh attestation verify CaptaiServer.exe --repo ArthurV1nicius/captai-server`.

### Windows

Execute o `CaptaiServer.exe`. Na primeira vez o Windows pergunta sobre o firewall: clique em **Permitir**
(rede privada). Se a pergunta for recusada, o programa avisa e oferece o botão **Liberar**
(veja [Firewall](#firewall)).

### Linux

Há dois jeitos; o programa é o mesmo e os dois se atualizam sozinhos.

**AppImage (mais simples):** um arquivo só, sem instalar.

1. Baixe o `captai-server-x86_64.AppImage` e coloque numa pasta sua (por exemplo, `~/Aplicativos`). Deixe
   ele sempre lá: a atualização automática troca o arquivo nessa pasta.
2. Dê permissão para executar: botão direito no arquivo → **Propriedades → Permissões → É executável**
   (ou, no terminal, `chmod +x captai-server-x86_64.AppImage`).
3. Clique duas vezes nele.

Se ele não abrir e, pelo terminal, aparecer um erro sobre **FUSE**, rode
`./captai-server-x86_64.AppImage --appimage-extract-and-run`, ou use o `.tar.gz`. O AppImage não aparece
sozinho no menu de aplicativos; para isso, use o `.tar.gz` com o `instalar.sh` ou um gerenciador de
AppImages, como o Gear Lever.

**`.tar.gz` (com atalho no menu):** extraia e execute o `captai-server`. Não precisa de nada além do
ambiente gráfico.

Para o programa aparecer no **menu de aplicativos**, com o ícone, abra um terminal na pasta extraída (no
Dolphin: botão direito num espaço vazio → **Abrir terminal aqui**) e rode:

```sh
./instalar.sh
```

O `instalar.sh` precisa ser rodado pelo terminal: clicar duas vezes nele normalmente abre o editor de
texto. Ele copia o programa para `~/.local/bin` e cria o atalho, sem pedir senha e sem mexer fora da sua
pasta pessoal. Com o atalho instalado, as notificações aparecem com o nome e o ícone do CaptaíServer.
Depois, a pasta extraída pode ser apagada. Para remover: `./desinstalar.sh`.

Se o firewall do sistema bloquear os aparelhos, o programa avisa e oferece o botão **Liberar**
(veja [Firewall](#firewall)).

### macOS (experimental)

> O programa compila e passa nos testes num Mac (servidor RTMP e comunicação com o OBS), e o servidor
> funciona, mas a janela ainda não foi vista num Mac de verdade: os Macs usados nos testes automáticos não
> têm placa de vídeo para abri-la. Se você usar no Mac, conte como foi em
> [Issues](https://github.com/ArthurV1nicius/captai-server/issues).

1. Abra o `.zip` **no próprio Mac** (extraído em outro sistema e copiado para o Mac, o programa pode
   não abrir) e arraste o **CaptaiServer** para a pasta **Aplicativos**.
2. O programa não tem a assinatura paga da Apple, então na primeira vez o Mac diz que não pode verificá-lo.
   Clique em **OK**, vá em **Ajustes do Sistema → Privacidade e Segurança**, role até o aviso sobre o
   CaptaiServer e clique em **Abrir mesmo assim**. Nas próximas vezes ele abre direto.
3. Se o Mac perguntar se o programa pode receber conexões ou acessar a rede local, clique em **Permitir**:
   sem isso os aparelhos não conectam.

No macOS a "bandeja" é o ícone na barra de menus, no topo da tela.

## Como usar

1. Abra o programa.
2. No aparelho, use o endereço mostrado no topo da janela, trocando `nome-do-dispositivo` por um nome
   seu, por exemplo `rtmp://192.168.0.10:1935/live/drone`.
   - No app DJI: **Transmissão ao vivo → RTMP personalizado** (o nome do menu muda conforme o app).
   - O celular ou o controle precisa estar na **mesma rede Wi-Fi** que o PC.
   - Cada aparelho precisa de um nome diferente. Se dois usarem o mesmo nome, o segundo é recusado
     e a janela mostra um aviso.
3. No OBS, crie uma **Fonte de mídia** para cada aparelho (veja abaixo) ou deixe o programa criar
   sozinho. O endereço é `rtmp://127.0.0.1:1935/live/<nome>`; o botão **Copiar URL do OBS** copia o
   endereço pronto.

### Fonte de mídia no OBS (uma vez por aparelho)

1. **Fontes → + → Fonte de mídia** e dê um nome.
2. **Desmarque "Arquivo local".**
3. **Entrada:** `rtmp://127.0.0.1:1935/live/<nome>`
4. **Tamanho do buffer de rede (MB):** `0`
5. **Atraso de reconexão:** `1` s
6. **Usar decodificação por hardware quando disponível:** marcado
7. **Opções do FFmpeg:** `fflags=nobuffer flags=low_delay`
8. **Fechar arquivo quando inativo** e **Reiniciar reprodução quando a fonte ficar ativa:** desmarcados

A fonte pode ser criada antes de o aparelho conectar: o servidor segura a conexão do OBS e a imagem
aparece sozinha quando o aparelho entra. Se o aparelho cair, o OBS reconecta sozinho quando ele voltar.

### Criação automática da fonte (opcional)

Com o **WebSocket do OBS** ligado (OBS 28 ou mais novo: **Ferramentas → Configurações do servidor
WebSocket → Ativar servidor WebSocket**), o programa:

- mostra **OBS: conectado** na barra de baixo;
- mostra em cada aparelho qual fonte do OBS lê o vídeo dele. Se nenhuma lê (por exemplo, se a fonte foi
  apagada no OBS), aparece o botão **Criar no OBS**, que pergunta:
  - a cena: **Na cena atual** ou **Escolher a cena** (com a lista de cenas do OBS sempre em dia);
  - se quer **Silenciar o áudio do aparelho** (a última escolha é lembrada).

  Ele cria a fonte `RTMP – <nome>` com as configurações acima. Se já existir uma fonte lendo o aparelho,
  mesmo criada à mão com outro nome, só corrige as configurações, sem duplicar;
- pode **perguntar** se você quer criar a fonte quando um aparelho conecta (em **Configurações**,
  desligado por padrão). A pergunta só aparece se nenhuma fonte do OBS já lê o aparelho. Ela abre dentro
  da janela do programa se ele estiver em primeiro plano, ou numa janelinha própria no centro da tela
  (mesmo com o programa minimizado), e vem com a última cena e a última opção de áudio usadas.
  **Agora não** só pergunta de novo quando o aparelho reconectar, e o botão **Criar no OBS** continua
  disponível. Se o aparelho desconectar com a pergunta aberta, ela fecha sozinha;
- reinicia a Fonte de mídia ao apertar **Ir para o ao vivo**, para esvaziar o buffer do próprio OBS.

A porta e a senha do WebSocket são lidas das configurações do próprio OBS, no mesmo PC. A fonte nunca é
apagada quando o aparelho desconecta, para não perder a posição e o tamanho na cena.

## Atraso e "Ir para o ao vivo"

Cada aparelho mostra o **atraso acumulado**: quanto o vídeo ficou para trás do tempo real depois que
conectou.

| Cor | Atraso |
|---|---|
| 🟢 verde | até 1 s |
| 🟡 amarelo | de 1 a 2 s |
| 🔴 vermelho | acima de 2 s |

O atraso tem duas partes, mostradas abaixo do nome:

- **entrada**: o Wi-Fi oscilou e o vídeo chegou atrasado ao PC;
- **fila de saída**: o OBS está lendo mais devagar do que o vídeo chega.

**Ir para o ao vivo** descarta o que ficou acumulado e retoma a partir do próximo quadro-chave. Se o
WebSocket do OBS estiver ligado, também reinicia a fonte no OBS. Sem o WebSocket, quando o atraso é de
entrada (o acúmulo está dentro do OBS), o programa desconecta o OBS, que se reconecta em ~1 s já no
ao vivo.

O pulo é **manual** por padrão: num voo, um pulo automático no meio de uma tomada descartaria justamente
a parte importante. Se nunca for usado, nenhum quadro é descartado. O pulo automático pode ser ligado
em **Configurações** (limite de 2, 3, 5 ou 10 s, por 3 s seguidos). Com o Wi-Fi oscilando, ele espera a
conexão ficar estável por 3 s antes de pular, para pular uma vez só em vez de várias seguidas.

### Conexão instável

Quando o Wi-Fi do aparelho piora, o card mostra **Conexão instável** com o motivo:

- o vídeo parou de chegar por mais de 1 s;
- o atraso de entrada subiu mais de 0,5 s em poucos segundos;
- a taxa de bits ficou abaixo de 25% do normal por 4 s (só quando o normal passa de 500 kb/s).

O aviso fica mais 10 s depois que o sinal volta, e o card conta as falhas dos últimos 5 minutos. Tudo vai
também para o **Registro**. Nos primeiros 10 s da conexão o atraso e a taxa não são avaliados (o aparelho
costuma mandar uma rajada ao conectar).

### Atraso esperado

| Etapa | Atraso típico |
|---|---|
| Câmera → controle/celular (link DJI) | 120–250 ms |
| App DJI codificando e enviando RTMP | 200–500 ms |
| Wi-Fi celular → PC | 10–100 ms |
| **Servidor (repasse)** | **< 5 ms** |
| OBS (Fonte de mídia sem buffer) | 100–300 ms |
| **Total no OBS** | **~0,5–1,2 s** |

O atraso entre a câmera e o PC (link do drone e codificação no app DJI) acontece antes de o vídeo chegar
ao PC e não pode ser medido pelo programa. Para medir o atraso total, filme com o drone um cronômetro na
tela do PC e compare com o que aparece no OBS.

## Configurações

O botão **Configurações** abre um painel com quatro blocos. As escolhas são lembradas na próxima vez.
**Salvar** grava; **Esc** ou um clique fora do painel fecha sem salvar.

- **Aparelhos**
  - **Porta** (padrão 1935).
  - **Senha dos aparelhos** (vazia por padrão; o botão **Gerar** cria uma). Com senha, o endereço do
    aparelho fica `rtmp://IP:1935/live/nome?senha=...` e quem não souber a senha não conecta: útil em
    eventos com Wi-Fi compartilhado. O OBS continua lendo sem senha, pelo `127.0.0.1`. Também são aceitos
    `chave=` e `key=` no lugar de `senha=`. Na janela, a senha aparece como `••••••` (para não vazar se a
    tela estiver sendo transmitida ou gravada): o botão de olho mostra, e o **Copiar** copia o endereço
    completo.
- **Ao vivo automático**: pulo automático para o ao vivo e o limite de atraso (desligado por padrão).
- **OBS**: **Perguntar se quer criar a fonte no OBS** quando um aparelho conectar (desligado por padrão).
- **Programa**
  - **Fechar a janela deixa o programa rodando na bandeja** (ligado por padrão): o X esconde a janela e o
    servidor continua recebendo os aparelhos. Para abrir, clique no ícone perto do relógio; para fechar
    de verdade, use **Sair** no menu do ícone.
  - **Avisar quando houver versão nova** (ligado por padrão): veja [Atualizações](#atualizações). A versão
    atual aparece embaixo, ao lado do botão **Registro**.
  - **Iniciar com o Windows** (só no Windows, desligado por padrão): abre direto na bandeja, sem mostrar
    a janela.

Arquivo das configurações:

| Sistema | Local |
|---|---|
| Windows | `%APPDATA%\captai-server\config.json` |
| Linux | `~/.config/captai-server/config.json` |
| macOS | `~/Library/Application Support/captai-server/config.json` |

Quem usava a versão com o nome antigo ("Servidor RTMP → OBS") tem as configurações trazidas sozinhas na
primeira vez.

### Bandeja, cópia única e Registro

- Abrir o programa de novo com ele já aberto (inclusive escondido na bandeja) traz a janela que já está
  aberta para a frente, em vez de abrir uma segunda cópia (Windows, Linux e macOS).
- No Linux, o menu do ícone da bandeja muda com a janela: **Minimizar para a bandeja** com ela aberta e
  **Mostrar CaptaíServer** com ela escondida ou minimizada.
- O botão **Registro** mostra o que aconteceu (conexões, quedas, erros), atualizado ao vivo. **Copiar
  tudo** copia o texto, útil para pedir ajuda.

## Atualizações

Com **Avisar quando houver versão nova** ligado (o padrão), o programa consulta a última release no GitHub
10 s depois de abrir, a cada hora e quando a janela volta da bandeja. Se houver uma mais nova, aparece uma barra no topo da janela:

- **Windows e Linux:** **Atualizar agora** baixa a versão nova, confere a soma SHA256 do arquivo, testa se
  ela roda, troca o programa e reinicia, já na versão nova. Com aparelhos conectados, o programa pergunta
  antes: a transmissão para por alguns segundos e os aparelhos reconectam sozinhos. A versão anterior fica
  guardada até a nova abrir; se a nova não abrir, a anterior volta sozinha e avisa. **Ver novidades** abre
  a página da release.
- **macOS:** **Ver atualização** abre a página da release, para baixar à mão.
- **Linux instalado pelo AUR** (ou em outra pasta do sistema): o programa só avisa; atualize pelo
  gerenciador de pacotes (`paru -Syu`).

A atualização automática só funciona a partir da primeira versão que a trouxe: quem está numa versão
anterior baixa essa primeira à mão, como antes.

## Firewall

Se o firewall do sistema bloquear a porta, os aparelhos não conectam. O programa tenta descobrir isso
sozinho e mostra um aviso no topo da janela com o botão **Liberar**.

| Sistema | O que o programa faz | Liberar à mão |
|---|---|---|
| **Windows** | Confere as regras do Firewall do Windows a cada 2 s. O aviso aparece logo depois de clicar em Cancelar na pergunta do Windows (se ninguém responder, avisa depois de 1 minuto). **Liberar** pede permissão de administrador. | O aviso mostra o passo a passo. |
| **Linux com UFW** (CachyOS, Ubuntu, Mint, Manjaro) | O aviso aparece quando um aparelho tenta conectar e é bloqueado, com o IP dele. O programa lê o registro do sistema (`journalctl -k`), o que exige estar no grupo `wheel` ou `adm`, e o registro do UFW ligado (`sudo ufw logging low`, o padrão). **Liberar** pede a sua senha. | `sudo ufw allow 1935/tcp` |
| **Linux com firewalld** (Fedora, openSUSE) | O aviso aparece se a porta estiver bloqueada em todas as zonas ativas. **Liberar** pede a sua senha. | `sudo firewall-cmd --permanent --add-port=1935/tcp` e `sudo firewall-cmd --reload` |
| **macOS** | Não confere: o Mac pergunta na primeira vez (clique em **Permitir**). | **Ajustes do Sistema → Rede → Firewall → Opções** |

O firewall de antivírus (Kaspersky, Norton…) o programa não consegue ver. Redes de "convidado" e algumas
redes públicas bloqueiam a comunicação entre aparelhos, mesmo com o firewall liberado.

## Problemas comuns

| Problema | O que fazer |
|---|---|
| O aparelho não conecta | Confira se está na mesma rede Wi-Fi que o PC e se usou o IP mostrado na janela. Veja também [Firewall](#firewall). |
| "Não foi possível abrir a porta 1935" | Outro programa usa a porta (MonaServer, nginx, outro servidor RTMP). Feche-o ou troque a porta em **Configurações**. |
| "O nome já está em uso" | Dois aparelhos com o mesmo nome. Troque o nome em um deles. |
| O OBS mostra tela preta | Confira se o nome na Entrada do OBS é igual ao do aparelho (maiúsculas contam) e se "Arquivo local" está desmarcado. |
| O atraso fica crescendo | Wi-Fi fraco: aproxime o controle do roteador, ou use a rede 5 GHz. Aperte **Ir para o ao vivo**. Baixar a resolução ou o bitrate no app ajuda. |
| "OBS: desligado" | Normal se o WebSocket do OBS não estiver ligado: ele só é usado para criar fontes e reiniciar o buffer do OBS. |
| Vários IPs no topo | O PC está em mais de uma rede. Use o IP da rede em que o aparelho está. |
| A janela "sumiu" | Ela está na bandeja (ícone perto do relógio). Abrir o programa de novo também a traz de volta. |

## Para desenvolvedores

### Estrutura do projeto

```
captai-server/
├── main.go               início do programa (com janela ou --sem-janela)
├── rsrc_windows_amd64.syso   ícone e versão do .exe (gerado a partir de assets/app.rc)
├── assets/               Icon.png (janela), Icon.ico e app.rc (.exe do Windows)
├── CHANGELOG.md          o que mudou em cada versão
├── docs/                 imagens do README
├── scripts/              macos-app.sh (.app do macOS), appimage.sh (AppImage do Linux),
│                         conferir-release.sh (confere CHANGELOG, PKGBUILD e notas)
├── packaging/linux/      atalho do menu, instalar.sh e desinstalar.sh (vão no .tar.gz)
├── packaging/aur/        PKGBUILD do AUR e como publicar
├── cmd/genicon/          gera os ícones
├── .github/workflows/    testes e compilação das releases
└── internal/
    ├── app/              núcleo: servidor, OBS, sinal dos aparelhos, verificação de versão nova
    ├── ui/               janela (Fyne): aparelhos, tutorial, configurações, registro, bandeja
    ├── firewall/         firewall do Windows e do Linux (UFW e firewalld)
    ├── system/           cópia única, iniciar com o Windows, trazer a janela para a frente
    ├── update/           atualização automática (Windows e Linux)
    ├── rtmp/             servidor RTMP
    ├── obsws/            cliente do WebSocket do OBS
    ├── config/           configurações salvas
    └── netinfo/          IPs do PC na rede local
```

O `rsrc_windows_amd64.syso` precisa ficar na raiz, ao lado do `main.go`: é de lá que o Go o embute no
`.exe`. Os arquivos que só valem para um sistema terminam em `_windows.go`, `_linux.go`, `_unix.go` ou
`_other.go`.

### Compilação automática (GitHub Actions)

Não é preciso compilar à mão para lançar uma versão. No GitHub, em **Releases → Draft a new release**, crie
a tag `vX.Y.Z` (ex.: `v1.3.0`), escreva as notas **sem anexar arquivos** e clique em **Publish release**.
Em alguns minutos o workflow [`release.yml`](.github/workflows/release.yml) confere a versão, roda os
testes e anexa na release os arquivos abaixo.

Antes de compilar, o [`scripts/conferir-release.sh`](scripts/conferir-release.sh) confere três coisas. Se
uma delas falhar, nada é compilado:

- o `CHANGELOG.md` tem a seção `## vX.Y.Z` da tag (prova que a tag foi criada no commit certo);
- o `pkgver` do PKGBUILD do AUR é a mesma versão;
- nem a seção do CHANGELOG nem as notas da release têm `@nome` fora de crases, que o GitHub transforma em
  menção e avisa quem tem esse nome.

Se o problema for nas notas, edite a release e, em **Actions**, rode o workflow de novo (**Re-run all
jobs**). Se for no CHANGELOG ou no PKGBUILD, corrija no `main`, apague a release e a tag e publique de novo.

Arquivos anexados:

- o `.exe` do Windows, com ícone e a versão da tag;
- o `.tar.gz` do Linux, compilado num container do Ubuntu 22.04 (um passo confere que o programa exige no
  máximo a glibc 2.35, para abrir em distros mais antigas);
- o AppImage do Linux, com o mesmo binário, montado por [`scripts/appimage.sh`](scripts/appimage.sh);
- o `.app` do macOS (Intel e Apple Silicon num arquivo só, montado por
  [`scripts/macos-app.sh`](scripts/macos-app.sh));
- o `SHA256SUMS.txt`, depois do `.exe` e dos arquivos do Linux. A atualização automática só oferece a
  versão nova quando ele já está na release. O Mac não segura isso: as máquinas macOS do GitHub às vezes
  ficam muito tempo na fila, então a soma do `.zip` entra no `SHA256SUMS.txt` quando o job do Mac terminar.
  Se o Mac falhar ou não conseguir máquina, em **Actions** rode de novo só os jobs que falharam (**Re-run
  failed jobs**).

Cada arquivo ganha também uma *attestation* do GitHub (veja [Download](#download)).

O andamento aparece na aba **Actions** do repositório. A cada envio para o `main`, o
[`testes.yml`](.github/workflows/testes.yml) roda os testes no Linux e no Windows, compila o Linux do jeito
da release, testa o `instalar.sh`, monta o AppImage e testa a conferência da release. O
[`macos-teste.yml`](.github/workflows/macos-teste.yml) roda só quando pedido (**Actions → Teste no macOS →
Run workflow**): roda os testes num Mac, monta o `.app` e confere se o servidor abre a porta (sem janela:
os Macs do GitHub não têm placa de vídeo).

### Compilar à mão

Precisa do **Go 1.27** ou mais novo. A janela usa o [Fyne](https://fyne.io), que precisa de um
compilador C (cgo). Todos os comandos são rodados na raiz do projeto. Sem `-X main.version=...`, a versão
fica `dev` e o programa não procura versão nova. `captai-server --versao` mostra a versão.

**Windows.** Instale um GCC (por exemplo `winget install BrechtSanders.WinLibs.POSIX.UCRT`) e rode:

```powershell
go build -ldflags "-H windowsgui -s -w" -o CaptaiServer.exe .
```

Para gerar de novo o ícone e as informações de versão do `.exe` (depois de mudar o ícone ou a versão):

```powershell
go run ./cmd/genicon
windres -O coff -i assets/app.rc -o rsrc_windows_amd64.syso
```

> Se a pasta do usuário tiver espaço ou acento (ex.: `C:\Users\Fulano Silva`), o linker do GCC falha com
> "linker script file ... appears multiple times". Instale ou copie o GCC numa pasta sem espaços
> (ex.: `C:\w64`) e use `set CC=C:\w64\bin\gcc.exe`.

**Linux.** Instale os pacotes de desenvolvimento de OpenGL/X11/Wayland (Debian/Ubuntu:
`sudo apt install gcc libgl1-mesa-dev xorg-dev libxkbcommon-dev libwayland-dev`) e rode:

```sh
go build -ldflags "-s -w" -o captai-server .
```

**macOS.** Precisa das ferramentas de linha de comando do Xcode (`xcode-select --install`). Para o `.app`
com ícone, Intel e Apple Silicon:

```sh
scripts/macos-app.sh 1.2.3
```

**Sem janela.** `captai-server --sem-janela` roda só o servidor e mostra o estado no terminal (útil em
servidores ou para testes). `--porta 1936` troca a porta.

### Testes

```sh
go test ./...
```

Sem placa de vídeo ou sem os pacotes de OpenGL, use `CGO_ENABLED=0 go test -tags ci ./...` (a janela é
desenhada por software).

Os testes de integração usam o `ffmpeg` (se estiver instalado) para publicar e ler streams de verdade:
nome repetido, leitor conectando antes do aparelho, leitor lento (atraso de saída) e "Ir para o ao vivo".
A imagem do README é gerada com `SCREENSHOT=1 go test -tags ci -run TestCapturaDeTela ./internal/ui`.

Para simular aparelhos à mão:

```sh
ffmpeg -re -f lavfi -i testsrc2=size=1920x1080:rate=30 -f lavfi -i sine -c:v libx264 -preset ultrafast -tune zerolatency -g 30 -c:a aac -f flv rtmp://127.0.0.1:1935/live/drone
ffplay -fflags nobuffer -flags low_delay rtmp://127.0.0.1:1935/live/drone
```

Para simular Wi-Fi ruim: no Windows, a ferramenta *clumsy*; no Linux, `tc qdisc ... netem`.

### Como funciona

- Servidor RTMP próprio (`internal/rtmp`): handshake simples, chunk stream, comandos AMF0 de quem
  publica (`connect`, `releaseStream`, `FCPublish`, `createStream`, `publish`...) e de quem lê
  (`play`). Aceita H.264/AAC e repassa Enhanced RTMP (HEVC/AV1) sem mexer nos pacotes.
- **Sem GOP cache e sem buffer**: cada pacote é repassado no instante em que chega. Quando o OBS entra,
  recebe primeiro o `onMetaData` e os *sequence headers*, e depois o vídeo a partir do próximo
  quadro-chave.
- Cada leitor tem sua própria fila: o aparelho nunca espera por um leitor lento.
- Aparelho sem enviar dados por 8 s é considerado desconectado.
- Cliente obs-websocket v5 próprio (`internal/obsws`).

## Licença

[MIT](LICENSE): pode usar, copiar, modificar e distribuir, inclusive comercialmente, mantendo o aviso de
copyright.
