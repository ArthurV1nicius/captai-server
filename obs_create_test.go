package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/gorilla/websocket"

	"github.com/ArthurV1nicius/servidor-rtmp-obs/internal/config"
	"github.com/ArthurV1nicius/servidor-rtmp-obs/internal/obsws"
)

// fakeOBS imita o obs-websocket v5 só no que o programa usa.
type fakeOBS struct {
	mu       sync.Mutex
	inputs   map[string]*fakeInput
	order    []string // ordem de criação (o GetInputList devolve nela)
	scenes   []string // da primeira para a última, como aparecem no OBS
	program  string
	requests []string
	restarts []string
}

type fakeInput struct {
	kind     string
	scene    string
	settings map[string]any
	muted    bool
}

func newFakeOBS(t *testing.T) (*fakeOBS, *obsws.Client) {
	f := &fakeOBS{inputs: map[string]*fakeInput{}, scenes: []string{"Cena", "Cena 2"}, program: "Cena"}
	up := websocket.Upgrader{Subprotocols: []string{"obswebsocket.json"}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		ws.WriteJSON(map[string]any{"op": 0, "d": map[string]any{"rpcVersion": 1}})
		var m struct {
			Op int             `json:"op"`
			D  json.RawMessage `json:"d"`
		}
		if ws.ReadJSON(&m) != nil || m.Op != 1 {
			return
		}
		ws.WriteJSON(map[string]any{"op": 2, "d": map[string]any{"negotiatedRpcVersion": 1}})
		for {
			if ws.ReadJSON(&m) != nil {
				return
			}
			var req struct {
				RequestType string         `json:"requestType"`
				RequestID   string         `json:"requestId"`
				RequestData map[string]any `json:"requestData"`
			}
			json.Unmarshal(m.D, &req)
			data, code := f.handle(req.RequestType, req.RequestData)
			ws.WriteJSON(map[string]any{"op": 7, "d": map[string]any{
				"requestType":   req.RequestType,
				"requestId":     req.RequestID,
				"requestStatus": map[string]any{"result": code == 100, "code": code},
				"responseData":  data,
			}})
		}
	}))
	t.Cleanup(srv.Close)
	_, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	c, err := obsws.Dial(port, "", 0)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	t.Cleanup(c.Close)
	return f, c
}

func (f *fakeOBS) handle(typ string, d map[string]any) (any, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, typ)
	name, _ := d["inputName"].(string)
	switch typ {
	case "GetInputList":
		var list []map[string]any
		for _, n := range f.order {
			if in := f.inputs[n]; in != nil && (d["inputKind"] == nil || d["inputKind"] == in.kind) {
				list = append(list, map[string]any{"inputName": n})
			}
		}
		return map[string]any{"inputs": list}, 100
	case "GetInputSettings":
		in := f.inputs[name]
		if in == nil {
			return nil, obsws.CodeResourceNotFound
		}
		return map[string]any{"inputSettings": in.settings}, 100
	case "SetInputSettings":
		in := f.inputs[name]
		if in == nil {
			return nil, obsws.CodeResourceNotFound
		}
		for k, v := range d["inputSettings"].(map[string]any) {
			in.settings[k] = v
		}
		return nil, 100
	case "GetCurrentProgramScene":
		return map[string]any{"sceneName": f.program, "currentProgramSceneName": f.program}, 100
	case "GetSceneList":
		var list []map[string]any
		for i := len(f.scenes) - 1; i >= 0; i-- { // o OBS devolve da última para a primeira
			list = append(list, map[string]any{"sceneName": f.scenes[i]})
		}
		return map[string]any{"scenes": list}, 100
	case "CreateInput":
		if f.inputs[name] != nil {
			return nil, 601 // ResourceAlreadyExists
		}
		f.inputs[name] = &fakeInput{kind: d["inputKind"].(string), scene: d["sceneName"].(string),
			settings: d["inputSettings"].(map[string]any)}
		f.order = append(f.order, name)
		return nil, 100
	case "SetInputMute":
		in := f.inputs[name]
		if in == nil {
			return nil, obsws.CodeResourceNotFound
		}
		in.muted = d["inputMuted"].(bool)
		return nil, 100
	case "TriggerMediaInputAction":
		f.restarts = append(f.restarts, name)
		return nil, 100
	}
	return nil, 204 // InvalidRequestType
}

func (f *fakeOBS) count(typ string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.requests {
		if r == typ {
			n++
		}
	}
	return n
}

func newTestOBS(t *testing.T) (*fakeOBS, *OBSManager) {
	f, c := newFakeOBS(t)
	a := NewApp(config.Default())
	a.obs.client = c
	return f, a.obs
}

