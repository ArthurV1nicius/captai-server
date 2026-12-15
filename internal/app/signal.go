package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ArthurV1nicius/captai-server/internal/rtmp"
)

// Critérios de "conexão instável" (Wi-Fi do aparelho ruim).
const (
	sigIdle      = time.Second            // nenhum pacote chegando por mais que isso
	sigRise      = 500 * time.Millisecond // atraso de entrada que subiu isso...
	sigRiseWin   = 2 * time.Second        // ...dentro desta janela
	sigRateFrac  = 0.25                   // taxa de bits abaixo de 25% da normal...
	sigRateHold  = 4 * time.Second        // ...por este tempo
	sigRateMin   = 500                    // só vale se a taxa normal passar de 500 kb/s
	sigRateWin   = 30 * time.Second       // janela da taxa "normal" (mediana)
	sigWarmup    = 10 * time.Second       // atraso e taxa só são avaliados depois disso
	sigShowAfter = 10 * time.Second       // o aviso fica no card mais este tempo
	sigHistory   = 5 * time.Minute        // janela da contagem de falhas
)

// SignalInfo resume a qualidade da conexão de um aparelho para a janela.
type SignalInfo struct {
	Unstable  bool          // instável agora
	Recent    bool          // instável agora ou há menos de sigShowAfter
	Reason    string        // o que está (ou estava) errado
	Ago       time.Duration // há quanto tempo a última instabilidade acabou
	Failures  int           // instabilidades nos últimos 5 minutos
	StableFor time.Duration // há quanto tempo está estável (0 se instável)
}

type sigSample struct {
	t time.Time
	v float64
}

// signalTracker acompanha um aparelho; update é chamado a cada 250 ms.
type signalTracker struct {
	first       time.Time
	unstable    bool
	reason      string
	lastBad     time.Time
	stableSince time.Time
	episodes    []time.Time
	delays      []sigSample // atraso de entrada (s) nos últimos sigRiseWin
	rates       []sigSample // taxa de bits (kb/s) nos últimos sigRateWin
	lowSince    time.Time
}

// update avalia o aparelho; started/ended dizem se um período de
// instabilidade começou ou terminou agora.
func (t *signalTracker) update(s rtmp.StreamInfo, now time.Time) (started, ended bool) {
	if t.first.IsZero() {
		t.first, t.stableSince = now, now
	}
	reason := t.check(s, now)
	switch {
	case reason != "" && !t.unstable:
		t.unstable, started = true, true
		t.episodes = append(t.episodes, now)
		t.stableSince = time.Time{}
	case reason == "" && t.unstable:
		t.unstable, ended = false, true
		t.stableSince = now
	}
	if reason != "" {
		t.reason, t.lastBad = reason, now
	}
	cut := 0
	for cut < len(t.episodes) && now.Sub(t.episodes[cut]) > sigHistory {
		cut++
	}
	t.episodes = t.episodes[cut:]
	return
}

func (t *signalTracker) check(s rtmp.StreamInfo, now time.Time) string {
	// 1. o vídeo parou de chegar
	if s.Idle >= sigIdle {
		t.delays = t.delays[:0] // a medição de atraso volta do zero depois
		return "o vídeo parou de chegar há " + FormatSeconds(s.Idle)
	}

	// 2. o atraso de entrada está subindo
	t.delays = keepSince(append(t.delays, sigSample{now, s.InDelay.Seconds()}), now.Add(-sigRiseWin))
	low := t.delays[0].v
	for _, d := range t.delays {
		if d.v < low {
			low = d.v
		}
	}
	// (nos primeiros segundos a medição ainda está se ajustando à rajada
	// inicial que o aparelho manda ao conectar)
	if rise := s.InDelay.Seconds() - low; rise >= sigRise.Seconds() && now.Sub(t.first) >= sigWarmup {
		return "o atraso de entrada subiu " + FormatSeconds(time.Duration(rise*float64(time.Second))) + " em poucos segundos"
	}

	// 3. a taxa de bits caiu muito
	if s.BitrateKbps > 0 {
		t.rates = keepSince(append(t.rates, sigSample{now, s.BitrateKbps}), now.Add(-sigRateWin))
	}
	if now.Sub(t.first) >= sigWarmup && len(t.rates) > 0 {
		normal := median(t.rates)
		if normal >= sigRateMin && s.BitrateKbps < normal*sigRateFrac {
			if t.lowSince.IsZero() {
				t.lowSince = now
			}
			if now.Sub(t.lowSince) >= sigRateHold {
				return fmt.Sprintf("a taxa de bits caiu para %s (o normal é %s)", formatRate(s.BitrateKbps), formatRate(normal))
			}
			return ""
		}
	}
	t.lowSince = time.Time{}
	return ""
}

func (t *signalTracker) info(now time.Time) SignalInfo {
	in := SignalInfo{Unstable: t.unstable, Reason: t.reason, Failures: len(t.episodes)}
	if !t.lastBad.IsZero() {
		in.Ago = now.Sub(t.lastBad)
		in.Recent = t.unstable || in.Ago < sigShowAfter
	}
	if !t.unstable && !t.stableSince.IsZero() {
		in.StableFor = now.Sub(t.stableSince)
	}
	return in
}

// text é a linha de aviso do card ("" quando o sinal está bom).
func (in SignalInfo) Text() string {
	switch {
	case in.Unstable:
		return "Conexão instável: " + in.Reason + "."
	case in.Recent:
		return fmt.Sprintf("Conexão instável há %s: %s.", FormatSeconds(in.Ago), in.Reason)
	}
	return ""
}

func keepSince(s []sigSample, from time.Time) []sigSample {
	cut := 0
	for cut < len(s) && s[cut].t.Before(from) {
		cut++
	}
	return append(s[:0], s[cut:]...)
}

func median(s []sigSample) float64 {
	v := make([]float64, len(s))
	for i, x := range s {
		v[i] = x.v
	}
	sort.Float64s(v)
	return v[len(v)/2]
}

func formatRate(kbps float64) string {
	if kbps >= 1000 {
		return strings.Replace(fmt.Sprintf("%.1f Mb/s", kbps/1000), ".", ",", 1)
	}
	return fmt.Sprintf("%.0f kb/s", kbps)
}

// FormatSeconds mostra uma duração em segundos com vírgula: "1,5 s".
func FormatSeconds(d time.Duration) string {
	return strings.Replace(fmt.Sprintf("%.1f s", d.Seconds()), ".", ",", 1)
}
