package rtmp

import (
	"errors"
	"sort"
	"sync"
	"time"
)

// Limite de memória por leitor. Se um leitor ficar tão para trás, a conexão
// dele é fechada (o OBS reconecta sozinho em 1 s).
const maxReaderQueueBytes = 256 << 20

// EventKind identifica um evento do servidor.
type EventKind int

const (
	EventPublish     EventKind = iota // aparelho começou a enviar
	EventUnpublish                    // aparelho parou ou caiu
	EventRejected                     // nome repetido
	EventReaderJoin                   // leitor (OBS) entrou
	EventReaderLeave                  // leitor saiu
	EventError                        // erro geral (ex.: porta ocupada)
)

// Event é enviado ao OnEvent do Hub.
type Event struct {
	Kind EventKind
	Name string
	Addr string
	Msg  string
}

// StreamInfo é um retrato de um aparelho conectado, para a interface.
type StreamInfo struct {
	Name        string
	Addr        string
	Since       time.Time
	VideoCodec  string
	AudioCodec  string
	Encoder     string
	Width       int
	Height      int
	FPS         float64
	InDelay     time.Duration // atraso acumulado na entrada
	OutDelay    time.Duration // maior fila entre os leitores
	Readers     int
	BitrateKbps float64
	Idle        time.Duration // tempo desde o último pacote recebido do aparelho
}

// Delay é o maior dos dois atrasos.
func (s StreamInfo) Delay() time.Duration {
	if s.OutDelay > s.InDelay {
		return s.OutDelay
	}
	return s.InDelay
}

// ErrNameInUse é devolvido quando outro aparelho já publica com o mesmo nome.
var ErrNameInUse = errors.New("nome já em uso")

// ---------------- medição do atraso de entrada ----------------

type delaySample struct {
	t time.Time
	v float64
}

type delayMeter struct {
	have    bool
	t0      time.Time
	ts0     uint32
	base    float64
	lastTs  uint32
	samples []delaySample
}

func (d *delayMeter) reset() { *d = delayMeter{samples: d.samples[:0]} }

func (d *delayMeter) add(now time.Time, ts uint32) {
	if !d.have {
		d.have = true
		d.t0 = now
		d.ts0 = ts
		d.base = 0
	}
	d.lastTs = ts
	raw := float64(now.Sub(d.t0).Microseconds())/1000 - float64(int32(ts-d.ts0))
	if raw < d.base {
		d.base = raw
	}
	d.samples = append(d.samples, delaySample{now, raw - d.base})
	cut := 0
	for cut < len(d.samples) && now.Sub(d.samples[cut].t) > time.Second {
		cut++
	}
	if cut > 0 {
		d.samples = append(d.samples[:0], d.samples[cut:]...)
	}
}

func (d *delayMeter) value(now time.Time) time.Duration {
	if !d.have {
		return 0
	}
	var avg float64
	n := 0
	for _, s := range d.samples {
		if now.Sub(s.t) <= time.Second {
			avg += s.v
			n++
		}
	}
	if n > 0 {
		avg /= float64(n)
	}
	// Se os pacotes pararam de chegar, o atraso cresce com o tempo.
	cur := float64(now.Sub(d.t0).Microseconds())/1000 - float64(int32(d.lastTs-d.ts0)) - d.base
	if cur > avg+150 {
		avg = cur
	}
	if avg < 0 {
		avg = 0
	}
	return time.Duration(avg * float64(time.Millisecond))
}

// ---------------- leitor ----------------

type queued struct {
	p    *Packet
	ts   uint32 // timestamp de saída
	orig uint32 // timestamp original (para medir a fila)
}

// Reader é um leitor (normalmente o OBS) com sua própria fila de envio.
type Reader struct {
	mu       sync.Mutex
	q        []queued
	head     int
	qBytes   int
	notify   chan struct{}
	done     chan struct{}
	closed   bool
	waitKey  bool
	offset   int64 // timestamp de saída = original - offset
	lastOut  uint32
	haveOut  bool
	overflow bool
}

func newReader() *Reader {
	return &Reader{notify: make(chan struct{}, 1), done: make(chan struct{}), waitKey: true}
}

func (r *Reader) signal() {
	select {
	case r.notify <- struct{}{}:
	default:
	}
}

func (r *Reader) enqueueLocked(p *Packet, ts, orig uint32) {
	r.q = append(r.q, queued{p, ts, orig})
	r.qBytes += len(p.Payload)
	r.lastOut = ts
	r.haveOut = true
}

func (r *Reader) outTs(orig uint32) uint32 { return uint32(int64(orig) - r.offset) }

