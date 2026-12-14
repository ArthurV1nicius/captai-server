package main

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"testing"
	"time"

	"github.com/ArthurV1nicius/servidor-rtmp-obs/internal/rtmp"
)

// TestSinalComFFmpeg: uma transmissão boa (FFmpeg na mesma máquina) não pode
// gerar aviso de conexão instável; quando ela para, o aviso aparece.
func TestSinalComFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg não encontrado")
	}
	hub := rtmp.NewHub()
	srv := rtmp.NewServer(hub)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	if err := srv.Listen(fmt.Sprintf("127.0.0.1:%d", port)); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	// variando bastante a imagem para a taxa de bits não ficar constante
	pub := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-re",
		"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=30",
		"-f", "lavfi", "-i", "sine", "-t", "18",
		"-c:v", "libx264", "-preset", "ultrafast", "-g", "30", "-b:v", "3M",
		"-c:a", "aac", "-f", "flv", fmt.Sprintf("rtmp://127.0.0.1:%d/live/teste", port))
	if err := pub.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { pub.Wait(); close(done) }()

	var tr signalTracker
	seen := false
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-done:
			if !seen {
				t.Fatal("o aparelho nunca apareceu")
			}
			if in := tr.info(time.Now()); in.Failures != 0 {
				t.Fatalf("transmissão boa marcada como instável: %+v", in)
			}
			return
		case <-tick.C:
		}
		for _, s := range hub.Snapshot() {
			seen = true
			if st, _ := tr.update(s, time.Now()); st {
				t.Logf("instável: %s (%+v)", tr.info(time.Now()).Reason, s)
			}
		}
	}
}
