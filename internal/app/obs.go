package app

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/ArthurV1nicius/captai-server/internal/obsws"
)

// OBSStatus é o estado da conexão com o OBS, para a interface.
type OBSStatus struct {
	Connected bool
	Text      string
	Hint      string
}

// OBSManager mantém a conexão com o obs-websocket, tentando de novo de
// tempos em tempos enquanto o OBS estiver fechado.
type OBSManager struct {
	app *App

	mu     sync.Mutex
	client *obsws.Client
	status OBSStatus
	stop   chan struct{}
	ensure sync.Mutex // uma criação de fonte por vez

	// fontes do OBS que leem cada aparelho (nome do aparelho → nomes das fontes)
	sources  map[string][]string
	srcKnown bool
	scenes   []string
	kickCh   chan struct{}
}

const enableHint = "Para ligar: no OBS, Ferramentas > Configurações do servidor WebSocket > Ativar servidor WebSocket."

// NewOBSManager cria o gerenciador (ainda sem conectar).
func NewOBSManager(a *App) *OBSManager {
	return &OBSManager{app: a, stop: make(chan struct{}), kickCh: make(chan struct{}, 1),
		status: OBSStatus{Text: "OBS: desligado", Hint: enableHint}}
}

// Status devolve o estado atual.
func (o *OBSManager) Status() OBSStatus {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.status
}

// Connected diz se há conexão com o OBS.
func (o *OBSManager) Connected() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.client != nil
}

func (o *OBSManager) get() *obsws.Client {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.client
}

// Close encerra a conexão e para as tentativas.
func (o *OBSManager) Close() {
	select {
	case <-o.stop:
	default:
		close(o.stop)
	}
	if c := o.get(); c != nil {
		c.Close()
	}
}

// Run tenta conectar ao OBS a cada poucos segundos.
func (o *OBSManager) Run() {
	lastErr := ""
	for {
		s := obsws.LoadSettings()
		c, err := obsws.Dial(s.Port, s.Password, obsws.EventInputs|obsws.EventScenes)
		if err == nil {
			o.mu.Lock()
			o.client = c
			o.status = OBSStatus{Connected: true, Text: "OBS: conectado"}
			o.mu.Unlock()
			o.app.Logf("OBS: conectado ao WebSocket (porta %d)", s.Port)
			lastErr = ""
			if o.app.Config().AutoCreate {
				go o.EnsureAll()
			}
			o.watchSources(c)
			o.mu.Lock()
			o.client = nil
			o.sources, o.srcKnown, o.scenes = nil, false, nil
			o.mu.Unlock()
			o.app.Logf("OBS: conexão com o WebSocket encerrada")
		} else {
			st := OBSStatus{Text: "OBS: desligado", Hint: enableHint}
			switch {
			case errors.Is(err, obsws.ErrAuth):
				st.Hint = "A senha do WebSocket do OBS não confere com a salva nas configurações do OBS. Abra Ferramentas > Configurações do servidor WebSocket e clique em Aplicar."
			case s.Found && !s.Enabled:
				st.Hint = "O servidor WebSocket está desativado no OBS. " + enableHint
			case s.Found && s.Enabled:
				st.Hint = fmt.Sprintf("O OBS parece fechado (WebSocket na porta %d).", s.Port)
			}
			o.mu.Lock()
			o.status = st
			o.mu.Unlock()
			if e := err.Error(); e != lastErr && errors.Is(err, obsws.ErrAuth) {
				o.app.Logf("OBS: %v", err)
				lastErr = e
			}
		}
		select {
		case <-o.stop:
			return
		case <-time.After(3 * time.Second):
		}
	}
}

// kick pede uma nova leitura das fontes do OBS.
func (o *OBSManager) kick() {
	select {
	case o.kickCh <- struct{}{}:
	default:
	}
}

// watchSources acompanha as fontes do OBS enquanto a conexão durar: relê a
// lista quando o OBS avisa que uma fonte foi criada, apagada, renomeada ou
// alterada, e a cada 5 s por garantia.
func (o *OBSManager) watchSources(c *obsws.Client) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		o.refreshSources(c)
		o.refreshScenes(c)
		select {
		case <-c.Done():
			return
		case <-o.stop:
			c.Close()
			return
		case <-c.Events():
			time.Sleep(150 * time.Millisecond) // junta eventos seguidos
		case <-o.kickCh:
		case <-t.C:
		}
	}
}

