package rtmp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	publishTimeout = 8 * time.Second  // aparelho sem enviar dados = desconectado
	idleTimeout    = 30 * time.Second // antes de publish/play
	outChunkSize   = 4096
	windowAckSize  = 2500000
)

type conn struct {
	srv    *Server
	nc     net.Conn
	remote string
	cr     *chunkReader

	wmu sync.Mutex
	cw  *chunkWriter

	app            string
	tcURL          string
	objectEncoding float64

	ackWindow uint32
	lastAck   uint64

	// publicação
	pub   *Stream
	pubID uint64
	name  string

	// leitura
	rd     *Reader
	rdS    *Stream
	playID uint32
}

func newConn(srv *Server, nc net.Conn) *conn {
	return &conn{
		srv:    srv,
		nc:     nc,
		remote: nc.RemoteAddr().String(),
		cr:     newChunkReader(nc),
		cw:     newChunkWriter(nc),
	}
}

func (c *conn) logf(format string, args ...any) {
	c.srv.logf("[%s] "+format, append([]any{c.remote}, args...)...)
}

func (c *conn) serve() {
	defer c.cleanup()
	if tc, ok := c.nc.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
	}
	_ = c.nc.SetDeadline(time.Now().Add(10 * time.Second))
	if err := serverHandshake(c.nc, c.nc); err != nil {
		c.logf("handshake falhou: %v", err)
		return
	}
	_ = c.nc.SetWriteDeadline(time.Time{})
	for {
		switch {
		case c.pub != nil:
			_ = c.nc.SetReadDeadline(time.Now().Add(publishTimeout))
		case c.rd != nil:
			_ = c.nc.SetReadDeadline(time.Time{})
		default:
			_ = c.nc.SetReadDeadline(time.Now().Add(idleTimeout))
		}
		msg, err := c.cr.readMessage()
		if err != nil {
			var ne net.Error
			switch {
			case errors.As(err, &ne) && ne.Timeout():
				if c.pub != nil {
					c.logf("%q: sem dados por %v, considerado desconectado", c.name, publishTimeout)
				}
			case errors.Is(err, io.EOF), errors.Is(err, net.ErrClosed):
			default:
				c.logf("conexão encerrada: %v", err)
			}
			return
		}
		if err := c.sendAckIfNeeded(); err != nil {
			return
		}
		if err := c.handle(msg); err != nil {
			if !errors.Is(err, errClose) {
				c.logf("%v", err)
			}
			return
		}
	}
}

var errClose = errors.New("fechar conexão")

func (c *conn) cleanup() {
	if c.pub != nil {
		c.srv.hub.unpublish(c.pub, c.pubID)
		c.srv.hub.emit(Event{Kind: EventUnpublish, Name: c.name, Addr: c.remote})
		c.logf("%q desconectou", c.name)
		c.pub = nil
	}
	if c.rd != nil {
		c.rd.Close()
	}
	_ = c.nc.Close()
	c.srv.removeConn(c)
}

func (c *conn) sendAckIfNeeded() error {
	if c.ackWindow == 0 {
		return nil
	}
	n := c.cr.BytesRead()
	if n-c.lastAck < uint64(c.ackWindow) {
		return nil
	}
	c.lastAck = n
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(n))
	return c.write(csidControl, &Message{Type: msgAck, Payload: b[:]}, true)
}

func (c *conn) write(csid uint32, m *Message, flush bool) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_ = c.nc.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := c.cw.writeMessage(csid, m); err != nil {
		return err
	}
	if flush {
		return c.cw.flush()
	}
	return nil
}

func (c *conn) sendControl(typ uint8, vals ...uint32) error {
	p := make([]byte, 0, 8)
	for _, v := range vals {
		p = binary.BigEndian.AppendUint32(p, v)
	}
	if typ == msgSetPeerBandwidth {
		p = append(p, 2) // dinâmico
	}
	return c.write(csidControl, &Message{Type: typ, Payload: p}, true)
}

func (c *conn) sendUserControl(event uint16, data uint32) error {
	p := make([]byte, 6)
	binary.BigEndian.PutUint16(p, event)
	binary.BigEndian.PutUint32(p[2:], data)
	return c.write(csidControl, &Message{Type: msgUserControl, Payload: p}, true)
}

func (c *conn) sendCommand(streamID uint32, vals ...any) error {
	return c.write(csidCommand, &Message{Type: msgCommandAMF0, StreamID: streamID, Payload: amfEncode(vals...)}, true)
}

