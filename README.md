# CaptaíServer

**Servidor RTMP para OBS.**

Recebe o vídeo de **drones DJI, celulares ou qualquer aparelho RTMP** e entrega ao **OBS Studio**
com o **menor atraso possível**. Não precisa de VLC, nginx nem MonaServer.

- Vários aparelhos ao mesmo tempo, cada um com seu nome: `rtmp://IP-DO-PC:1935/live/nome-do-dispositivo`
- A janela mostra o tutorial, a lista de aparelhos conectados, o **atraso** de cada um e um botão
  **Ir para o ao vivo**.
- Não decodifica vídeo: só recebe e repassa pacotes. Usa CPU e RAM quase nulas.
- Windows, Linux e macOS (Intel e Apple Silicon, **experimental**). No Windows é só executar o `.exe`, sem instalar nada.

![Janela do programa com um aparelho conectado](docs/tela-principal.png)

**Download:** na página de [Releases](https://github.com/ArthurV1nicius/captai-server/releases/latest),
baixe o `CaptaiServer.exe` (Windows), o `captai-server-linux-amd64.tar.gz` (Linux) ou o
`CaptaiServer-macos.zip` (macOS 12 ou mais novo, Intel e Apple Silicon).

> **macOS é experimental.** O programa compila e passa nos testes num Mac (servidor RTMP e comunicação com
> o OBS), e o servidor funciona, mas a janela ainda não foi vista num Mac de verdade: os Macs usados nos
> testes automáticos não têm placa de vídeo para abri-la. Se você usar no Mac, conte como foi em
> [Issues](https://github.com/ArthurV1nicius/captai-server/issues).

**Primeira vez no macOS:** abra o `.zip` e arraste o **CaptaiServer** para a pasta **Aplicativos**. O
programa não tem a assinatura paga da Apple, então na primeira vez o Mac diz que não pode verificá-lo.
Clique em **OK**, vá em **Ajustes do Sistema → Privacidade e Segurança**, role até o aviso sobre o
CaptaiServer e clique em **Abrir mesmo assim**. Nas próximas vezes ele abre direto. Se o Mac perguntar se o
programa pode receber conexões ou acessar a rede local, clique em **Permitir**: sem isso os aparelhos não
conectam. No macOS a "bandeja" é o ícone na barra de menus, no topo da tela.

## Como usar

1. Abra o programa. Na primeira vez o Windows pergunta sobre o firewall: clique em **Permitir**
   (rede privada). Se a pessoa recusar, o programa avisa e oferece o botão **Liberar**.
2. No aparelho, use o endereço mostrado no topo da janela, trocando `nome-do-dispositivo` por um nome
   seu, por exemplo `rtmp://192.168.0.10:1935/live/drone`.
   - No app DJI: **Transmissão ao vivo → RTMP personalizado** (o nome do menu muda conforme o app).
   - O celular ou o controle precisa estar na **mesma rede Wi-Fi** que o PC.
   - Cada aparelho precisa de um nome diferente. Se dois usarem o mesmo nome, o segundo é recusado
     e a janela mostra um aviso.
3. No OBS, crie uma **Fonte de mídia** para cada aparelho (veja abaixo). O endereço é
   `rtmp://127.0.0.1:1935/live/<nome>`; o botão **Copiar URL do OBS** copia o endereço pronto.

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
- mostra em cada aparelho qual fonte do OBS lê o vídeo dele; se nenhuma lê (por exemplo, se a fonte foi
  apagada no OBS), aparece o botão **Criar no OBS**. Ele pergunta a cena (**Na cena atual** ou
  **Escolher a cena**, com a lista de cenas do OBS sempre em dia) e se quer **Silenciar o áudio do aparelho** (desmarcado no começo; a última escolha é lembrada), e cria a fonte `RTMP – <nome>` com as
  configurações acima (se já existir uma fonte lendo o aparelho, mesmo criada à mão com outro nome, só corrige as configurações, sem duplicar);
- pode **perguntar** se você quer criar a fonte quando um aparelho conecta (em **Configurações**, desligado
  por padrão). A pergunta só aparece se nenhuma fonte do OBS já lê o aparelho, abre dentro da janela do programa
  se ele estiver em primeiro plano, ou numa janelinha própria no
  centro da tela (mesmo com o programa minimizado)
  e vem com a última cena e a última opção de áudio usadas. "Agora não" só pergunta de novo quando o
  aparelho reconectar; o botão **Criar no OBS** continua disponível. Se o aparelho desconectar com a
  pergunta aberta, ela fecha sozinha;
- reinicia a Fonte de mídia ao apertar **Ir para o ao vivo**, para esvaziar o buffer do próprio OBS.

A porta e a senha são lidas das configurações do próprio OBS, no mesmo PC. A fonte nunca é apagada quando
o aparelho desconecta, para não perder a posição e o tamanho na cena.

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

O atraso entre a câmera e o PC (link do drone e codificação no app DJI, ~0,5 s) acontece antes de o
vídeo chegar ao PC e não pode ser medido pelo programa. Para medir o atraso total, filme com o drone
um cronômetro na tela do PC e compare com o que aparece no OBS.

### Atraso esperado

| Etapa | Atraso típico |
|---|---|
| Câmera → controle/celular (link DJI) | 120–250 ms |
| App DJI codificando e enviando RTMP | 200–500 ms |
| Wi-Fi celular → PC | 10–100 ms |
| **Servidor (repasse)** | **< 5 ms** |
| OBS (Fonte de mídia sem buffer) | 100–300 ms |
| **Total no OBS** | **~0,5–1,2 s** |

## Configurações

Ficam em **Configurações** e são lembradas na próxima vez:

- **Porta** (padrão 1935);
- **Pulo automático para o ao vivo** e o limite (desligado por padrão);
- **Perguntar se quer criar a fonte no OBS** quando um aparelho conectar (desligado por padrão). A cena e o
  áudio são escolhidos na pergunta, e a última escolha é lembrada;
- **Senha dos aparelhos** (vazia por padrão). Com senha, o endereço do aparelho fica
  `rtmp://IP:1935/live/nome?senha=...` (o programa já mostra o endereço completo) e quem não souber a
  senha não conecta: útil em eventos com Wi-Fi compartilhado. O OBS continua lendo sem senha, pelo
  `127.0.0.1`. Também são aceitos `chave=` e `key=` no lugar de `senha=`.

- **Programa:**
  - **Fechar a janela deixa o programa rodando na bandeja** (ligado por padrão): o X esconde a janela e o
    servidor continua recebendo os aparelhos. Para abrir, clique no ícone perto do relógio; para fechar de
    verdade, botão direito no ícone → **Sair**;
  - **Avisar quando houver versão nova** (ligado por padrão): 10 s depois de abrir (e a cada 12 h) o programa
    consulta a última release no GitHub; se houver uma mais nova, mostra uma barra com o botão **Baixar**.
    A versão atual aparece embaixo, ao lado do botão Registro;
  - **Iniciar com o Windows** (desligado por padrão): abre direto na bandeja, sem mostrar a janela.

Abrir o programa de novo com ele já aberto (inclusive escondido na bandeja) só traz a janela que já está
aberta para a frente, em vez de abrir uma segunda cópia (Windows, Linux e macOS). No Linux, o menu do ícone
da bandeja muda com a janela: **Minimizar para a bandeja** com ela aberta e **Mostrar CaptaíServer** com ela
escondida ou minimizada.

Arquivo: `%APPDATA%\captai-server\config.json` (Windows) ou
`~/.config/captai-server/config.json` (Linux) ou
`~/Library/Application Support/captai-server/config.json` (macOS). Quem usava a versão com o nome antigo
("Servidor RTMP → OBS") tem as configurações trazidas sozinhas na primeira vez.

O botão **Registro** mostra o que aconteceu (conexões, quedas, erros), útil para descobrir problemas.

## Problemas comuns

| Problema | O que fazer |
|---|---|
| O aparelho não conecta | Confira se está na mesma rede Wi-Fi que o PC e se usou o IP mostrado na janela. Se o Firewall do Windows estiver bloqueando, o programa mostra um aviso no topo da janela com o botão **Liberar** (pede permissão de administrador) e o passo a passo para liberar à mão. Ele confere as regras a cada 2 s (o aviso aparece logo depois de clicar em Cancelar na pergunta do Windows; se ninguém responder, avisa depois de 1 minuto); o firewall de antivírus (Kaspersky, Norton…) ele não consegue ver. **No Linux:** com **UFW** (CachyOS, Ubuntu, Mint, Manjaro), o aviso aparece quando um aparelho tenta conectar e é bloqueado (o programa lê o registro do sistema, o que exige estar no grupo `wheel` ou `adm`); com **firewalld** (Fedora, openSUSE), aparece se a porta estiver bloqueada. O botão **Liberar** pede a sua senha; à mão: `sudo ufw allow 1935/tcp`, ou `sudo firewall-cmd --permanent --add-port=1935/tcp` e `sudo firewall-cmd --reload`. Redes de "convidado" e algumas redes públicas bloqueiam a comunicação entre aparelhos. |
| "Não foi possível abrir a porta 1935" | Outro programa usa a porta (MonaServer, nginx, outro servidor RTMP). Feche-o ou troque a porta em **Configurações**. |
| "O nome já está em uso" | Dois aparelhos com o mesmo nome. Troque o nome em um deles. |
| O OBS mostra tela preta | Confira se o nome na Entrada do OBS é igual ao do aparelho (maiúsculas contam) e se "Arquivo local" está desmarcado. |
| O atraso fica crescendo | Wi-Fi fraco: aproxime o controle do roteador, ou use a rede 5 GHz. Aperte **Ir para o ao vivo**. Baixar a resolução ou o bitrate no app ajuda. |
| "OBS: desligado" | Normal se o WebSocket do OBS não estiver ligado: ele só é usado para criar fontes e reiniciar o buffer do OBS. |
| Vários IPs no topo | O PC está em mais de uma rede. Use o IP da rede em que o aparelho está. |

## Compilar

### Compilação automática (GitHub Actions)

Não é preciso compilar à mão para lançar uma versão. No GitHub, em **Releases → Draft a new release**, crie a
tag `vX.Y.Z` (ex.: `v1.1.0`), escreva as notas **sem anexar arquivos** e clique em **Publish release**. Em
alguns minutos o workflow [`release.yml`](.github/workflows/release.yml) roda os testes, compila o `.exe` do
Windows (com ícone e a versão da tag), o binário do Linux e o `.app` do macOS (Intel e Apple Silicon num
arquivo só, montado por [`scripts/macos-app.sh`](scripts/macos-app.sh)), e anexa os três na release. O andamento aparece
na aba **Actions** do repositório. A cada envio para o `main`, o [`testes.yml`](.github/workflows/testes.yml)
roda os testes no Linux. O [`macos-teste.yml`](.github/workflows/macos-teste.yml) roda só quando pedido
(**Actions → Teste no macOS → Run workflow**): roda os testes num Mac, monta o `.app` e confere se o
servidor abre a porta (sem janela: os Macs do GitHub não têm placa de vídeo).

### À mão

Precisa do **Go 1.24+**. A janela usa o [Fyne](https://fyne.io), que precisa de um compilador C (cgo).

### Windows

Instale um GCC (por exemplo `winget install BrechtSanders.WinLibs.POSIX.UCRT`) e rode:

```powershell
go build -ldflags "-H windowsgui -s -w" -o CaptaiServer.exe .
```

O ícone e as informações de versão do `.exe` vêm do arquivo `rsrc_windows_amd64.syso`, que o Go
embute sozinho. Para gerá-lo de novo (depois de mudar o ícone ou a versão):

```powershell
go run ./cmd/genicon
windres -O coff -i winres/app.rc -o rsrc_windows_amd64.syso
```

> Se a pasta do usuário tiver espaço ou acento (ex.: `C:\Users\Fulano Silva`), o linker do GCC falha com
> "linker script file ... appears multiple times". Instale ou copie o GCC numa pasta sem espaços
> (ex.: `C:\w64`) e use `set CC=C:\w64\bin\gcc.exe`.

### Linux

Instale os pacotes de desenvolvimento de OpenGL/X11 (Debian/Ubuntu:
`sudo apt install gcc libgl1-mesa-dev xorg-dev libxkbcommon-dev libwayland-dev`) e rode:

```sh
go build -ldflags "-s -w" -o captai-server .
```

Para executar, não precisa de nada além do ambiente gráfico.

### macOS

Precisa das ferramentas de linha de comando do Xcode (`xcode-select --install`). Para o `.app` com ícone,
Intel e Apple Silicon:

```sh
scripts/macos-app.sh 1.2.3
```

### Sem janela

`captai-server --sem-janela` roda só o servidor e mostra o estado no terminal (útil em servidores
ou para testes). `--porta 1936` troca a porta.

## Testes

```sh
go test ./...
```

Os testes de integração usam o `ffmpeg` (se estiver instalado) para publicar e ler streams de verdade:
nome repetido, leitor conectando antes do aparelho, leitor lento (atraso de saída) e "Ir para o ao vivo".

Para simular aparelhos à mão:

```sh
ffmpeg -re -f lavfi -i testsrc2=size=1920x1080:rate=30 -f lavfi -i sine -c:v libx264 -preset ultrafast -tune zerolatency -g 30 -c:a aac -f flv rtmp://127.0.0.1:1935/live/drone
ffplay -fflags nobuffer -flags low_delay rtmp://127.0.0.1:1935/live/drone
```

Para simular Wi-Fi ruim: no Windows, a ferramenta *clumsy*; no Linux, `tc qdisc ... netem`.

## Como funciona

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