func (o *OBSManager) refreshSources(c *obsws.Client) {
	var list struct {
		Inputs []struct {
			InputName string `json:"inputName"`
		} `json:"inputs"`
	}
	if err := c.Request("GetInputList", map[string]any{"inputKind": "ffmpeg_source"}, &list); err != nil {
		return
	}
	m := map[string][]string{}
	for _, in := range list.Inputs {
		var st struct {
			InputSettings struct {
				Input       string `json:"input"`
				IsLocalFile *bool  `json:"is_local_file"`
			} `json:"inputSettings"`
		}
		if err := c.Request("GetInputSettings", map[string]any{"inputName": in.InputName}, &st); err != nil {
			continue
		}
		if st.InputSettings.IsLocalFile != nil && *st.InputSettings.IsLocalFile {
			continue
		}
		if n := streamOf(st.InputSettings.Input); n != "" {
			m[n] = append(m[n], in.InputName)
		}
	}
	o.mu.Lock()
	if o.client == c {
		o.sources, o.srcKnown = m, true
	}
	o.mu.Unlock()
}

// SourcesFor devolve as fontes do OBS que leem o aparelho. known é false
// enquanto a lista ainda não foi lida (ou o OBS está desconectado).
func (o *OBSManager) SourcesFor(name string) (sources []string, known bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.sources[name], o.srcKnown
}

// InputName é o nome da fonte criada no OBS para um aparelho.
func InputName(name string) string { return "RTMP – " + name }

func (o *OBSManager) inputSettings(name string) map[string]any {
	return map[string]any{
		"is_local_file":       false,
		"input":               o.app.OBSURL(name),
		"buffering_mb":        0,
		"reconnect_delay_sec": 1,
		"hw_decode":           true,
		"ffmpeg_options":      "fflags=nobuffer flags=low_delay",
		"close_when_inactive": false,
		"restart_on_activate": false,
	}
}

// Ensure é chamado quando um aparelho conecta com a opção ligada (em segundo
// plano). Se uma fonte do OBS já lê o aparelho, só confere as configurações
// dela. Se nenhuma lê, pergunta na janela (App.OnAskCreate); sem janela
// (modo --sem-janela), cria direto com as últimas escolhas.
func (o *OBSManager) Ensure(name string) {
	go func() {
		c := o.get()
		if c == nil {
			return
		}
		existing, err := o.inputsFor(c, name)
		if err != nil {
			o.app.Logf("OBS: não foi possível ler as fontes: %v", err)
			return
		}
		if len(existing) == 0 {
			if ask := o.app.OnAskCreate; ask != nil {
				ask(name)
				return
			}
		}
		if _, err := o.EnsureSource(name); err != nil {
			o.app.warn(fmt.Sprintf("Não foi possível criar a fonte de \"%s\" no OBS: %v", name, err))
		}
	}()
}

// EnsureAll faz o Ensure de todos os aparelhos conectados.
func (o *OBSManager) EnsureAll() {
	for _, s := range o.app.hub.Snapshot() {
		o.Ensure(s.Name)
	}
}

// EnsureSource cria a Fonte de mídia no OBS e devolve o nome dela. Se já
// existir uma fonte lendo o aparelho (com o nome padrão ou criada à mão com
// outro nome), só corrige as configurações, sem duplicar.
func (o *OBSManager) EnsureSource(name string) (string, error) {
	cfg := o.app.Config()
	src, _, err := o.CreateSource(name, cfg.Scene, cfg.MuteAudio)
	return src, err
}

// CreateSource é o EnsureSource com cena e áudio escolhidos: scene vazio =
// cena que está no ar; mute deixa o áudio da fonte nova mudo (uma fonte que
// já existia não é alterada nisso). created diz se a fonte foi criada agora.
func (o *OBSManager) CreateSource(name, scene string, mute bool) (src string, created bool, err error) {
	o.ensure.Lock()
	defer o.ensure.Unlock()
	defer o.kick()
	c := o.get()
	if c == nil {
		return "", false, errors.New("o OBS não está conectado")
	}
	in := InputName(name)
	settings := o.inputSettings(name)

	existing, err := o.inputsFor(c, name)
	if err != nil {
		return "", false, err
	}
	if err := c.Request("GetInputSettings", map[string]any{"inputName": in}, nil); err == nil {
		existing = append([]string{in}, existing...)
	} else if !obsws.IsNotFound(err) {
		return "", false, err
	}
	if len(existing) > 0 {
		seen := map[string]bool{}
		for _, e := range existing {
			if seen[e] {
				continue
			}
			seen[e] = true
			if err := c.Request("SetInputSettings", map[string]any{"inputName": e, "inputSettings": settings, "overlay": true}, nil); err != nil {
				return "", false, err
			}
			o.app.Logf("OBS: a fonte %q já lê %q; configurações conferidas, nada duplicado", e, name)
		}
		return existing[0], false, nil
	}

	if scene == "" {
		var r struct {
			SceneName               string `json:"sceneName"`
			CurrentProgramSceneName string `json:"currentProgramSceneName"`
		}
		if err := c.Request("GetCurrentProgramScene", nil, &r); err != nil {
			return "", false, err
		}
		scene = r.SceneName
		if scene == "" {
			scene = r.CurrentProgramSceneName
		}
	}
	err = c.Request("CreateInput", map[string]any{
		"sceneName":        scene,
		"inputName":        in,
		"inputKind":        "ffmpeg_source",
		"inputSettings":    settings,
		"sceneItemEnabled": true,
	}, nil)
	if err != nil {
		return "", false, err
	}
	if mute {
		if err := c.Request("SetInputMute", map[string]any{"inputName": in, "inputMuted": true}, nil); err != nil {
			o.app.Logf("OBS: fonte %q criada, mas não foi possível deixar o áudio mudo: %v", in, err)
			return in, true, nil
		}
	}
	o.app.Logf("OBS: fonte %q criada na cena %q%s", in, scene, map[bool]string{true: " com áudio mudo", false: ""}[mute])
	return in, true, nil
}