func TestCreateSourceNaCenaAtual(t *testing.T) {
	f, o := newTestOBS(t)
	src, created, err := o.CreateSource("drone", "", false)
	if err != nil || !created || src != "RTMP – drone" {
		t.Fatalf("CreateSource = %q, %v, %v", src, created, err)
	}
	in := f.inputs["RTMP – drone"]
	if in.scene != "Cena" || in.kind != "ffmpeg_source" || in.muted {
		t.Errorf("fonte criada errada: %+v", in)
	}
	if in.settings["input"] != "rtmp://127.0.0.1:1935/live/drone" || in.settings["is_local_file"] != false {
		t.Errorf("configurações erradas: %v", in.settings)
	}
}

func TestCreateSourceCenaEscolhidaEMudo(t *testing.T) {
	f, o := newTestOBS(t)
	if _, _, err := o.CreateSource("celular", "Cena 2", true); err != nil {
		t.Fatal(err)
	}
	in := f.inputs["RTMP – celular"]
	if in == nil || in.scene != "Cena 2" || !in.muted {
		t.Fatalf("fonte criada errada: %+v", in)
	}
	if f.count("GetCurrentProgramScene") != 0 {
		t.Error("não deveria perguntar a cena atual quando a cena foi escolhida")
	}
}

func TestCreateSourceNaoDuplica(t *testing.T) {
	f, o := newTestOBS(t)
	// fonte criada à mão, com outro nome, lendo o mesmo aparelho
	f.inputs["Minha câmera"] = &fakeInput{kind: "ffmpeg_source", scene: "Cena",
		settings: map[string]any{"is_local_file": false, "input": "rtmp://127.0.0.1:1935/live/drone", "buffering_mb": 2}}
	f.order = append(f.order, "Minha câmera")

	src, created, err := o.CreateSource("drone", "", true)
	if err != nil || created || src != "Minha câmera" {
		t.Fatalf("CreateSource = %q, %v, %v", src, created, err)
	}
	if f.count("CreateInput") != 0 || len(f.inputs) != 1 {
		t.Fatal("criou uma fonte duplicada")
	}
	if got := f.inputs["Minha câmera"].settings["buffering_mb"]; got != float64(0) {
		t.Errorf("configurações não foram corrigidas: buffering_mb=%v", got)
	}
	if f.inputs["Minha câmera"].muted {
		t.Error("o áudio de uma fonte que já existia não deve ser mudado")
	}
	// segunda vez também não duplica
	if _, created, _ := o.CreateSource("drone", "", false); created {
		t.Error("criou de novo")
	}
}

func TestCreateSourceRecriaDepoisDeApagar(t *testing.T) {
	f, o := newTestOBS(t)
	o.CreateSource("drone", "", false)
	f.mu.Lock()
	delete(f.inputs, "RTMP – drone")
	f.mu.Unlock()
	_, created, err := o.CreateSource("drone", "", false)
	if err != nil || !created {
		t.Fatalf("depois de apagar no OBS deveria criar de novo: %v, %v", created, err)
	}
}

func TestIgnoraArquivoLocalEOutroAparelho(t *testing.T) {
	f, o := newTestOBS(t)
	f.inputs["Vídeo"] = &fakeInput{kind: "ffmpeg_source", settings: map[string]any{"is_local_file": true, "input": "rtmp://127.0.0.1:1935/live/drone"}}
	f.inputs["Outro"] = &fakeInput{kind: "ffmpeg_source", settings: map[string]any{"is_local_file": false, "input": "rtmp://127.0.0.1:1935/live/drone2"}}
	f.order = append(f.order, "Vídeo", "Outro")
	_, created, err := o.CreateSource("drone", "", false)
	if err != nil || !created {
		t.Fatalf("deveria criar a fonte: %v, %v", created, err)
	}
}

func TestRestartFor(t *testing.T) {
	f, o := newTestOBS(t)
	o.CreateSource("drone", "", false)
	o.CreateSource("celular", "", false)
	n, err := o.RestartFor("drone")
	if err != nil || n != 1 || len(f.restarts) != 1 || f.restarts[0] != "RTMP – drone" {
		t.Fatalf("RestartFor = %d, %v, reiniciou %v", n, err, f.restarts)
	}
}

func TestRefreshSourcesEScenes(t *testing.T) {
	_, o := newTestOBS(t)
	o.CreateSource("drone", "", false)
	o.refreshSources(o.client)
	o.refreshScenes(o.client)
	if got, known := o.SourcesFor("drone"); !known || len(got) != 1 || got[0] != "RTMP – drone" {
		t.Errorf("SourcesFor = %v, %v", got, known)
	}
	if s := o.Scenes(); len(s) != 2 || s[0] != "Cena" || s[1] != "Cena 2" {
		t.Errorf("Scenes = %v (deveria estar na ordem do OBS)", s)
	}
}