// push é chamado pelo publicador com s.mu travado. Nunca bloqueia.
func (r *Reader) push(p *Packet, s *Stream) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	if r.waitKey {
		start := false
		switch {
		case p.Type == msgVideo && p.Key:
			start = true
		case p.Type == msgAudio && !p.Header && !s.hasVideo:
			start = true
		}
		if !start {
			r.mu.Unlock()
			return
		}
		r.waitKey = false
		if r.haveOut {
			// Continuar a linha do tempo sem buraco depois de "Ir para o ao vivo".
			r.offset = int64(p.Timestamp) - int64(r.lastOut) - 33
		}
		ts := r.outTs(p.Timestamp)
		for _, h := range []*Packet{s.meta, s.vseq, s.aseq} {
			if h != nil {
				r.enqueueLocked(h, ts, p.Timestamp)
			}
		}
	}
	r.enqueueLocked(p, r.outTs(p.Timestamp), p.Timestamp)
	if r.qBytes > maxReaderQueueBytes {
		r.overflow = true
		r.closeLocked()
	}
	r.mu.Unlock()
	r.signal()
}

// pop devolve o próximo pacote da fila (ou nil) e se a fila ficou vazia.
func (r *Reader) pop() (queued, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.head >= len(r.q) {
		return queued{}, false
	}
	it := r.q[r.head]
	r.q[r.head] = queued{}
	r.head++
	r.qBytes -= len(it.p.Payload)
	if r.head == len(r.q) {
		r.q = r.q[:0]
		r.head = 0
	} else if r.head > 1024 && r.head*2 > len(r.q) {
		n := copy(r.q, r.q[r.head:])
		r.q = r.q[:n]
		r.head = 0
	}
	return it, true
}

// goLive descarta a fila e espera o próximo quadro-chave.
func (r *Reader) goLive() {
	r.mu.Lock()
	for i := r.head; i < len(r.q); i++ {
		r.q[i] = queued{}
	}
	r.q = r.q[:0]
	r.head = 0
	r.qBytes = 0
	r.waitKey = true
	r.mu.Unlock()
}

func (r *Reader) closeLocked() {
	if !r.closed {
		r.closed = true
		close(r.done)
	}
}

// Close encerra o leitor; a conexão dele será fechada.
func (r *Reader) Close() {
	r.mu.Lock()
	r.closeLocked()
	r.mu.Unlock()
}

func (r *Reader) oldestTs() (uint32, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.head >= len(r.q) {
		return 0, false
	}
	return r.q[r.head].orig, true
}

// ---------------- stream ----------------

// Stream reúne o publicador (aparelho) e os leitores de um nome.
type Stream struct {
	name string
	hub  *Hub

	mu         sync.Mutex
	publishing bool
	pubID      uint64
	readers    map[*Reader]struct{}
	meta       *Packet
	vseq       *Packet
	aseq       *Packet
	hasVideo   bool
	info       StreamInfo
	delay      delayMeter
	lastTs     uint32
	bytesIn    uint64
	lastRecv   time.Time
	rateBytes  uint64
	rateTime   time.Time
	rateKbps   float64
}

func (s *Stream) onPacket(p *Packet) {
	now := time.Now()
	s.mu.Lock()
	s.bytesIn += uint64(len(p.Payload))
	s.lastRecv = now
	switch p.Type {
	case msgVideo:
		vi := parseVideo(p.Payload)
		s.hasVideo = true
		if vi.codec != "" {
			s.info.VideoCodec = vi.codec
		}
		if vi.isHeader {
			p.Header = true
			s.vseq = p
			if vi.codec == "H.264" && len(p.Payload) > 5 {
				if w, h, ok := avcResolution(p.Payload[5:]); ok {
					s.info.Width, s.info.Height = w, h
				}
			}
		}
		p.Key = vi.isKey
		if vi.isFrame {
			s.lastTs = p.Timestamp
			s.delay.add(now, p.Timestamp)
		}
	case msgAudio:
		ai := parseAudio(p.Payload)
		if ai.codec != "" {
			s.info.AudioCodec = ai.codec
		}
		if ai.isHeader {
			p.Header = true
			s.aseq = p
		} else if !s.hasVideo {
			s.lastTs = p.Timestamp
			s.delay.add(now, p.Timestamp)
		}
	case msgDataAMF0:
		vals, _ := amfDecodeAll(p.Payload)
		if len(vals) > 0 && asString(vals[0]) == "@setDataFrame" {
			vals = vals[1:]
			p = &Packet{Type: msgDataAMF0, Timestamp: p.Timestamp, Payload: amfEncode(vals...)}
		}
		if len(vals) >= 2 && asString(vals[0]) == "onMetaData" {
			p.Header = true
			s.meta = p
			if m := asMap(vals[1]); m != nil {
				parseMetadata(m, &s.info)
			}
		}
	}
	for r := range s.readers {
		r.push(p, s)
	}
	s.mu.Unlock()
}

