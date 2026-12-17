package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"sync/atomic"
	"testing"
	"time"

	"github.com/ArthurV1nicius/captai-server/internal/config"
)

// Programa aberto (na bandeja) quando a release sai: reabrir a janela
// (CheckUpdatesSoon) tem que achar a versão nova sem esperar o intervalo.
func TestProcuraDeNovoAoReabrir(t *testing.T) {
	var tag atomic.Value
	tag.Store("v1.0.0")
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprintf(w, `{"tag_name":%q,"html_url":"https://x","assets":[{"name":"SHA256SUMS.txt","browser_download_url":"https://x/s"}]}`, tag.Load())
	}))
	defer srv.Close()

	oldAPI, oldV := releasesAPI, Version
	oldFirst, oldInt, oldMin := firstCheck, checkInterval, minRecheck
	releasesAPI, Version = srv.URL, "1.0.0"
	firstCheck, checkInterval, minRecheck = 10*time.Millisecond, time.Hour, 50*time.Millisecond
	defer func() {
		releasesAPI, Version = oldAPI, oldV
		firstCheck, checkInterval, minRecheck = oldFirst, oldInt, oldMin
	}()

	a := &App{cfg: config.Default(), stop: make(chan struct{}), checkNow: make(chan struct{}, 1)}
	found := make(chan string, 4)
	go a.CheckUpdates(func(r ReleaseInfo) { found <- r.Version })
	defer close(a.stop)

	waitCalls := func(n int32) {
		for i := 0; i < 200 && calls.Load() < n; i++ {
			time.Sleep(5 * time.Millisecond)
		}
		if calls.Load() < n {
			t.Fatalf("procuras = %d, esperava %d", calls.Load(), n)
		}
	}
	waitCalls(1) // procura ao abrir: nada novo
	tag.Store("v1.1.0")

	a.CheckUpdatesSoon() // logo depois: ignorado (menos de minRecheck)
	time.Sleep(20 * time.Millisecond)
	if calls.Load() != 1 {
		t.Fatalf("procurou de novo cedo demais (%d)", calls.Load())
	}

	time.Sleep(60 * time.Millisecond)
	a.CheckUpdatesSoon()
	select {
	case v := <-found:
		if v != "1.1.0" {
			t.Errorf("versão = %q", v)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("reabrir a janela não achou a versão nova")
	}
}
