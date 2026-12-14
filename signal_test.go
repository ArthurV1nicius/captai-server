package main

import (
	"strings"
	"testing"
	"time"

	"github.com/ArthurV1nicius/servidor-rtmp-obs/internal/rtmp"
)

// run alimenta o tracker com 250 ms por passo.
func run(t *signalTracker, now *time.Time, steps int, s rtmp.StreamInfo) (started, ended int) {
	for i := 0; i < steps; i++ {
		*now = now.Add(250 * time.Millisecond)
		a, b := t.update(s, *now)
		if a {
			started++
		}
		if b {
			ended++
		}
	}
	return
}

func TestSinalBom(t *testing.T) {
	var tr signalTracker
	now := time.Unix(1000, 0)
	good := rtmp.StreamInfo{BitrateKbps: 3000, InDelay: 100 * time.Millisecond}
	if st, _ := run(&tr, &now, 200, good); st != 0 {
		t.Fatalf("sinal bom marcado como instável %d vez(es)", st)
	}
	in := tr.info(now)
	if in.Unstable || in.Recent || in.Failures != 0 || in.StableFor < 40*time.Second || in.text() != "" {
		t.Errorf("info = %+v", in)
	}
}

func TestSinalParou(t *testing.T) {
	var tr signalTracker
	now := time.Unix(1000, 0)
	run(&tr, &now, 40, rtmp.StreamInfo{BitrateKbps: 3000})
	st, _ := run(&tr, &now, 4, rtmp.StreamInfo{BitrateKbps: 3000, Idle: 1500 * time.Millisecond})
	if st != 1 {
		t.Fatalf("parada não detectada (started=%d)", st)
	}
	in := tr.info(now)
	if !in.Unstable || !strings.Contains(in.text(), "parou de chegar") || in.StableFor != 0 {
		t.Fatalf("info = %+v (%q)", in, in.text())
	}
	// volta ao normal: o aviso continua por 10 s e depois some
	_, en := run(&tr, &now, 4, rtmp.StreamInfo{BitrateKbps: 3000})
	if en != 1 {
		t.Fatal("fim da instabilidade não detectado")
	}
	if in := tr.info(now); in.Unstable || !in.Recent || !strings.HasPrefix(in.text(), "Conexão instável há") {
		t.Errorf("logo depois: %+v (%q)", in, in.text())
	}
	run(&tr, &now, 44, rtmp.StreamInfo{BitrateKbps: 3000})
	in = tr.info(now)
	if in.Recent || in.text() != "" || in.Failures != 1 || in.StableFor < 10*time.Second {
		t.Errorf("depois de 11 s: %+v", in)
	}
}

func TestAtrasoSubindo(t *testing.T) {
	var tr signalTracker
	now := time.Unix(1000, 0)
	run(&tr, &now, 48, rtmp.StreamInfo{BitrateKbps: 3000, InDelay: 200 * time.Millisecond})
	st, _ := run(&tr, &now, 2, rtmp.StreamInfo{BitrateKbps: 3000, InDelay: 900 * time.Millisecond})
	if st != 1 {
		t.Fatal("atraso subindo não detectado")
	}
	// atraso alto mas parado (o aparelho guarda um buffer fixo) não é instabilidade
	var tr2 signalTracker
	if st, _ := run(&tr2, &now, 100, rtmp.StreamInfo{BitrateKbps: 3000, InDelay: 2 * time.Second}); st != 0 {
		t.Error("atraso alto e constante não deveria contar")
	}
}

func TestTaxaCaiu(t *testing.T) {
	var tr signalTracker
	now := time.Unix(1000, 0)
	run(&tr, &now, 80, rtmp.StreamInfo{BitrateKbps: 4000}) // 20 s normal
	if st, _ := run(&tr, &now, 12, rtmp.StreamInfo{BitrateKbps: 500}); st != 0 {
		t.Fatal("queda curta (3 s) não deveria avisar")
	}
	st, _ := run(&tr, &now, 8, rtmp.StreamInfo{BitrateKbps: 500})
	if st != 1 || !strings.Contains(tr.info(now).Reason, "taxa de bits caiu") {
		t.Fatalf("queda longa não detectada: %+v", tr.info(now))
	}
	// taxa baixa normal (cena parada) não avisa
	var tr2 signalTracker
	if st, _ := run(&tr2, &now, 200, rtmp.StreamInfo{BitrateKbps: 300}); st != 0 {
		t.Error("taxa baixa constante não deveria avisar")
	}
}
