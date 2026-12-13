package rtmp

import (
	"bufio"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Tipos de mensagem RTMP.
const (
	msgSetChunkSize     = 1
	msgAbort            = 2
	msgAck              = 3
	msgUserControl      = 4
	msgWindowAckSize    = 5
	msgSetPeerBandwidth = 6
	msgAudio            = 8
	msgVideo            = 9
	msgDataAMF3         = 15
	msgCommandAMF3      = 17
	msgDataAMF0         = 18
	msgCommandAMF0      = 20
)

// Chunk stream IDs usados ao escrever.
const (
	csidControl = 2
	csidCommand = 3
	csidAudio   = 4
	csidData    = 5
	csidVideo   = 6
)

const maxMessageSize = 16 << 20

// Message é uma mensagem RTMP completa.
type Message struct {
	Type      uint8
	StreamID  uint32
	Timestamp uint32
	Payload   []byte
}

// ---------------- leitura ----------------

type countingReader struct {
	r io.Reader
	n uint64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += uint64(n)
	return n, err
}

type rstate struct {
	ts     uint32
	delta  uint32
	length uint32
	typ    uint8
	sid    uint32
	ext    bool
	buf    []byte
	active bool // há uma mensagem parcialmente lida
}

type chunkReader struct {
	cnt       *countingReader
	r         *bufio.Reader
	chunkSize uint32
	states    map[uint32]*rstate
	hdr       [16]byte
}

func newChunkReader(r io.Reader) *chunkReader {
	cnt := &countingReader{r: r}
	return &chunkReader{
		cnt:       cnt,
		r:         bufio.NewReaderSize(cnt, 64*1024),
		chunkSize: 128,
		states:    map[uint32]*rstate{},
	}
}

// BytesRead devolve o total de bytes lidos da conexão (para Acknowledgement).
func (c *chunkReader) BytesRead() uint64 {
	return c.cnt.n - uint64(c.r.Buffered())
}

func u24(b []byte) uint32 { return uint32(b[0])<<16 | uint32(b[1])<<8 | uint32(b[2]) }

func (c *chunkReader) readMessage() (*Message, error) {
	for {
		b0, err := c.r.ReadByte()
		if err != nil {
			return nil, err
		}
		fmtv := b0 >> 6
		csid := uint32(b0 & 0x3f)
		switch csid {
		case 0:
			b, err := c.r.ReadByte()
			if err != nil {
				return nil, err
			}
			csid = 64 + uint32(b)
		case 1:
			if _, err := io.ReadFull(c.r, c.hdr[:2]); err != nil {
				return nil, err
			}
			csid = 64 + uint32(c.hdr[0]) + uint32(c.hdr[1])*256
		}
		st := c.states[csid]
		if st == nil {
			st = &rstate{}
			c.states[csid] = st
		}

		readExt := func() (uint32, error) {
			if _, err := io.ReadFull(c.r, c.hdr[:4]); err != nil {
				return 0, err
			}
			return binary.BigEndian.Uint32(c.hdr[:4]), nil
		}

		switch fmtv {
		case 0:
			if _, err := io.ReadFull(c.r, c.hdr[:11]); err != nil {
				return nil, err
			}
			ts := u24(c.hdr[0:3])
			st.length = u24(c.hdr[3:6])
			st.typ = c.hdr[6]
			st.sid = binary.LittleEndian.Uint32(c.hdr[7:11])
			st.ext = ts == 0xffffff
			if st.ext {
				if ts, err = readExt(); err != nil {
					return nil, err
				}
			}
			st.ts = ts
			st.delta = ts // segundo a especificação, um tipo 3 após o tipo 0 usa este valor como delta
			st.buf = st.buf[:0]
			st.active = false
		case 1, 2:
			n := 7
			if fmtv == 2 {
				n = 3
			}
			if _, err := io.ReadFull(c.r, c.hdr[:n]); err != nil {
				return nil, err
			}
			d := u24(c.hdr[0:3])
			if fmtv == 1 {
				st.length = u24(c.hdr[3:6])
				st.typ = c.hdr[6]
			}
			st.ext = d == 0xffffff
			if st.ext {
				if d, err = readExt(); err != nil {
					return nil, err
				}
			}
			st.delta = d
			st.ts += d
			st.buf = st.buf[:0]
			st.active = false
		case 3:
			if st.ext {
				if _, err := readExt(); err != nil {
					return nil, err
				}
			}
			if !st.active {
				st.ts += st.delta
			}
		}

		if st.length > maxMessageSize {
			return nil, fmt.Errorf("mensagem grande demais: %d bytes", st.length)
		}
		if st.length == 0 {
			st.active = false
			return &Message{Type: st.typ, StreamID: st.sid, Timestamp: st.ts}, nil
		}
		if !st.active {
			st.active = true
			st.buf = make([]byte, 0, st.length)
		}
		n := st.length - uint32(len(st.buf))
		if n > c.chunkSize {
			n = c.chunkSize
		}
		start := len(st.buf)
		st.buf = st.buf[:start+int(n)]
		if _, err := io.ReadFull(c.r, st.buf[start:]); err != nil {
			return nil, err
		}
		if uint32(len(st.buf)) < st.length {
			continue
		}
		msg := &Message{Type: st.typ, StreamID: st.sid, Timestamp: st.ts, Payload: st.buf}
		st.buf = nil
		st.active = false

		switch msg.Type {
		case msgSetChunkSize:
			if len(msg.Payload) >= 4 {
				cs := binary.BigEndian.Uint32(msg.Payload) & 0x7fffffff
				if cs < 1 {
					return nil, errors.New("chunk size inválido")
				}
				if cs > maxMessageSize {
					cs = maxMessageSize
				}
				c.chunkSize = cs
			}
		case msgAbort:
			if len(msg.Payload) >= 4 {
				if s := c.states[binary.BigEndian.Uint32(msg.Payload)]; s != nil {
					s.buf = nil
					s.active = false
				}
			}
		}
		return msg, nil
	}
}

// ---------------- escrita ----------------

type chunkWriter struct {
	w         *bufio.Writer
	chunkSize uint32
	hdr       [16]byte
}

func newChunkWriter(w io.Writer) *chunkWriter {
	return &chunkWriter{w: bufio.NewWriterSize(w, 64*1024), chunkSize: 128}
}

func (c *chunkWriter) basic(fmtv uint8, csid uint32) []byte {
	// csid sempre < 64 aqui
	c.hdr[0] = fmtv<<6 | uint8(csid)
	return c.hdr[:1]
}

func (c *chunkWriter) writeMessage(csid uint32, m *Message) error {
	ts := m.Timestamp
	ext := ts >= 0xffffff
	h := c.hdr[:12]
	h[0] = uint8(csid) // fmt 0
	t := ts
	if ext {
		t = 0xffffff
	}
	h[1], h[2], h[3] = byte(t>>16), byte(t>>8), byte(t)
	l := uint32(len(m.Payload))
	h[4], h[5], h[6] = byte(l>>16), byte(l>>8), byte(l)
	h[7] = m.Type
	binary.LittleEndian.PutUint32(h[8:12], m.StreamID)
	if _, err := c.w.Write(h); err != nil {
		return err
	}
	var extb [4]byte
	binary.BigEndian.PutUint32(extb[:], ts)
	if ext {
		if _, err := c.w.Write(extb[:]); err != nil {
			return err
		}
	}
	p := m.Payload
	first := true
	for len(p) > 0 || first {
		if !first {
			if err := c.w.WriteByte(3<<6 | uint8(csid)); err != nil {
				return err
			}
			if ext {
				if _, err := c.w.Write(extb[:]); err != nil {
					return err
				}
			}
		}
		first = false
		n := uint32(len(p))
		if n > c.chunkSize {
			n = c.chunkSize
		}
		if _, err := c.w.Write(p[:n]); err != nil {
			return err
		}
		p = p[n:]
	}
	return nil
}

func (c *chunkWriter) flush() error { return c.w.Flush() }

// ---------------- handshake (simples) ----------------

const handshakeSize = 1536

func serverHandshake(r io.Reader, w io.Writer) error {
	c0c1 := make([]byte, 1+handshakeSize)
	if _, err := io.ReadFull(r, c0c1); err != nil {
		return err
	}
	if c0c1[0] != 3 && c0c1[0] != 6 {
		return fmt.Errorf("versão RTMP não suportada: %d", c0c1[0])
	}
	s := make([]byte, 1+2*handshakeSize)
	s[0] = 3
	s1 := s[1 : 1+handshakeSize]
	// tempo = 0, zero = 0 (handshake simples), resto aleatório
	if _, err := rand.Read(s1[8:]); err != nil {
		return err
	}
	copy(s[1+handshakeSize:], c0c1[1:]) // S2 = eco do C1
	if _, err := w.Write(s); err != nil {
		return err
	}
	c2 := make([]byte, handshakeSize)
	_, err := io.ReadFull(r, c2)
	return err
}
