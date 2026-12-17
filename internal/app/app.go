package app

import (
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ArthurV1nicius/captai-server/internal/config"
	"github.com/ArthurV1nicius/captai-server/internal/rtmp"
)

// App junta o servidor RTMP, o OBS e as configurações. A interface só lê daqui.
type App struct {
	hub *rtmp.Hub
	srv *rtmp.Server
	obs *OBSManager

	mu        sync.Mutex
	cfg       config.Config
	listenErr string
	logs      []string

	// OnWarning é chamado quando há algo para avisar na janela.
	OnWarning func(string)

	// OnAskCreate é chamado (em outra goroutine) quando um aparelho conecta,
	// a pergunta está ligada e nenhuma fonte do OBS lê o aparelho.
	OnAskCreate func(name string)

	// OnDisconnect é chamado (em outra goroutine) quando um aparelho desconecta.
	OnDisconnect func(name string)

	autoMu sync.Mutex
	auto   map[string]*autoState
	stop   chan struct{}
	// checkNow pede uma procura de versão nova fora de hora (janela reaberta)
	checkNow chan struct{}
}

type autoState struct {
	overSince time.Time
	lastJump  time.Time
	signal    signalTracker
}

// NewApp cria e liga tudo.
func NewApp(cfg config.Config) *App {
	a := &App{cfg: cfg, hub: rtmp.NewHub(), auto: map[string]*autoState{}, stop: make(chan struct{}), checkNow: make(chan struct{}, 1)}
	a.srv = rtmp.NewServer(a.hub)
	a.srv.Logf = a.Logf
	a.srv.SetPassword(cfg.DevicePassword)
	a.obs = NewOBSManager(a)
	a.hub.OnEvent = a.onEvent
	return a
}

// Start abre a porta e começa a procurar o OBS.
func (a *App) Start() {
	a.Logf("CaptaíServer v%s", Version)
	a.listen(a.Config().Port)
	go a.obs.Run()
	go a.autoLoop()
	go a.retryListen()
}

// retryListen tenta abrir a porta de novo enquanto ela estiver ocupada.
func (a *App) retryListen() {
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-a.stop:
			return
		case <-t.C:
		}
		if a.ListenError() != "" {
			a.listen(a.Config().Port)
		}
	}
}

// Close encerra tudo e libera a porta.
func (a *App) Close() {
	select {
	case <-a.stop:
	default:
		close(a.stop)
	}
	a.obs.Close()
	a.srv.Close()
}

func (a *App) listen(port int) bool {
	err := a.srv.Listen(fmt.Sprintf(":%d", port))
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		msg := fmt.Sprintf("A porta %d está ocupada por outro programa. Feche a outra cópia deste programa, "+
			"o MonaServer ou outro servidor RTMP que esteja aberto (ou troque a porta em Configurações). "+
			"Tentando de novo a cada 3 s...", port)
		if a.listenErr == "" {
			a.logLocked(fmt.Sprintf("porta %d: %v", port, err))
		}
		a.listenErr = msg
		return false
	}
	if a.listenErr != "" {
		a.logLocked(fmt.Sprintf("porta %d aberta", port))
	}
	a.listenErr = ""
	return true
}

// ListenError devolve o erro de abertura da porta, se houver.
func (a *App) ListenError() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.listenErr
}

// Config devolve uma cópia das configurações.
func (a *App) Config() config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

// SetConfig aplica e salva as configurações. Se a porta mudar, reabre o servidor.
func (a *App) SetConfig(c config.Config) error {
	old := a.Config()
	if c.Port != old.Port || a.ListenError() != "" {
		if !a.listen(c.Port) {
			return fmt.Errorf("%s", a.ListenError())
		}
	}
	a.mu.Lock()
	a.cfg = c
	a.mu.Unlock()
	a.srv.SetPassword(c.DevicePassword)
	if c.AutoCreate && !old.AutoCreate {
		go a.obs.EnsureAll()
	}
	return config.Save(c)
}

// OBS é a ligação com o OBS (WebSocket).
func (a *App) OBS() *OBSManager { return a.obs }

// Streams é a lista dos aparelhos conectados agora.
func (a *App) Streams() []rtmp.StreamInfo { return a.hub.Snapshot() }

// PrepareScreenshot é usado só pela captura de tela do README
// (internal/ui/screenshot_test.go): escuta na porta de teste, mostra o OBS
// como conectado e a porta padrão no endereço.
func (a *App) PrepareScreenshot(port int) error {
	if !a.listen(port) {
		return fmt.Errorf("%s", a.ListenError())
	}
	a.obs.mu.Lock()
	a.obs.status = OBSStatus{Connected: true, Text: "OBS: conectado"}
	a.obs.mu.Unlock()
	a.mu.Lock()
	a.cfg.Port = 1935
	a.mu.Unlock()
	return nil
}

// Logf anota uma linha no Registro do programa.
func (a *App) Logf(format string, args ...any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.logLocked(fmt.Sprintf(format, args...))
}