func (o *OBSManager) refreshScenes(c *obsws.Client) {
	var r struct {
		Scenes []struct {
			SceneName string `json:"sceneName"`
		} `json:"scenes"`
	}
	if err := c.Request("GetSceneList", nil, &r); err != nil {
		return
	}
	out := make([]string, len(r.Scenes))
	// O OBS devolve da última para a primeira.
	for i, s := range r.Scenes {
		out[len(r.Scenes)-1-i] = s.SceneName
	}
	o.mu.Lock()
	if o.client == c {
		o.scenes = out
	}
	o.mu.Unlock()
}

// Scenes devolve os nomes das cenas do OBS (vazio se não conectado). A lista
// é atualizada sozinha quando uma cena é criada, apagada ou renomeada.
func (o *OBSManager) Scenes() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.scenes...)
}

// SetScenesForTest troca a lista de cenas sem OBS (só para testes).
func (o *OBSManager) SetScenesForTest(scenes []string) {
	o.mu.Lock()
	o.scenes = append([]string(nil), scenes...)
	o.mu.Unlock()
}

// streamOf devolve o nome do aparelho lido por um endereço rtmp://.../live/<nome>.
func streamOf(input string) string {
	u, err := url.Parse(strings.TrimSpace(input))
	if err != nil || !strings.HasPrefix(strings.ToLower(u.Scheme), "rtmp") {
		return ""
	}
	p := strings.TrimRight(u.Path, "/")
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return ""
	}
	return p[i+1:]
}

// matchesStream diz se o endereço de uma Fonte de mídia aponta para o aparelho.
func matchesStream(input, name string) bool {
	return name != "" && streamOf(input) == name
}

// inputsFor devolve as Fontes de mídia do OBS que leem o aparelho.
func (o *OBSManager) inputsFor(c *obsws.Client, name string) ([]string, error) {
	var list struct {
		Inputs []struct {
			InputName string `json:"inputName"`
		} `json:"inputs"`
	}
	if err := c.Request("GetInputList", map[string]any{"inputKind": "ffmpeg_source"}, &list); err != nil {
		return nil, err
	}
	var out []string
	for _, in := range list.Inputs {
		var st struct {
			InputSettings struct {
				Input       string `json:"input"`
				IsLocalFile *bool  `json:"is_local_file"`
			} `json:"inputSettings"`
		}
		if err := c.Request("GetInputSettings", map[string]any{"inputName": in.InputName}, &st); err != nil {
			continue
		}
		if st.InputSettings.IsLocalFile != nil && *st.InputSettings.IsLocalFile {
			continue
		}
		if matchesStream(st.InputSettings.Input, name) {
			out = append(out, in.InputName)
		}
	}
	return out, nil
}

// RestartFor reinicia no OBS todas as Fontes de mídia que leem o aparelho,
// para esvaziar o buffer interno delas. Devolve quantas foram reiniciadas.
func (o *OBSManager) RestartFor(name string) (int, error) {
	c := o.get()
	if c == nil {
		return 0, errors.New("o OBS não está conectado")
	}
	inputs, err := o.inputsFor(c, name)
	if err != nil {
		return 0, err
	}
	n := 0
	var firstErr error
	for _, in := range inputs {
		err := c.Request("TriggerMediaInputAction", map[string]any{
			"inputName":   in,
			"mediaAction": "OBS_WEBSOCKET_MEDIA_INPUT_ACTION_RESTART",
		}, nil)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		n++
	}
	return n, firstErr
}
