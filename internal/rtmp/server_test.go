package rtmp

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os/exec"
	"regexp"
	"strconv"
	"testing"
	"time"
)

func TestAMFRoundTrip(t *testing.T) {
	in := amfEncode("connect", 1.0, Obj{{"app", "live"}, {"n", 2.5}, {"b", true}}, nil, []any{"x", 3.0})
	vals, err := amfDecodeAll(in)
	if err != nil {
		t.Fatal(err)
	}
	if asString(vals[0]) != "connect" || vals[1].(float64) != 1 {
		t.Fatalf("valores errados: %#v", vals)
	}
	m := asMap(vals[2])
	if m["app"] != "live" || m["n"] != 2.5 || m["b"] != true {
		t.Fatalf("objeto errado: %#v", m)
	}
	if vals[3] != nil || len(vals[4].([]any)) != 2 {
		t.Fatalf("null/array errado: %#v", vals)
	}
}

func TestChunkRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	w := newChunkWriter(&buf)
	w.chunkSize = 100
	payload := bytes.Repeat([]byte("abcdefghij"), 50)
	msgs := []*Message{
		{Type: msgVideo, StreamID: 1, Timestamp: 1000, Payload: payload},
		{Type: msgAudio, StreamID: 1, Timestamp: 0x1000000, Payload: payload[:7]}, // timestamp estendido
		{Type: msgVideo, StreamID: 1, Timestamp: 0x1000021, Payload: payload},
	}
	for i, m := range msgs {
		csid := uint32(csidVideo)
		if m.Type == msgAudio {
			csid = csidAudio
		}
		if err := w.writeMessage(csid, m); err != nil {
			t.Fatal(i, err)
		}
	}
	_ = w.flush()
	r := newChunkReader(&buf)
	r.chunkSize = 100
	for i, want := range msgs {
		got, err := r.readMessage()
		if err != nil {
			t.Fatal(i, err)
		}
		if got.Type != want.Type || got.Timestamp != want.Timestamp || !bytes.Equal(got.Payload, want.Payload) {
			t.Fatalf("msg %d: tipo %d ts %d len %d", i, got.Type, got.Timestamp, len(got.Payload))
		}
	}
}

func TestStreamName(t *testing.T) {
	cases := [][3]string{
		{"live", "drone", "drone"},
		{"live", "drone?token=1", "drone"},
		{"live/drone", "", "drone"},
		{"live", "/celular/", "celular"},
	}
	for _, c := range cases {
		if got := streamName(c[0], c[1]); got != c[2] {
			t.Errorf("streamName(%q,%q)=%q, esperado %q", c[0], c[1], got, c[2])
		}
	}
}

func TestAVCResolution(t *testing.T) {
	// SPS 1920x1080 High (gerado pelo x264)
	sps := []byte{0x67, 0x64, 0x00, 0x28, 0xac, 0xd9, 0x40, 0x78, 0x02, 0x27, 0xe5, 0xc0, 0x44, 0x00, 0x00, 0x03, 0x00, 0x04, 0x00, 0x00, 0x03, 0x00, 0xf0, 0x3c, 0x60, 0xc6, 0x58}
	rec := []byte{1, 0x64, 0, 0x28, 0xff, 0xe1, 0, byte(len(sps))}
	rec = append(rec, sps...)
	w, h, ok := avcResolution(rec)
	if !ok || w != 1920 || h != 1080 {
		t.Fatalf("resolução %dx%d ok=%v", w, h, ok)
	}
}

// ---------------- teste com ffmpeg de verdade ----------------

func startTestServer(t *testing.T) (*Server, int) {
	t.Helper()
	hub := NewHub()
	srv := NewServer(hub)
	srv.Logf = t.Logf
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	if err := srv.Listen(fmt.Sprintf("127.0.0.1:%d", port)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Close)
	return srv, port
}

func publisher(ctx context.Context, port int, name string, seconds int) *exec.Cmd {
	return exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-re",
		"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30",
		"-f", "lavfi", "-i", "sine",
		"-t", strconv.Itoa(seconds),
		"-c:v", "libx264", "-preset", "ultrafast", "-tune", "zerolatency", "-g", "30",
		"-c:a", "aac", "-f", "flv", fmt.Sprintf("rtmp://127.0.0.1:%d/live/%s", port, name))
}

func TestWithFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg não encontrado")
	}
	srv, port := startTestServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// leitor conectando ANTES do aparelho: deve esperar e começar sozinho
	var rdOut bytes.Buffer
	reader := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-fflags", "nobuffer",
		"-i", fmt.Sprintf("rtmp://127.0.0.1:%d/live/drone", port), "-frames:v", "90", "-f", "null", "-")
	reader.Stderr = &rdOut
	if err := reader.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)

	pub := publisher(ctx, port, "drone", 8)
	var pubErr bytes.Buffer
	pub.Stderr = &pubErr
	if err := pub.Start(); err != nil {
		t.Fatal(err)
	}

	// nome repetido deve ser recusado
	time.Sleep(2 * time.Second)
	dup := publisher(ctx, port, "drone", 3)
	dupOut, _ := dup.CombinedOutput()
	if dup.ProcessState.Success() {
		t.Errorf("publicação com nome repetido deveria falhar; saída: %s", dupOut)
	}

	snap := srv.Hub().Snapshot()
	if len(snap) != 1 || snap[0].Name != "drone" {
		t.Fatalf("snapshot inesperado: %+v", snap)
	}
	s := snap[0]
	t.Logf("snapshot: %+v", s)
	if s.VideoCodec != "H.264" || s.AudioCodec != "AAC" || s.Width != 1280 || s.Height != 720 {
		t.Errorf("informações erradas: %+v", s)
	}
	if s.Delay() > 500*time.Millisecond {
		t.Errorf("atraso alto demais num teste local: %v", s.Delay())
	}

	if err := reader.Wait(); err != nil {
		t.Fatalf("leitor falhou: %v\n%s", err, rdOut.String())
	}
	m := regexp.MustCompile(`frame=\s*(\d+)`).FindAllStringSubmatch(rdOut.String(), -1)
	if len(m) == 0 {
		t.Fatalf("leitor não recebeu quadros:\n%s", rdOut.String())
	}
	frames, _ := strconv.Atoi(m[len(m)-1][1])
	if frames < 90 {
		t.Errorf("leitor recebeu só %d quadros:\n%s", frames, rdOut.String())
	}
	if !regexp.MustCompile(`Video: h264.*1280x720`).MatchString(rdOut.String()) ||
		!regexp.MustCompile(`Audio: aac`).MatchString(rdOut.String()) {
		t.Errorf("leitor não identificou áudio e vídeo:\n%s", rdOut.String())
	}

	if err := pub.Wait(); err != nil {
		t.Fatalf("publicador falhou: %v\n%s", err, pubErr.String())
	}
	time.Sleep(300 * time.Millisecond)
	if n := len(srv.Hub().Snapshot()); n != 0 {
		t.Errorf("aparelho deveria ter saído da lista, há %d", n)
	}
}

// Um leitor que para de ler acumula fila (atraso de saída) sem travar o
// publicador; GoLive esvazia a fila.
func TestSlowReaderAndGoLive(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg não encontrado")
	}
	srv, port := startTestServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pub := publisher(ctx, port, "cam", 12)
	if err := pub.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pub.Wait() }()
	time.Sleep(1500 * time.Millisecond)

	// leitor "travado": conecta e manda play, mas não lê nada
	stalled := &Reader{notify: make(chan struct{}, 1), done: make(chan struct{}), waitKey: true}
	st := srv.Hub().subscribe("cam", stalled)
	defer srv.Hub().unsubscribe(st, stalled)

	time.Sleep(4 * time.Second)
	s := srv.Hub().Snapshot()[0]
	t.Logf("antes: in=%v out=%v", s.InDelay, s.OutDelay)
	if s.OutDelay < 2500*time.Millisecond {
		t.Errorf("atraso de saída deveria ter crescido: %v", s.OutDelay)
	}
	if s.InDelay > 300*time.Millisecond {
		t.Errorf("atraso de entrada deveria continuar baixo: %v", s.InDelay)
	}
	srv.Hub().GoLive("cam")
	time.Sleep(100 * time.Millisecond)
	s = srv.Hub().Snapshot()[0]
	t.Logf("depois: in=%v out=%v", s.InDelay, s.OutDelay)
	if s.OutDelay > 300*time.Millisecond {
		t.Errorf("GoLive deveria ter esvaziado a fila: %v", s.OutDelay)
	}
	// a fila recomeça com metadados + headers + quadro-chave
	stalled.mu.Lock()
	var first []*Packet
	for i := stalled.head; i < len(stalled.q) && len(first) < 4; i++ {
		first = append(first, stalled.q[i].p)
	}
	stalled.mu.Unlock()
	if len(first) >= 4 && !(first[0].Type == msgDataAMF0 && first[1].Header && first[2].Header && first[3].Key) {
		t.Errorf("fila não recomeçou com headers + quadro-chave: %+v", first)
	}
}

func TestStreamPassword(t *testing.T) {
	cases := []struct{ app, tc, name, want string }{
		{"live", "rtmp://1.2.3.4/live", "drone?senha=abc", "abc"},
		{"live?senha=xyz", "rtmp://1.2.3.4/live?senha=xyz", "drone", "xyz"},
		{"live", "rtmp://1.2.3.4/live", "drone?key=k1&x=2", "k1"},
		{"live", "rtmp://1.2.3.4/live", "drone", ""},
	}
	for _, c := range cases {
		if got := streamPassword(c.app, c.tc, c.name); got != c.want {
			t.Errorf("streamPassword(%q,%q,%q) = %q, queria %q", c.app, c.tc, c.name, got, c.want)
		}
	}
	if got := streamName("live", "drone?senha=abc"); got != "drone" {
		t.Errorf("streamName com senha = %q", got)
	}
}

func TestPasswordWithFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg não encontrado")
	}
	srv, port := startTestServer(t)
	srv.SetPassword("abc123")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if out, err := publisher(ctx, port, "drone", 2).CombinedOutput(); err == nil {
		t.Errorf("sem senha deveria ser recusado; saída: %s", out)
	}
	if out, err := publisher(ctx, port, "drone?senha=errada", 2).CombinedOutput(); err == nil {
		t.Errorf("senha errada deveria ser recusada; saída: %s", out)
	}
	pub := publisher(ctx, port, "drone?senha=abc123", 3)
	if err := pub.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	if snap := srv.Hub().Snapshot(); len(snap) != 1 || snap[0].Name != "drone" {
		t.Errorf("com a senha certa deveria conectar como \"drone\": %+v", snap)
	}
	pub.Wait()
}