func (c *conn) sendStatus(streamID uint32, level, code, desc string) error {
	return c.sendCommand(streamID, "onStatus", 0, nil, Obj{
		{"level", level}, {"code", code}, {"description", desc},
	})
}

func (c *conn) handle(m *Message) error {
	switch m.Type {
	case msgWindowAckSize:
		if len(m.Payload) >= 4 {
			c.ackWindow = binary.BigEndian.Uint32(m.Payload)
		}
	case msgUserControl:
		if len(m.Payload) >= 6 && binary.BigEndian.Uint16(m.Payload) == 6 { // PingRequest
			return c.sendUserControl(7, binary.BigEndian.Uint32(m.Payload[2:]))
		}
	case msgAudio, msgVideo, msgDataAMF0:
		if c.pub != nil {
			c.pub.onPacket(&Packet{Type: m.Type, Timestamp: m.Timestamp, Payload: m.Payload})
		}
	case msgDataAMF3:
		if c.pub != nil && len(m.Payload) > 1 {
			c.pub.onPacket(&Packet{Type: msgDataAMF0, Timestamp: m.Timestamp, Payload: m.Payload[1:]})
		}
	case msgCommandAMF0:
		return c.command(m, m.Payload)
	case msgCommandAMF3:
		if len(m.Payload) > 0 {
			return c.command(m, m.Payload[1:])
		}
	}
	return nil
}

// streamName extrai o nome do stream (sem parâmetros de consulta).
// streamPassword acha a senha no endereço: no nome do stream
// ("nome?senha=x") ou no app ("live?senha=x"), que é onde os aparelhos
// costumam pôr o que vem depois do "?".
func streamPassword(app, tcURL, name string) string {
	for _, s := range []string{name, app, tcURL} {
		i := strings.Index(s, "?")
		if i < 0 {
			continue
		}
		q, err := url.ParseQuery(s[i+1:])
		if err != nil {
			continue
		}
		for _, k := range []string{"senha", "chave", "key", "pass", "password"} {
			if v := q.Get(k); v != "" {
				return v
			}
		}
	}
	return ""
}

func streamName(app, name string) string {
	if i := strings.IndexAny(name, "?"); i >= 0 {
		name = name[:i]
	}
	name = strings.Trim(name, "/ ")
	if name == "" {
		// alguns aparelhos mandam tudo no "app": live/drone
		a := strings.Trim(app, "/ ")
		if i := strings.LastIndex(a, "/"); i >= 0 {
			name = a[i+1:]
		}
	}
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	return name
}