func (a *App) logLocked(s string) {
	line := time.Now().Format("15:04:05") + "  " + s
	log.Println(s)
	a.logs = append(a.logs, line)
	if len(a.logs) > 300 {
		a.logs = append([]string(nil), a.logs[len(a.logs)-300:]...)
	}
}

// Logs devolve o registro recente.
func (a *App) Logs() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return strings.Join(a.logs, "\n")
}

func (a *App) warn(msg string) {
	a.Logf("%s", msg)
	if f := a.OnWarning; f != nil {
		f(msg)
	}
}

func (a *App) onEvent(e rtmp.Event) {
	switch e.Kind {
	case rtmp.EventPublish:
		if a.Config().AutoCreate {
			a.obs.Ensure(e.Name)
		}
	case rtmp.EventRejected:
		a.warn(e.Msg)
	case rtmp.EventUnpublish:
		a.autoMu.Lock()
		delete(a.auto, e.Name)
		a.autoMu.Unlock()
		if f := a.OnDisconnect; f != nil {
			f(e.Name)
		}
	}
}

// DeviceURL é o endereço para colocar no aparelho (com a senha, se houver).
func (a *App) DeviceURL(ip, name string) string {
	cfg := a.Config()
	u := fmt.Sprintf("rtmp://%s:%d/live/%s", ip, cfg.Port, name)
	if cfg.DevicePassword != "" {
		u += "?senha=" + url.QueryEscape(cfg.DevicePassword)
	}
	return u
}

// OBSURL é o endereço que o OBS usa para ler o aparelho.
func (a *App) OBSURL(name string) string {
	return fmt.Sprintf("rtmp://127.0.0.1:%d/live/%s", a.Config().Port, name)
}

// GoLive pula para o ao vivo no aparelho indicado.
func (a *App) GoLive(name string) {
	in := a.hub.GoLive(name)
	if a.obs.Connected() {
		n, err := a.obs.RestartFor(name)
		if err != nil {
			a.Logf("OBS: não foi possível reiniciar a fonte de %q: %v", name, err)
		} else if n > 0 {
			a.Logf("%q: ir para o ao vivo (fila descartada e %d fonte(s) reiniciada(s) no OBS)", name, n)
			return
		}
	}
	if in >= time.Second {
		// O atraso está no buffer do próprio OBS: reconectar o leitor o esvazia.
		n := a.hub.ReconnectReaders(name)
		a.Logf("%q: ir para o ao vivo (fila descartada, %d leitor(es) reconectando)", name, n)
		return
	}
	a.Logf("%q: ir para o ao vivo (fila descartada)", name)
}

// Signal devolve a qualidade da conexão do aparelho.
func (a *App) Signal(name string) SignalInfo {
	a.autoMu.Lock()
	defer a.autoMu.Unlock()
	if st := a.auto[name]; st != nil {
		return st.signal.info(time.Now())
	}
	return SignalInfo{}
}

// autoLoop acompanha os aparelhos a cada 250 ms: a qualidade da conexão
// (aviso de sinal instável) e, se ligado, o "Ir para o ao vivo" automático.
//
// O ao vivo automático só age com o atraso acima do limite por 3 s seguidos
// e com a conexão estável há pelo menos 3 s: com o Wi-Fi oscilando, pular na
// hora faria a imagem "pular" várias vezes; ele espera o sinal firmar e pula
// uma vez só. Entre dois pulos, pelo menos 10 s.
func (a *App) autoLoop() {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-a.stop:
			return
		case <-t.C:
		}
		cfg := a.Config()
		limit := time.Duration(cfg.AutoLiveThreshold * float64(time.Second))
		now := time.Now()
		for _, s := range a.hub.Snapshot() {
			a.autoMu.Lock()
			st := a.auto[s.Name]
			if st == nil {
				st = &autoState{}
				a.auto[s.Name] = st
			}
			started, ended := st.signal.update(s, now)
			sig := st.signal.info(now)
			jump := false
			if cfg.AutoLive && s.Delay() > limit {
				if st.overSince.IsZero() {
					st.overSince = now
				}
				if now.Sub(st.overSince) >= 3*time.Second && sig.StableFor >= 3*time.Second &&
					now.Sub(st.lastJump) >= 10*time.Second {
					jump = true
					st.lastJump = now
					st.overSince = time.Time{}
				}
			} else {
				st.overSince = time.Time{}
			}
			a.autoMu.Unlock()
			if started {
				a.Logf("%q: conexão instável: %s", s.Name, sig.Reason)
			}
			if ended {
				a.Logf("%q: conexão normal de novo", s.Name)
			}
			if jump {
				a.Logf("%q: atraso de %.1f s passou do limite e o sinal está estável, pulando para o ao vivo", s.Name, s.Delay().Seconds())
				go a.GoLive(s.Name)
			}
		}
	}
}
