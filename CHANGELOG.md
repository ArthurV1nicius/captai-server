# Mudanças

As versões e os arquivos para baixar ficam em
[Releases](https://github.com/ArthurV1nicius/captai-server/releases).

## v1.3.3 (16/12/2026)

- **Aviso de versão nova:** o programa procura a cada hora e quando a janela volta da bandeja. Antes,
  procurava só ao iniciar e depois a cada 12 h; como fechar a janela deixa o programa na bandeja, "fechar e
  abrir" não fazia a procura. Uma versão fechada no X da barra não volta a aparecer a cada hora.
- **Linux:** novo download em **AppImage** (`captai-server-x86_64.AppImage`), um arquivo só, que também
  se atualiza sozinho. O `.tar.gz` continua.
- **Downloads:** cada arquivo da release ganha uma *attestation* do GitHub, que prova que ele foi compilado
  pelo GitHub Actions a partir deste repositório.
- **Release:** antes de compilar, o GitHub confere se o CHANGELOG e o PKGBUILD estão na versão da tag e se
  as notas não têm menção acidental (`@nome` fora de crases).

## v1.3.2 (15/12/2026)

- **Criar fonte no OBS:** clicar numa cena da lista agora sempre a escolhe. Antes, o clique na cena
  que já estava destacada não fazia nada.
- **Criar fonte no OBS:** a cena lembrada da última vez é esquecida se não existir mais no OBS
  (apagada ou renomeada). Nesse caso, a pergunta já vem com "Na cena atual" marcado. Se a cena
  escolhida sumir do OBS com a janela aberta, o campo é limpo.
- **Barra de baixo:** o recado sobre o OBS (por exemplo, "O OBS parece fechado") não fica mais quase
  apagado no tema escuro.

## v1.3.1 (15/12/2026)

- **Linux, notificações:** aparecem com o nome **CaptaíServer** (antes, `io.github.arthurv1nicius...`) e
  somem sozinhas depois de alguns segundos (antes, ficavam na tela até alguém fechar). O nome e o ícone
  aparecem com o atalho instalado pelo `instalar.sh` ou pelo AUR.
- **Linux:** o `.tar.gz` não traz mais o modelo do atalho (`captai-server.desktop`), que dava o erro
  "Não foi possível encontrar o programa `@EXEC@`" ao ser clicado. O `instalar.sh` cria o atalho sozinho,
  agora com o nome `io.github.arthurv1nicius.captai-server.desktop`, e apaga o da v1.3.0.

## v1.3.0 (15/12/2026)

- **Atualização automática no Windows e no Linux:** o botão **Atualizar agora** baixa a versão nova, confere
  a soma SHA256, troca o programa e reinicia. Se a versão nova não abrir, a anterior volta sozinha. Com
  aparelhos conectados, o programa pergunta antes. No macOS, o botão **Ver atualização** abre a página.
  Só vale a partir da versão seguinte a esta: a primeira com o recurso ainda precisa ser baixada à mão.
- **Senha escondida** no endereço do aparelho (botão de olho). O **Copiar** continua copiando o endereço
  completo. O campo Senha das Configurações também esconde a senha.
- Mais espaço entre o endereço e o botão **Copiar**; versão no rodapé mais legível; sem os espaços
  sobrando em volta das setas dos tutoriais.
- **Linux:** binário compilado no Ubuntu 22.04, para abrir também em distros mais antigas (Ubuntu 22.04,
  Debian 12, Mint 21 e mais novas). O `.tar.gz` traz o `instalar.sh`, que coloca o programa no menu de
  aplicativos com o ícone, e o `desinstalar.sh`.
- **Pacote para o AUR** (Arch, CachyOS, Manjaro): `packaging/aur`.
- Release com o arquivo `SHA256SUMS.txt`, para conferir os downloads.
- Projeto organizado em pastas (`internal/app`, `internal/ui`, `internal/firewall`, `internal/system`,
  `internal/update`).

## v1.2.1 (14/12/2026)

- **Uma cópia só do programa no Windows, no Linux e no macOS:** abrir de novo traz a janela que já está
  aberta. O aviso de porta ocupada só aparece quando outro programa usa a porta.
- **"Abrir" pela bandeja traz a janela para a frente**, mesmo minimizada.
- **Linux:** o menu da bandeja muda com a janela (**Minimizar para a bandeja** / **Mostrar CaptaíServer**).
- **Linux, firewall:** com **UFW**, o programa avisa quando um aparelho é bloqueado; com **firewalld**,
  avisa se a porta estiver bloqueada. O aviso traz o comando para liberar e o botão **Liberar**.

## v1.2.0 (14/12/2026)

- **Versão para macOS (experimental)**, num arquivo só para Macs Intel e Apple Silicon.

## v1.1.3 (14/12/2026)

- **Registro:** atualiza sozinho enquanto está aberto, abre nas linhas mais recentes, ganhou o botão
  **Copiar tudo** e ficou só de leitura. Fecha com clique fora ou Esc.
- **Configurações:** margem igual nos quatro lados.

## v1.1.2 (14/12/2026)

- **Configurações** divididas em blocos (Aparelhos, Ao vivo automático, OBS, Programa), com textos mais
  curtos. O limite do pulo automático só aparece com o pulo ligado.
- **Esc ou clique fora** fecham as Configurações sem salvar.
- **Pergunta "criar a fonte?":** setas ← → escolhem o botão, Enter confirma e Esc responde "Agora não".
- **Avisos, erros e Registro:** Esc fecha (e Enter também, nos avisos e erros).

## v1.1.1 (14/12/2026)

- **Windows:** tentativa de mostrar o nome **CaptaíServer** e o ícone nas notificações, em vez do
  identificador `io.github.arthurv1nicius.captai-server` (em alguns PCs o Windows continua mostrando o
  identificador).
- Configurações: a opção do pulo automático passou a se chamar **"Pular quando o atraso passar de"**.

## v1.1.0 (14/12/2026)

- Novo nome: **CaptaíServer** (antes "Servidor RTMP → OBS"). As configurações e o "Iniciar com o Windows"
  da versão antiga são trazidos automaticamente.
- Aviso quando o **Firewall do Windows** bloqueia o programa, com o botão **Liberar**.
- Aviso de **conexão instável** no card do aparelho.
- **Ir para o ao vivo** automático, que espera o sinal estabilizar.
- **Senha opcional** para os aparelhos.
- Ícone na **bandeja**, opção **Iniciar com o Windows** e uma cópia só do programa aberta por vez.
- Aviso quando há **versão nova**.
- A pergunta de criar a fonte fecha sozinha quando o aparelho desconecta.
- **Silenciar o áudio do aparelho** começa desmarcado, e a última escolha vira o padrão.
- Seletor de cena mais compacto.
- Versão para **Linux**.

## v1.0.0 (13/12/2026)

Primeira versão (Windows).

- Medidor de atraso por aparelho, com cores, e o botão **Ir para o ao vivo**.
- Botão **Criar no OBS**: escolhe a cena e se o áudio começa mudo.
- Opção de **perguntar se quer criar a fonte** quando um aparelho conecta.
- Mostra qual fonte do OBS lê cada aparelho.
- Tutorial de criação da fonte e de como ligar o WebSocket do OBS.