func (s *Stream) snapshot(now time.Time) StreamInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	info := s.info
	info.Name = s.name
	info.InDelay = s.delay.value(now)
	if !s.lastRecv.IsZero() {
		info.Idle = now.Sub(s.lastRecv)
	}
	info.Readers = len(s.readers)
	for r := range s.readers {
		if ts, ok := r.oldestTs(); ok {
			d := time.Duration(int32(s.lastTs-ts)) * time.Millisecond
			if d > info.OutDelay {
				info.OutDelay = d
			}
		}
	}
	if s.rateTime.IsZero() {
		s.rateTime, s.rateBytes = now, s.bytesIn
	} else if dt := now.Sub(s.rateTime); dt >= 2*time.Second {
		s.rateKbps = float64(s.bytesIn-s.rateBytes) * 8 / 1000 / dt.Seconds()
		s.rateTime, s.rateBytes = now, s.bytesIn
	}
	info.BitrateKbps = s.rateKbps
	return info
}

// ---------------- hub ----------------

// Hub guarda os streams por nome.
type Hub struct {
	mu      sync.Mutex
	streams map[string]*Stream
	nextID  uint64

	// OnEvent é chamado (em outra goroutine) a cada evento. Opcional.
	OnEvent func(Event)
}

// NewHub cria um Hub vazio.
func NewHub() *Hub { return &Hub{streams: map[string]*Stream{}} }

func (h *Hub) emit(e Event) {
	if f := h.OnEvent; f != nil {
		go f(e)
	}
}

func (h *Hub) getLocked(name string) *Stream {
	s := h.streams[name]
	if s == nil {
		s = &Stream{name: name, hub: h, readers: map[*Reader]struct{}{}}
		h.streams[name] = s
	}
	return s
}

func (h *Hub) publish(name, addr string) (*Stream, uint64, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.getLocked(name)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.publishing {
		return nil, 0, ErrNameInUse
	}
	h.nextID++
	s.publishing = true
	s.pubID = h.nextID
	s.meta, s.vseq, s.aseq = nil, nil, nil
	s.hasVideo = false
	s.info = StreamInfo{Addr: addr, Since: time.Now()}
	s.delay.reset()
	s.lastTs = 0
	s.bytesIn, s.rateBytes, s.rateKbps, s.rateTime = 0, 0, 0, time.Time{}
	return s, s.pubID, nil
}

func (h *Hub) unpublish(s *Stream, id uint64) {
	h.mu.Lock()
	s.mu.Lock()
	if !s.publishing || s.pubID != id {
		s.mu.Unlock()
		h.mu.Unlock()
		return
	}
	s.publishing = false
	// Os leitores são desconectados: o OBS reconecta sozinho e espera o aparelho voltar.
	for r := range s.readers {
		r.Close()
		delete(s.readers, r)
	}
	s.meta, s.vseq, s.aseq = nil, nil, nil
	if len(s.readers) == 0 && h.streams[s.name] == s {
		delete(h.streams, s.name)
	}
	s.mu.Unlock()
	h.mu.Unlock()
}

func (h *Hub) subscribe(name string, r *Reader) *Stream {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.getLocked(name)
	s.mu.Lock()
	s.readers[r] = struct{}{}
	s.mu.Unlock()
	return s
}

func (h *Hub) unsubscribe(s *Stream, r *Reader) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s.mu.Lock()
	delete(s.readers, r)
	empty := !s.publishing && len(s.readers) == 0
	s.mu.Unlock()
	if empty && h.streams[s.name] == s {
		delete(h.streams, s.name)
	}
}

func (h *Hub) get(name string) *Stream {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.streams[name]
}

// Snapshot devolve os aparelhos conectados, em ordem de nome.
func (h *Hub) Snapshot() []StreamInfo {
	h.mu.Lock()
	list := make([]*Stream, 0, len(h.streams))
	for _, s := range h.streams {
		list = append(list, s)
	}
	h.mu.Unlock()
	now := time.Now()
	out := make([]StreamInfo, 0, len(list))
	for _, s := range list {
		s.mu.Lock()
		pub := s.publishing
		s.mu.Unlock()
		if pub {
			out = append(out, s.snapshot(now))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// GoLive descarta o que está acumulado nas filas dos leitores do stream e
// retoma do próximo quadro-chave. Devolve o atraso de entrada antes do pulo.
func (h *Hub) GoLive(name string) time.Duration {
	s := h.get(name)
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	in := s.delay.value(time.Now())
	for r := range s.readers {
		r.goLive()
	}
	s.delay.reset()
	return in
}

// ReconnectReaders fecha as conexões dos leitores do stream. O OBS reconecta
// sozinho (Atraso de reconexão = 1 s) e recomeça sem o buffer acumulado.
func (h *Hub) ReconnectReaders(name string) int {
	s := h.get(name)
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for r := range s.readers {
		r.Close()
		n++
	}
	return n
}