func (c *conn) command(m *Message, payload []byte) error {
	vals, _ := amfDecodeAll(payload)
	if len(vals) == 0 {
		return nil
	}
	cmd := asString(vals[0])
	var txid float64
	if len(vals) > 1 {
		txid, _ = asNumber(vals[1])
	}
	arg := func(i int) any {
		if i < len(vals) {
			return vals[i]
		}
		return nil
	}

	switch cmd {
	case "connect":
		obj := asMap(arg(2))
		c.app = asString(obj["app"])
		c.tcURL = asString(obj["tcUrl"])
		c.objectEncoding, _ = asNumber(obj["objectEncoding"])
		if err := c.sendControl(msgWindowAckSize, windowAckSize); err != nil {
			return err
		}
		if err := c.sendControl(msgSetPeerBandwidth, windowAckSize); err != nil {
			return err
		}
		if err := c.sendControl(msgSetChunkSize, outChunkSize); err != nil {
			return err
		}
		c.wmu.Lock()
		c.cw.chunkSize = outChunkSize
		c.wmu.Unlock()
		return c.sendCommand(0, "_result", txid,
			Obj{{"fmsVer", "FMS/3,5,7,7009"}, {"capabilities", 31.0}, {"mode", 1.0}},
			Obj{
				{"level", "status"},
				{"code", "NetConnection.Connect.Success"},
				{"description", "Conectado."},
				{"objectEncoding", c.objectEncoding},
			})

	case "createStream":
		return c.sendCommand(0, "_result", txid, nil, 1.0)

	case "getStreamLength":
		// stream ao vivo: duração 0
		return c.sendCommand(0, "_result", txid, nil, 0.0)

	case "releaseStream", "FCPublish", "FCUnpublish", "_checkbw", "checkBandwidth", "FCSubscribe":
		if txid != 0 {
			return c.sendCommand(0, "_result", txid, nil, nil)
		}
		if cmd == "FCSubscribe" {
			return nil
		}

	case "publish":
		if c.pub != nil || c.rd != nil {
			return nil
		}
		name := streamName(c.app, asString(arg(3)))
		if name == "" {
			_ = c.sendStatus(m.StreamID, "error", "NetStream.Publish.BadName", "Nome vazio.")
			return errClose
		}
		if !c.srv.passwordOK(streamPassword(c.app, c.tcURL, asString(arg(3)))) {
			c.logf("recusado: %q tentou publicar sem a senha certa", name)
			c.srv.hub.emit(Event{Kind: EventRejected, Name: name, Addr: c.remote,
				Msg: fmt.Sprintf("O aparelho %s tentou conectar como \"%s\" sem a senha certa. "+
					"Confira o endereço no aparelho (deve terminar com ?senha=...).", hostOf(c.remote), name)})
			_ = c.sendStatus(m.StreamID, "error", "NetStream.Publish.BadName", "Senha errada.")
			time.Sleep(200 * time.Millisecond)
			return errClose
		}
		s, id, err := c.srv.hub.publish(name, c.remote)
		if err != nil {
			c.logf("recusado: o nome %q já está em uso", name)
			c.srv.hub.emit(Event{Kind: EventRejected, Name: name, Addr: c.remote,
				Msg: fmt.Sprintf("Outro aparelho (%s) tentou usar o nome \"%s\", que já está em uso. Use um nome diferente.", hostOf(c.remote), name)})
			_ = c.sendStatus(m.StreamID, "error", "NetStream.Publish.BadName", "O nome já está em uso.")
			time.Sleep(200 * time.Millisecond)
			return errClose
		}
		c.pub, c.pubID, c.name = s, id, name
		c.logf("%q conectou (publicando)", name)
		if err := c.sendUserControl(0, m.StreamID); err != nil {
			return err
		}
		if err := c.sendStatus(m.StreamID, "status", "NetStream.Publish.Start", name+" publicado."); err != nil {
			return err
		}
		c.srv.hub.emit(Event{Kind: EventPublish, Name: name, Addr: c.remote})

	case "play":
		if c.pub != nil || c.rd != nil {
			return nil
		}
		name := streamName(c.app, asString(arg(3)))
		if name == "" {
			_ = c.sendStatus(m.StreamID, "error", "NetStream.Play.StreamNotFound", "Nome vazio.")
			return errClose
		}
		c.name = name
		c.playID = m.StreamID
		if err := c.sendUserControl(0, m.StreamID); err != nil {
			return err
		}
		if err := c.sendStatus(m.StreamID, "status", "NetStream.Play.Reset", "Reiniciando "+name+"."); err != nil {
			return err
		}
		if err := c.sendStatus(m.StreamID, "status", "NetStream.Play.Start", "Reproduzindo "+name+"."); err != nil {
			return err
		}
		c.rd = newReader()
		c.rdS = c.srv.hub.subscribe(name, c.rd)
		c.logf("leitor conectado em %q", name)
		c.srv.hub.emit(Event{Kind: EventReaderJoin, Name: name, Addr: c.remote})
		go c.playLoop()

	case "deleteStream", "closeStream":
		if c.pub != nil || c.rd != nil {
			return errClose
		}

	case "pause", "receiveAudio", "receiveVideo", "seek", "_result", "_error", "onStatus":
		// ignorados
	}
	return nil
}

func hostOf(addr string) string {
	if h, _, err := net.SplitHostPort(addr); err == nil {
		return h
	}
	return addr
}

// playLoop envia a fila do leitor para a conexão.
func (c *conn) playLoop() {
	r := c.rd
	defer func() {
		c.srv.hub.unsubscribe(c.rdS, r)
		c.srv.hub.emit(Event{Kind: EventReaderLeave, Name: c.name, Addr: c.remote})
		_ = c.nc.Close()
	}()
	pending := false
	for {
		it, ok := r.pop()
		if !ok {
			if pending {
				c.wmu.Lock()
				err := c.cw.flush()
				c.wmu.Unlock()
				if err != nil {
					return
				}
				pending = false
			}
			select {
			case <-r.notify:
				continue
			case <-r.done:
				// Avisa o leitor que o aparelho saiu (ou que deve reconectar).
				_ = c.sendStatus(c.playID, "status", "NetStream.Play.UnpublishNotify", c.name+" parou.")
				return
			}
		}
		csid := uint32(csidVideo)
		switch it.p.Type {
		case msgAudio:
			csid = csidAudio
		case msgDataAMF0:
			csid = csidData
		}
		if err := c.write(csid, &Message{Type: it.p.Type, StreamID: c.playID, Timestamp: it.ts, Payload: it.p.Payload}, false); err != nil {
			r.Close()
			return
		}
		pending = true
	}
}
